package store

import (
	"context"
	"errors"
	"fmt"
	"os"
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

// Oldest version with an upgrade path. testdata holds its exact installation.
const oldestUpgradableSchema = 22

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
	pool, ctx := installSchemaFixture(t, oldestUpgradableSchema)
	const lock = `SELECT pg_advisory_xact_lock($1)`
	apply := func() map[string]time.Duration {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		left := make(map[string]time.Duration)
		if err := applyPostgresSchemaTx(context.Background(), deadlineTx{tx, left}, oldestUpgradableSchema); err != nil {
			t.Fatal(err)
		}
		if limit := left[lock]; limit <= 0 || limit > postgresStartupTimeout {
			t.Fatalf("the start waits %s for the schema lock", limit)
		}
		return left
	}
	if limit := apply()[postgresSchemaUpgrades[oldestUpgradableSchema]]; limit < 10*postgresStartupTimeout {
		t.Fatalf("the upgrade stops after %s", limit)
	}
	if left := apply(); len(left) != 1 {
		t.Fatalf("a start after the upgrade ran %v", left)
	}
}

// A frozen channel has no heartbeat, but it can write again after the upgrade.
func TestSchemaUpgradeFindsConnectedChannel(t *testing.T) {
	pool, ctx := installSchemaFixture(t, oldestUpgradableSchema)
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

func installSchemaFixture(t *testing.T, version int) (*pgxpool.Pool, context.Context) {
	t.Helper()
	pool, ctx := newSchemaBootstrapPool(t)
	ddl, err := os.ReadFile(fmt.Sprintf("testdata/postgres_schema_v%d.sql", version))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(ddl)); err != nil {
		t.Fatalf("install schema v%d: %v", version, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, version); err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

// insertFixtureAccount writes the rows as an old release did. The current
// writer needs the current schema.
func insertFixtureAccount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, account *model.Account) {
	t.Helper()
	snapshot, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO accounts(name_key,payload,version) VALUES($1,$2,7)`, snapshot.key, snapshot.payload); err != nil {
		t.Fatal(err)
	}
	for _, character := range snapshot.characters {
		if _, err := pool.Exec(ctx, `INSERT INTO characters(character_uid,account_key,slot,name_key,evolution) VALUES($1,$2,$3,$4,$5)`,
			character.dbUID, snapshot.key, character.slot, character.nameKey, character.evolution); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO character_names(name_key,account_key) VALUES($1,$2)`, character.nameKey, snapshot.key); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range snapshot.items {
		if _, err := pool.Exec(ctx, `INSERT INTO item_instances(uid,account_key,location,item_index,effects,activated_unix,expires_unix)
			VALUES($1,$2,$3,$4,$5,$6,$7)`, item.dbUID, snapshot.key, item.location, int32(item.index), item.effects[:],
			item.activatedUnix, item.expiresUnix); err != nil {
			t.Fatal(err)
		}
	}
}

// tableContents reads every row of every table, limited to the given columns.
func tableContents(t *testing.T, ctx context.Context, pool *pgxpool.Pool, columns map[string][]observedColumn) map[string][]string {
	t.Helper()
	contents := make(map[string][]string)
	for table, cols := range columns {
		var kind string
		if err := pool.QueryRow(ctx, `SELECT relkind::text FROM pg_class WHERE oid=to_regclass($1)`, table).Scan(&kind); err != nil {
			t.Fatal(err)
		}
		if kind != "r" || table == "schema_migrations" {
			continue
		}
		names := make([]string, len(cols))
		for i, col := range cols {
			names[i] = `"` + col.Name + `"`
		}
		rows, err := pool.Query(ctx, `SELECT row_to_json(r)::text FROM (SELECT `+strings.Join(names, ",")+` FROM "`+table+`") r ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var row string
			if err := rows.Scan(&row); err != nil {
				t.Fatal(err)
			}
			contents[table] = append(contents[table], row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return contents
}

func schemaIndexes(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	var indexes []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(replace(indexdef, current_schema() || '.', '') ORDER BY indexname)
		FROM pg_indexes WHERE schemaname=current_schema()`).Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	return indexes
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
	for version := oldestUpgradableSchema; version < postgresSchemaVersion; version++ {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) { testUpgradeKeepsPlayers(t, version) })
	}
}

func testUpgradeKeepsPlayers(t *testing.T, fromVersion int) {
	pool, ctx := installSchemaFixture(t, fromVersion)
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
	insertFixtureAccount(t, ctx, pool, account)
	if fromVersion > 23 {
		// Such a database already holds the opening events.
		_, openings, found := strings.Cut(postgresSchemaUpgrades[23], "UPDATE accounts SET history_gold")
		if !found {
			t.Fatal("the upgrade from v23 has no opening events")
		}
		if _, err := pool.Exec(ctx, "UPDATE accounts SET history_gold"+openings); err != nil {
			t.Fatal(err)
		}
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
	before, err := loadPostgresSchemaCatalog(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	contents := tableContents(t, ctx, pool, before.Columns)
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
		catalog, err := loadPostgresSchemaCatalog(ctx, pool)
		if err != nil || !reflect.DeepEqual(catalog, before) {
			t.Fatalf("%s changed the catalog: %v", when, err)
		}
		if !reflect.DeepEqual(tableContents(t, ctx, pool, before.Columns), contents) {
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
	if !reflect.DeepEqual(tableContents(t, ctx, pool, before.Columns), contents) {
		t.Fatal("the upgrade changed player data")
	}
	loaded, err := st.LoadAccount(account.Name)
	if err != nil || loaded == nil || loaded.Chars[0].Gold != 1_234_567 || loaded.Chars[0].Inv[0] != account.Chars[0].Inv[0] {
		t.Fatalf("account after the upgrade=%+v err=%v", loaded, err)
	}

	// The history starts at the balance of each item and account.
	verifyEconomyHistory(t, ctx, pool)
	if rows := economyRows(t, ctx, pool, "kind <> 'opening' OR reason <> 'opening'"); len(rows) != 0 {
		t.Fatalf("upgrade recorded %+v", rows)
	}
	loaded.Chars[0].Gold -= 67
	loaded.Chars[0].Inv[1].Eff[1] = 5
	if err := st.SaveCriticalAccounts(loaded); err != nil {
		t.Fatal(err)
	}
	verifyEconomyHistory(t, ctx, pool)
	if rows := economyRows(t, ctx, pool, "kind <> 'opening'"); len(rows) != 2 {
		t.Fatalf("first write after the upgrade recorded %+v", rows)
	}

	// An upgraded database and a new one must not differ.
	fresh, freshCtx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(freshCtx, fresh, 0); err != nil {
		t.Fatal(err)
	}
	upgradedCatalog, err := loadPostgresSchemaCatalog(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	freshCatalog, err := loadPostgresSchemaCatalog(freshCtx, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(upgradedCatalog, freshCatalog) {
		t.Fatalf("catalogs differ:\nupgraded %+v\nnew      %+v", upgradedCatalog, freshCatalog)
	}
	if upgraded, installed := schemaIndexes(t, ctx, pool), schemaIndexes(t, freshCtx, fresh); !slices.Equal(upgraded, installed) {
		t.Fatalf("indexes differ:\nupgraded %v\nnew      %v", upgraded, installed)
	}
}
