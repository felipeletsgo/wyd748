package game

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

// economyMirror repeats each stored write of the simulation in PostgreSQL.
type economyMirror interface {
	SaveCriticalAccounts(...*model.Account) error
	RecordGroundExpiry(channel byte, uids []string) error
}

// RecordGroundExpiry makes the World attach the reason of each write.
func (s *economyStore) RecordGroundExpiry(channel byte, uids []string) error {
	if s.mirror == nil {
		return nil
	}
	return s.mirror.RecordGroundExpiry(channel, uids)
}

// historyUnits counts an item as the economy history does.
func historyUnits(item model.Item) int64 {
	if !model.IsMount(item.Index) && !model.IsMountEgg(item.Index) {
		for pair := 0; pair < len(item.Eff); pair += 2 {
			if item.Eff[pair] == effectAmount {
				return max(1, int64(item.Eff[pair+1]))
			}
		}
	}
	return 1
}

// TestEconomyMirrorPostgres sends the writes of random sessions through the
// real SQL. No valid write may be refused, and the sum of the history must
// equal the gold and the items of each account.
func TestEconomyMirrorPostgres(t *testing.T) {
	dsn := os.Getenv("WYD_TEST_POSTGRES_URL")
	st := final3Database(t)
	quietEconomyLog(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	seeds, steps := economyEnv(t, "WYD_ECONOMY_MIRROR_SEEDS", 1), economyEnv(t, "WYD_ECONOMY_MIRROR_STEPS", 1500)
	first := economyEnv(t, "WYD_ECONOMY_FIRST_SEED", 1)
	for name, cfg := range map[string]economyConfig{"base": {}, "services": {services: true}, "rewards": {rewards: true},
		"evolution": {evolution: true}, "instances": {instances: true}} {
		for seed := first; seed < first+seeds; seed++ {
			t.Run(name, func(t *testing.T) {
				if _, err := db.Exec(ctx, `DELETE FROM accounts WHERE name_key LIKE 'economy__'`); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(ctx, `DELETE FROM game_events WHERE account_key LIKE 'economy__'`); err != nil {
					t.Fatal(err)
				}
				cfg := cfg
				cfg.seed, cfg.steps, cfg.unknownCommits, cfg.mirror = seed, int(steps), seed%2 == 0, st
				e := newEconomySimulation(t, cfg)
				if err := e.run(); err != nil {
					t.Fatal(err)
				}
				st.Flush()
				checkEconomyHistory(t, ctx, db, e)
			})
		}
	}
}

func checkEconomyHistory(t *testing.T, ctx context.Context, db *pgx.Conn, e *economySimulation) {
	t.Helper()
	type key struct {
		account string
		index   uint16
	}
	want, got := map[key]int64{}, map[key]int64{}
	rows, err := db.Query(ctx, `SELECT payload FROM accounts WHERE name_key LIKE 'economy__'`)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowTo[model.Account])
	if err != nil || len(accounts) != economyPlayers {
		t.Fatalf("stored accounts: %d %v", len(accounts), err)
	}
	for i := range accounts {
		account := &accounts[i]
		name := strings.ToLower(account.Name)
		want[key{name, 0}] += int64(account.CargoGold)
		for c := range account.Chars {
			want[key{name, 0}] += int64(account.Chars[c].Gold)
		}
		for c := range account.CelestialCapsules {
			want[key{name, 0}] += int64(account.CelestialCapsules[c].Character.Gold)
		}
		economyHoldings(account, func(_ string, item *model.Item) {
			if item.Index != 0 {
				want[key{name, item.Index}] += historyUnits(*item)
			}
		})
	}
	rows, err = db.Query(ctx, `SELECT account_key, item_index, sum(delta)::bigint FROM game_events
		WHERE account_key LIKE 'economy__' GROUP BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var account string
		var index int32
		var units int64
		if err := rows.Scan(&account, &index, &units); err != nil {
			t.Fatal(err)
		}
		got[key{account, uint16(index)}] = units
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for k, units := range want {
		if got[k] != units {
			t.Errorf("account %s item %d: the history has %d and the account %d", k.account, k.index, got[k], units)
		}
	}
	for k, units := range got {
		if units != 0 && want[k] == 0 {
			t.Errorf("account %s item %d: the history has %d and the account none", k.account, k.index, units)
		}
	}
	// Each player starts without a reason, because the fixture has none.
	reasons, err := db.Query(ctx, `SELECT reason, detail, count(*) FROM game_events WHERE account_key LIKE 'economy__'
		GROUP BY 1, 2 ORDER BY 3 DESC`)
	if err != nil {
		t.Fatal(err)
	}
	events := int64(0)
	var summary []string
	for reasons.Next() {
		var reason, detail string
		var count int64
		if err := reasons.Scan(&reason, &detail, &count); err != nil {
			t.Fatal(err)
		}
		events += count
		summary = append(summary, reason+"/"+detail)
		if reason == string(model.EconomyReasonUnknown) && detail != "" {
			t.Errorf("operation %q has no reason", detail)
		}
	}
	if err := reasons.Err(); err != nil {
		t.Fatal(err)
	}
	if events < 500 {
		t.Errorf("only %d events", events)
	}
	t.Logf("%d events from %d operations: %s", events, len(summary), strings.Join(summary, ", "))
}
