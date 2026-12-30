package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

// Oldest version with an upgrade path.
const oldestUpgradableSchema = 28

func TestPostgresSchemaUpgradesHaveNoGap(t *testing.T) {
	for version := oldestUpgradableSchema; version < postgresSchemaVersion; version++ {
		if postgresSchemaUpgrades[version] == "" {
			t.Errorf("schema v%d has no upgrade; players of an installed database would be lost", version)
		}
	}
	if len(postgresSchemaUpgrades) != postgresSchemaVersion-oldestUpgradableSchema {
		t.Errorf("upgrades=%d do not match versions %d to %d", len(postgresSchemaUpgrades), oldestUpgradableSchema, postgresSchemaVersion)
	}
}

// These two steps end at the current version. They let the tests run the
// upgrade procedure while no released version needs one.
const (
	trialUpgradeFrom = postgresSchemaVersion - 2
	trialDowngrade   = `DROP TABLE game_event_cut; DROP INDEX game_events_time_idx;`
)

var trialUpgrades = map[int]string{
	postgresSchemaVersion - 2: `CREATE INDEX game_events_time_idx ON game_events(created_at);`,
	postgresSchemaVersion - 1: `CREATE TABLE game_event_cut (
    singleton      boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    short_id       bigint NOT NULL DEFAULT 0,
    long_id        bigint NOT NULL DEFAULT 0,
    removed        bigint NOT NULL DEFAULT 0,
    monthly_before date NOT NULL DEFAULT '1970-01-01',
    completed_at   timestamptz NOT NULL DEFAULT now(),
    audited_at     timestamptz,
    paused_at      timestamptz
);`,
}

// deadlineTx records the time left for each statement.
type deadlineTx struct {
	pgx.Tx
	left map[string]time.Duration
}

func (tx deadlineTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if deadline, limited := ctx.Deadline(); limited {
		tx.left[sql] = time.Until(deadline)
	}
	return tx.Tx.Exec(ctx, sql, args...)
}

// An upgrade of 10,000 accounts and 3 million items exceeded the normal limit.
// A variable that the operator forgot must not give it to later starts.
func TestSchemaUpgradeHasItsOwnTimeLimit(t *testing.T) {
	pool, ctx := installTrialSchema(t)
	const lock = `SELECT pg_advisory_xact_lock($1)`
	apply := func() map[string]time.Duration {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		left := make(map[string]time.Duration)
		if err := applyPostgresSchemaTx(context.Background(), deadlineTx{tx, left}, trialUpgradeFrom); err != nil {
			t.Fatal(err)
		}
		if limit := left[lock]; limit <= 0 || limit > postgresStartupTimeout {
			t.Fatalf("the start waits %s for the schema lock", limit)
		}
		return left
	}
	if limit := apply()[postgresSchemaUpgrades[trialUpgradeFrom]]; limit < 10*postgresStartupTimeout {
		t.Fatalf("the upgrade stops after %s", limit)
	}
	for sql, limit := range apply() {
		if limit > postgresStartupTimeout {
			t.Fatalf("a start after the upgrade gives %s to %.40q", limit, sql)
		}
	}
}

// A frozen channel has no heartbeat, but it can write again after the upgrade.
func TestSchemaUpgradeFindsConnectedChannel(t *testing.T) {
	pool, ctx := installTrialSchema(t)
	config := pool.Config().ConnConfig.Copy()
	config.RuntimeParams["application_name"] = gameInstancePrefix(2) + "0123456789abcdef"
	old, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close(context.Background()) }()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for after, want := range map[time.Duration]bool{0: true, time.Hour: false} {
		if live, err := gameProcessConnected(ctx, tx, after); err != nil || live != want {
			t.Errorf("connection older than %s: live=%v err=%v, want %v", after, live, err, want)
		}
	}
}

// installTrialSchema makes a database two trial steps old.
func installTrialSchema(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	pool, ctx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, trialDowngrade+fmt.Sprintf(`UPDATE schema_migrations SET version=%d`, trialUpgradeFrom)); err != nil {
		t.Fatal(err)
	}
	released := postgresSchemaUpgrades
	postgresSchemaUpgrades = trialUpgrades
	t.Cleanup(func() { postgresSchemaUpgrades = released })
	return pool, ctx
}

// tableContents reads every row of every table.
func tableContents(t *testing.T, ctx context.Context, pool *pgxpool.Pool) map[string][]string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT tablename::text FROM pg_tables WHERE schemaname=current_schema() AND tablename NOT IN ('schema_migrations','game_event_cut')`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	contents := make(map[string][]string)
	for _, table := range tables {
		rows, err := pool.Query(ctx, `SELECT row_to_json(r)::text FROM "`+table+`" r ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		if contents[table], err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
	}
	return contents
}

func installedSchemaVersions(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []int32 {
	t.Helper()
	var versions []int32
	if err := pool.QueryRow(ctx, `SELECT array_agg(version ORDER BY version) FROM schema_migrations`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	return versions
}

func TestUpgradePostgresSchemaKeepsPlayers(t *testing.T) {
	const fromVersion = trialUpgradeFrom
	pool, ctx := installTrialSchema(t)
	st := newPostgresStore(pool, PostgresConfig{})
	account := postgresTestAccount("upgradeplayer", "UpgradePlayer", model.Item{Index: 4011})
	account.Chars[0].Gold, account.CargoGold = 1_234_567, 89
	// Stacks, a mount whose state contains the byte 61, and an egg.
	account.Chars[0].Inv[1] = model.Item{Index: 412, Eff: [6]byte{61, 7}}
	account.Chars[0].Inv[2] = model.Item{Index: 412, Eff: [6]byte{43, 1, 61, 120}}
	account.Chars[0].Inv[3] = model.Item{Index: 412, Eff: [6]byte{43, 1, 44, 2, 61, 0}}
	account.Cargo[0] = model.Item{Index: model.MountEggBase, Eff: [6]byte{61, 9}}
	account.Cargo[1] = model.Item{Index: model.MountBabyBase, Eff: [6]byte{61, 9}}
	account.Cargo[2] = model.Item{Index: model.MountBabyBase + 2*model.MountTypeCount - 1, Eff: [6]byte{61, 9}}
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveInstanceState(&model.InstanceStateSnapshot{Version: model.InstanceStateVersion, GambleJackpot: 7}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO donate_credits(account_key,amount,reason,source) VALUES('upgradeplayer',500,'test','staff');
		INSERT INTO donate_ledger(account_key,delta,balance_after,kind,credit_id) SELECT 'upgradeplayer',500,500,'credit',id FROM donate_credits;
		INSERT INTO character_states(character_uid,payload) SELECT character_uid,'{"version":1}' FROM characters;
		INSERT INTO game_processes(process,heartbeat_at) VALUES('stopped',now() - interval '1 hour');
		INSERT INTO account_leases(account_key,process,channel,session) VALUES('upgradeplayer','stopped',1,5);`); err != nil {
		t.Fatal(err)
	}
	before, err := readSchemaCatalog(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	contents := tableContents(t, ctx, pool)
	for _, table := range []string{"accounts", "characters", "item_instances", "donate_ledger", "account_leases", "character_states"} {
		if len(contents[table]) == 0 {
			t.Fatalf("fixture has no row in %s", table)
		}
	}
	unchanged := func(when string) {
		t.Helper()
		if versions := installedSchemaVersions(t, ctx, pool); !slices.Equal(versions, []int32{int32(fromVersion)}) {
			t.Fatalf("%s: versions=%v", when, versions)
		}
		catalog, err := readSchemaCatalog(ctx, pool)
		if err != nil || !reflect.DeepEqual(catalog, before) {
			t.Fatalf("%s changed the catalog: %v", when, err)
		}
		if !reflect.DeepEqual(tableContents(t, ctx, pool), contents) {
			t.Fatalf("%s changed player data", when)
		}
	}

	for _, from := range []int{0, fromVersion - 1, postgresSchemaVersion} {
		if err := applyPostgresSchema(ctx, pool, from); err == nil || !strings.Contains(err.Error(), "authorize the upgrade") {
			t.Fatalf("upgrade authorized for v%d returned %v", from, err)
		}
	}
	unchanged("an unauthorized start")

	if _, err := pool.Exec(ctx, `INSERT INTO game_processes(process) VALUES('running')`); err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool, fromVersion); !errors.Is(err, errPostgresSchemaInUse) {
		t.Fatalf("upgrade with a running channel: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM game_processes WHERE process='running'`); err != nil {
		t.Fatal(err)
	}
	unchanged("a refused upgrade")

	// Interrupt at the last step: the DDL ran, but its version row failed.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = applyPostgresSchemaTx(ctx, failingSchemaTx{Tx: tx, ddl: `INSERT INTO schema_migrations(version) VALUES ($1)`}, fromVersion)
	var databaseError *pgconn.PgError
	if !errors.As(err, &databaseError) {
		t.Fatalf("interrupted upgrade returned %v", err)
	}
	unchanged("an interrupted upgrade")

	// Both channels start together after the backup.
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- applyPostgresSchema(ctx, pool, fromVersion) }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatalf("upgrade: %v", err)
		}
	}
	var want []int32
	for version := int32(fromVersion); version <= postgresSchemaVersion; version++ {
		want = append(want, version)
	}
	if versions := installedSchemaVersions(t, ctx, pool); !slices.Equal(versions, want) {
		t.Fatalf("versions after the upgrade=%v, want %v", versions, want)
	}
	if !reflect.DeepEqual(tableContents(t, ctx, pool), contents) {
		t.Fatal("the upgrade changed player data")
	}
	loaded, err := st.LoadAccount(account.Name)
	if err != nil || loaded == nil || loaded.Chars[0].Gold != 1_234_567 || loaded.Chars[0].Inv[0] != account.Chars[0].Inv[0] {
		t.Fatalf("account after the upgrade=%+v err=%v", loaded, err)
	}

	// The history starts at the balance of each item and account.
	verifyEconomyHistory(t, ctx, pool)
	recorded := len(economyRows(t, ctx, pool, "true"))
	loaded.Chars[0].Gold -= 67
	loaded.Chars[0].Inv[1].Eff[1] = 5
	if err := st.SaveCriticalAccounts(loaded); err != nil {
		t.Fatal(err)
	}
	verifyEconomyHistory(t, ctx, pool)
	if rows := economyRows(t, ctx, pool, "true"); len(rows) != recorded+2 {
		t.Fatalf("first write after the upgrade recorded %+v", rows)
	}

	// An upgraded database and a new one must not differ.
	fresh, freshCtx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(freshCtx, fresh, 0); err != nil {
		t.Fatal(err)
	}
	upgradedCatalog, err := readSchemaCatalog(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	freshCatalog, err := readSchemaCatalog(freshCtx, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(upgradedCatalog, freshCatalog) {
		t.Fatalf("catalogs differ:\nupgraded %v\nnew      %v", upgradedCatalog, freshCatalog)
	}
}
