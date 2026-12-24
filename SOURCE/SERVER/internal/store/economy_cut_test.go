package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

const economyDay = 24 * time.Hour

var testCut = EconomyCutConfig{Short: 2 * economyDay, Long: EconomyCutLong, Monthly: EconomyCutMonthly}

// cutEconomy runs the cut as if the last audit found no difference.
func cutEconomy(t *testing.T, ctx context.Context, st *PostgresStore, cfg EconomyCutConfig) EconomyCutReport {
	t.Helper()
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	report, err := auditor.Cut(ctx, cfg, &EconomyAuditReport{Until: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// ageEconomy makes the accounts and the detailed history older.
func ageEconomy(t *testing.T, ctx context.Context, pool *pgxpool.Pool, days int) {
	t.Helper()
	for _, sql := range []string{`UPDATE accounts SET created_at = created_at - make_interval(days => $1)`,
		`UPDATE game_events SET created_at = created_at - make_interval(days => $1)`,
		`UPDATE game_event_totals SET account_since = account_since - make_interval(days => $1) WHERE account_since <> 'epoch'`} {
		if _, err := pool.Exec(ctx, sql, days); err != nil {
			t.Fatal(err)
		}
	}
}

// economySums is every balance: detail and sums together, for each account of
// that time. It does not use the audit.
func economySums(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (sums string, events int64) {
	t.Helper()
	if err := pool.QueryRow(ctx, `WITH history AS (
			SELECT account_key, item_index, kind, reason, delta, 1 AS events FROM game_events
			UNION ALL SELECT account_key, item_index, kind, reason, delta, events FROM game_event_totals
		) SELECT COALESCE(string_agg(line, E'\n' ORDER BY line), ''), COALESCE(sum(events), 0)::bigint FROM (
			SELECT concat_ws(' ', account_key, item_index, kind, reason, sum(delta), sum(events)) AS line, sum(events) AS events
			FROM history GROUP BY account_key, item_index, kind, reason) x`).Scan(&sums, &events); err != nil {
		t.Fatal(err)
	}
	return sums, events
}

// Each item is one line: days ago, account, reason, kind, delta, balance. A
// living item has a row in item_instances.
func TestEconomyCutRules(t *testing.T) {
	type step struct {
		days                  float64
		account, reason, kind string
		delta, balance        int
	}
	const a, b = "ecoowner", "ecopeer"
	sold := step{20, a, "shop_sale", "destroy", -1, 0}
	for _, test := range []struct {
		name   string
		living bool
		steps  []step
		want   string // remaining kinds
	}{
		{"hunted and sold", false, []step{{20, a, "kill", "create", 1, 1}, sold}, ""},
		{"hunted, used and discarded", false, []step{{20, a, "kill", "create", 9, 9}, {20, a, "consumable", "quantity", -1, 8},
			{19, a, "discard", "destroy", -8, 0}}, ""},
		{"expired on the ground", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "ground", "ground_drop", -1, 0},
			{20, a, "ground", "ground_expiry", 0, 0}}, ""},
		{"open on the ground", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "ground", "ground_drop", -1, 0}}, "create ground_drop"},
		{"kept", true, []step{{200, a, "kill", "create", 1, 1}, {100, a, "craft", "attributes", 0, 1}}, "create attributes"},
		{"changed owner and exists", true, []step{{200, a, "kill", "create", 1, 1}, {100, a, "trade", "transfer_out", -1, 0},
			{100, b, "trade", "transfer_in", 1, 1}}, "create transfer_out transfer_in"},
		{"changed owner and ended", false, []step{{25, a, "kill", "create", 1, 1}, {25, a, "trade", "transfer_out", -1, 0},
			{25, b, "trade", "transfer_in", 1, 1}, {20, b, "shop_sale", "destroy", -1, 0}}, "create transfer_out transfer_in destroy"},
		{"changed owner and ended long ago", false, []step{{225, a, "kill", "create", 1, 1}, {225, a, "trade", "transfer_out", -1, 0},
			{225, b, "trade", "transfer_in", 1, 1}, {40, b, "shop_sale", "destroy", -1, 0}}, ""},
		{"another player took it from the ground", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "ground", "ground_drop", -1, 0},
			{20, b, "ground", "ground_pickup", 1, 1}, {20, b, "shop_sale", "destroy", -1, 0}}, "create ground_drop ground_pickup destroy"},
		{"used in a recipe", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "craft", "destroy", -1, 0}}, "create destroy"},
		{"used in a recipe long ago", false, []step{{40, a, "kill", "create", 1, 1}, {40, a, "craft", "destroy", -1, 0}}, ""},
		{"without a reason", false, []step{{20, a, "unknown", "create", 1, 1}, sold}, "create destroy"},
		{"changed its index", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "consumable", "transform_out", -1, 0},
			{20, a, "consumable", "transform_in", 1, 1}, sold}, "create transform_out transform_in destroy"},
		{"created by a stack move", false, []step{{20, a, "stack", "create", 1, 1}, sold}, "create destroy"},
		{"grown by a stack move", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "stack", "quantity", 1, 2},
			{20, a, "shop_sale", "destroy", -2, 0}}, "create quantity destroy"},
		{"picked up twice", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "ground", "ground_drop", -1, 0},
			{20, a, "ground", "ground_pickup", 1, 1}, {20, a, "ground", "ground_pickup", 0, 1}, sold},
			"create ground_drop ground_pickup ground_pickup destroy"},
		{"picked up twice and dropped again", false, []step{{20, a, "kill", "create", 1, 1}, {20, a, "ground", "ground_drop", -1, 0},
			{20, a, "ground", "ground_pickup", 1, 1}, {20, a, "ground", "ground_pickup", 0, 1}, {20, a, "ground", "ground_drop", -1, 0},
			{20, a, "ground", "ground_expiry", 0, 0}}, "create ground_drop ground_pickup ground_pickup ground_drop ground_expiry"},
		{"taken from the drop of a mob", false, []step{{20, a, "ground", "ground_pickup", 1, 1}, sold}, ""},
		{"ended twice", false, []step{{20, a, "kill", "create", 1, 1}, sold, {20, a, "kill", "create", 1, 1}, sold}, "create destroy create destroy"},
		{"picked up twice long ago and exists", true, []step{{50, a, "kill", "create", 1, 1}, {40, a, "ground", "ground_drop", -1, 0},
			{40, a, "ground", "ground_pickup", 1, 1}, {39, a, "ground", "ground_pickup", 0, 1}}, "create ground_drop ground_pickup ground_pickup"},
		{"picked up twice today and exists", true, []step{{50, a, "kill", "create", 1, 1}, {40, a, "ground", "ground_drop", -1, 0},
			{40, a, "ground", "ground_pickup", 1, 1}, {0, a, "ground", "ground_pickup", 0, 1}}, "create ground_drop ground_pickup ground_pickup"},
		{"picked up twice long ago, then dropped, and exists", true, []step{{50, a, "kill", "create", 1, 1}, {40, a, "ground", "ground_drop", -1, 0},
			{40, a, "ground", "ground_pickup", 1, 1}, {39, a, "ground", "ground_pickup", 0, 1}, {38, a, "ground", "ground_drop", -1, 0},
			{38, a, "ground", "ground_pickup", 1, 1}}, "create ground_drop ground_pickup ground_pickup ground_drop ground_pickup"},
		{"gave its units to another stack", false, []step{{20, a, "kill", "create", 3, 3}, {20, a, "stack", "merge_out", -3, 0}}, "create merge_out"},
		{"gave its units long ago", false, []step{{40, a, "kill", "create", 3, 3}, {40, a, "stack", "merge_out", -3, 0}}, ""},
		{"received units and exists", true, []step{{200, a, "kill", "create", 3, 3}, {200, a, "stack", "merge_in", 3, 6},
			{20, a, "stack", "merge_in", 2, 8}}, "create merge_in"},
		{"used and filled again", true, []step{{35, a, "shop_purchase", "create", 50, 50}, {20, a, "consumable", "quantity", -1, 49},
			{20, a, "consumable", "quantity", 20, 69}, {1, a, "consumable", "quantity", -1, 68}}, "create quantity quantity"},
		{"filled long ago", true, []step{{50, a, "shop_purchase", "create", 50, 50}, {40, a, "consumable", "quantity", 20, 70}}, "create"},
		{"dropped many times and exists", true, []step{{50, a, "kill", "create", 1, 1}, {40, a, "ground", "ground_drop", -1, 0},
			{40, a, "ground", "ground_pickup", 1, 1}, {39, a, "ground", "ground_drop", -1, 0}, {39, a, "ground", "ground_pickup", 1, 1},
			{38, a, "ground", "ground_drop", -1, 0}, {38, a, "ground", "ground_pickup", 1, 1}}, "create ground_drop ground_pickup"},
		{"ended yesterday", false, []step{{20, a, "kill", "create", 1, 1}, {1, a, "shop_sale", "destroy", -1, 0}}, "create destroy"},
		{"ended, but the item row exists", true, []step{{20, a, "kill", "create", 1, 1}, sold}, "create destroy"},
		{"moved to another stack, but the item row exists", true, []step{{40, a, "kill", "create", 3, 3}, {40, a, "stack", "merge_out", -3, 0}}, "create merge_out"},
		{"moved to another stack and ended again", false, []step{{40, a, "kill", "create", 3, 3}, {40, a, "stack", "merge_out", -3, 0},
			{20, a, "kill", "create", 1, 1}, sold}, "create merge_out create destroy"},
	} {
		t.Run(test.name, func(t *testing.T) {
			st, ctx := economyStore(t)
			economyAccounts(t, st)
			if _, err := st.pool.Exec(ctx, `TRUNCATE game_events; UPDATE accounts SET created_at = now() - interval '300 days'`); err != nil {
				t.Fatal(err)
			}
			const uid = "10000000000040008000000000000001"
			if test.living {
				if _, err := st.pool.Exec(ctx, `UPDATE item_instances SET uid = $1::text::uuid WHERE account_key = 'ecoowner'`, uid); err != nil {
					t.Fatal(err)
				}
			}
			for _, s := range test.steps {
				if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after,created_at)
					VALUES(gen_random_uuid(),0,$1,$2,$3,$4::text::uuid,412,$5,$6,now() - $7 * interval '1 day')`,
					s.reason, s.kind, s.account, uid, s.delta, s.balance, s.days); err != nil {
					t.Fatal(err)
				}
			}
			before, events := economySums(t, ctx, st.pool)
			report := cutEconomy(t, ctx, st, testCut)
			rows := economyRows(t, ctx, st.pool, "true")
			if got := economyKinds(rows); got != test.want || report.Removed != int64(len(test.steps)-len(rows)) || report.Paused || report.Bytes == 0 {
				t.Fatalf("remaining %q, want %q: %+v", got, test.want, report)
			}
			after, stored := economySums(t, ctx, st.pool)
			if after != before || stored != events {
				t.Fatalf("sums before\n%s\nafter\n%s", before, after)
			}
			if again := cutEconomy(t, ctx, st, testCut); again.Removed != 0 {
				t.Fatalf("the second cut removed %d events", again.Removed)
			}
		})
	}
}

// The first events of an item are examined while it exists. It ends later, and
// the cut must still remove its complete history.
func TestEconomyCutFindsAnItemThatEndsLater(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	ageEconomy(t, ctx, st.pool, 3)
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 0 {
		t.Fatalf("a living item lost %d events", report.Removed)
	}
	uid := owner.Chars[0].Inv[0].UID
	owner.Chars[0].Inv[0] = model.Item{}
	economyContext(model.EconomyReasonShopSale, "sale", owner)
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 0 {
		t.Fatalf("a new sale lost %d events", report.Removed)
	}
	ageEconomy(t, ctx, st.pool, 3)
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 2 {
		t.Fatalf("removed %d of 2 events", report.Removed)
	}
	if rows := economyRows(t, ctx, st.pool, "item_uid=$1::text::uuid", uid); len(rows) != 0 {
		t.Fatalf("remaining %+v", rows)
	}
	if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.DifferenceTotal != 0 {
		t.Fatalf("%+v", report.Differences)
	}
}

// The audit finds the same defect with the same amounts after a cut of all ages.
func TestEconomyCutKeepsEachDifference(t *testing.T) {
	for _, defect := range economyDefects {
		t.Run(defect.name, func(t *testing.T) {
			st, ctx, _, _ := auditedStore(t)
			if _, err := st.pool.Exec(ctx, defect.inject); err != nil {
				t.Fatal(err)
			}
			ageEconomy(t, ctx, st.pool, 200)
			describe := func() string {
				report := auditEconomy(t, ctx, st, EconomyAuditConfig{MaxRows: 20})
				text, err := json.Marshal([]any{report.Differences, report.DifferenceTotal, report.HistoryDifferences,
					report.Accounts, report.Items, report.PendingAccounts, report.PendingItems})
				if err != nil {
					t.Fatal(err)
				}
				return string(text)
			}
			before := describe()
			sums, _ := economySums(t, ctx, st.pool)
			if report := cutEconomy(t, ctx, st, testCut); report.Removed == 0 {
				t.Fatal("the cut removed nothing")
			}
			if after := describe(); after != before {
				t.Fatalf("before %s\nafter  %s", before, after)
			}
			if after, _ := economySums(t, ctx, st.pool); after != sums {
				t.Fatalf("sums before\n%s\nafter\n%s", sums, after)
			}
		})
	}
}

// A new account with an old name must not receive the sums of the old account.
func TestEconomyCutSeparatesARecreatedAccount(t *testing.T) {
	for _, cutFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("cut before the removal=%t", cutFirst), func(t *testing.T) {
			st, ctx := economyStore(t)
			owner, _ := economyAccounts(t, st)
			owner.Chars[0].Gold = 4000
			economyContext(model.EconomyReasonKill, "mob death", owner)
			if err := st.SaveCriticalAccounts(owner); err != nil {
				t.Fatal(err)
			}
			ageEconomy(t, ctx, st.pool, 40)
			if cutFirst {
				cutEconomy(t, ctx, st, testCut)
			}
			if _, err := st.pool.Exec(ctx, `DELETE FROM accounts WHERE name_key='ecoowner'`); err != nil {
				t.Fatal(err)
			}
			again := postgresTestAccount("ecoowner", "EcoOwner", model.Item{Index: 412})
			again.CargoGold = 5
			if err := st.CreateAccount(again); err != nil {
				t.Fatal(err)
			}
			if !cutFirst {
				cutEconomy(t, ctx, st, testCut)
			}
			if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.DifferenceTotal != 0 || report.Accounts != 2 {
				t.Fatalf("%+v", report)
			}
			var old int64
			if err := st.pool.QueryRow(ctx, `SELECT sum(delta)::bigint FROM game_event_totals
				WHERE account_key='ecoowner' AND item_index=0`).Scan(&old); err != nil || old != 4000 {
				t.Fatalf("the old account has %d gold in the sums: %v", old, err)
			}
			// The new account also gets sums, on the same key and in the same table.
			ageEconomy(t, ctx, st.pool, 40)
			if report := cutEconomy(t, ctx, st, testCut); report.Removed == 0 {
				t.Fatal("the cut removed nothing from the new account")
			}
			if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.DifferenceTotal != 0 {
				t.Fatalf("%+v", report.Differences)
			}
		})
	}
}

// A difference is evidence. The cut stays stopped until an operator continues
// it, also when the difference disappears.
func TestEconomyCutStopsAfterADifference(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	ageEconomy(t, ctx, st.pool, 200)
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{MaxRows: 5})
	defer auditor.Close()
	run := func() EconomyCutReport {
		t.Helper()
		audit, err := auditor.Run(ctx, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		report, err := auditor.Cut(ctx, testCut, audit)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	gold := func(value int) {
		t.Helper()
		if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}',to_jsonb($1::integer)) WHERE name_key='ecopeer'`, value); err != nil {
			t.Fatal(err)
		}
	}
	gold(999)
	if report := run(); !report.Paused || report.Removed != 0 {
		t.Fatalf("after a difference: %+v", report)
	}
	gold(50)
	if report := run(); !report.Paused || report.Removed != 0 {
		t.Fatalf("after the difference disappeared: %+v", report)
	}
	if page, err := st.ListEconomyTotals(ctx, control.EconomyTotalsQuery{Account: "ecopeer", Limit: 10}); err != nil || !page.CutPaused || len(page.Entries) != 0 {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE game_event_cut SET paused_at = NULL`); err != nil {
		t.Fatal(err)
	}
	if report := run(); report.Paused || report.Removed == 0 {
		t.Fatalf("after the operator continued: %+v", report)
	}
	var completed bool
	if err := st.pool.QueryRow(ctx, `SELECT completed_at > now() - interval '1 minute' FROM game_event_cut`).Scan(&completed); err != nil || !completed {
		t.Fatalf("completed=%t %v", completed, err)
	}
	// A payment that needs a review says nothing about items or gold.
	if report, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now(), DifferenceTotal: 1}); err != nil || report.Paused {
		t.Fatalf("%+v %v", report, err)
	}
}

// The finding of a pause must survive a failure before it is stored, also when
// the other channel owns the audit afterwards. A process that keeps the complete
// history must store it too.
func TestEconomyCutStoresThePauseLater(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	ageEconomy(t, ctx, st.pool, 200)
	first, second := st.NewEconomyAuditor(EconomyAuditConfig{}), st.NewEconomyAuditor(EconomyAuditConfig{})
	defer first.Close()
	defer second.Close()
	found := &EconomyAuditReport{Until: time.Now(), HistoryDifferences: 1}
	paused := func(auditor *EconomyAuditor) {
		t.Helper()
		clean, err := auditor.Run(ctx, time.Now())
		if err != nil || clean.HistoryDifferences != 0 {
			t.Fatalf("%+v %v", clean, err)
		}
		if report, err := auditor.Cut(ctx, testCut, clean); err != nil || !report.Paused || report.Removed != 0 {
			t.Fatalf("%+v %v", report, err)
		}
		if _, err := st.pool.Exec(ctx, `UPDATE game_event_cut SET paused_at = NULL, completed_at = now() - interval '3 days'`); err != nil {
			t.Fatal(err)
		}
	}

	// The audit lock is lost, but the database answers.
	if err := first.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, first.conn.PgConn().PID()); err != nil {
		t.Fatal(err)
	}
	if report, err := first.Cut(ctx, testCut, found); err == nil || report.Removed != 0 {
		t.Fatalf("a cut without the lock ran: %+v", report)
	}
	paused(second)

	// The database does not answer, and the other process still owns the audit.
	second.Close()
	if err := first.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := first.Cut(stopped, testCut, found); err == nil {
		t.Fatal("a cut without the database ran")
	}
	first.Close()
	if err := second.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	batch, err := pgx.ConnectConfig(ctx, st.pool.Config().ConnConfig.Copy()) // a slow batch of the other process
	if err != nil {
		t.Fatal(err)
	}
	defer batch.Close(ctx)
	if _, err := batch.Exec(ctx, `BEGIN; SELECT 1 FROM game_event_cut FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	committed := make(chan error, 1)
	go func() {
		time.Sleep(1500 * time.Millisecond)
		_, err := batch.Exec(ctx, `COMMIT`)
		committed <- err
	}()
	if _, err := first.Run(ctx, time.Now()); !errors.Is(err, ErrEconomyAuditBusy) || <-committed != nil {
		t.Fatalf("the audit of the first process returned %v", err)
	}
	paused(second)

	off := EconomyCutConfig{Off: true}
	if report, err := second.Cut(ctx, off, found); err != nil || report.Paused || report.Removed != 0 || report.Bytes == 0 {
		t.Fatalf("%+v %v", report, err)
	}
	if report, err := second.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now()}); err != nil || !report.Paused || report.Removed != 0 || report.Behind < 3*economyDay {
		t.Fatalf("%+v %v", report, err)
	}
}

// A player drops and takes one item every second day. The cut runs each day, so
// it examines a pickup before the next drop is old.
func TestEconomyCutRemovesOldPairsDayByDay(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	ageEconomy(t, ctx, st.pool, 60)
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after,created_at)
		SELECT gen_random_uuid(),0,'ground',CASE WHEN n%2=0 THEN 'ground_drop' ELSE 'ground_pickup' END,account_key,item_uid,item_index,
			CASE WHEN n%2=0 THEN -1 ELSE 1 END*balance_after,CASE WHEN n%2=0 THEN 0 ELSE balance_after END,now()-(50-n)*interval '1 day'
		FROM game_events, generate_series(0,11) n WHERE kind = 'ground_pickup' ORDER BY n`); err != nil {
		t.Fatal(err)
	}
	sums, events := economySums(t, ctx, st.pool)
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for day := 25; day >= 0; day-- {
		if report, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: now.Add(-time.Duration(day) * economyDay)}); err != nil || report.Paused {
			t.Fatalf("%+v %v", report, err)
		}
	}
	// The first pair moved the item to another player, so it stays with the last one.
	if kinds := economyKinds(economyRows(t, ctx, st.pool, `kind IN ('ground_drop','ground_pickup')`)); kinds != "ground_drop ground_pickup ground_drop ground_pickup" {
		t.Fatal(kinds)
	}
	if after, stored := economySums(t, ctx, st.pool); after != sums || stored != events {
		t.Fatalf("%d of %d events", stored, events)
	}
}

// A duplicated pickup of an old item is compared with an event that is older
// than both rules. The next audit must still find it.
func TestEconomyCutKeepsADoublePickup(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	ageEconomy(t, ctx, st.pool, 40)
	cutEconomy(t, ctx, st, testCut)
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after)
		SELECT gen_random_uuid(),0,'ground','ground_pickup',account_key,item_uid,item_index,0,balance_after
		FROM game_events WHERE kind = 'ground_pickup'`); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.GrowthTotal != 1 || report.Growth[0].Kind != EconomyGrowthDoublePickup {
			t.Fatalf("%+v", report.Growth)
		}
		cutEconomy(t, ctx, st, testCut)
	}
}

// A transaction can commit after another one with a higher id. The cut must
// not remove this new event, and it must not leave it behind.
func TestEconomyCutWaitsForAnEarlierID(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	ageEconomy(t, ctx, st.pool, 40)
	cutEconomy(t, ctx, st, testCut) // the registration
	const event = `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,delta,balance_after)
		VALUES (gen_random_uuid(),0,'kill','gold','ecoowner',5,5)`
	conn, err := pgx.ConnectConfig(ctx, st.pool.Config().ConnConfig.Copy()) // the test pool can have one connection
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	slow, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := slow.Exec(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, event); err != nil {
		t.Fatal(err)
	}
	cutEconomy(t, ctx, st, testCut)
	if err := slow.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 0 {
		t.Fatalf("removed %d new events", report.Removed)
	}
	ageEconomy(t, ctx, st.pool, 3)
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 2 {
		t.Fatalf("removed %d of 2 events", report.Removed)
	}
}

// The server can stop for some days after an unusual gain. The first audit then
// continues where the last one ended, and the cut keeps the event until then.
func TestEconomyAuditContinuesAfterALongStop(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	ageEconomy(t, ctx, st.pool, 40)
	// Without an earlier cut, the caller selects the start.
	if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); time.Since(report.Since) > 2*time.Hour {
		t.Fatalf("since %s", report.Since)
	}
	cutEconomy(t, ctx, st, testCut)
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after)
		SELECT gen_random_uuid(),0,'ground','ground_pickup',account_key,item_uid,item_index,0,balance_after
		FROM game_events WHERE kind = 'ground_pickup'`); err != nil {
		t.Fatal(err)
	}
	ageEconomy(t, ctx, st.pool, 5)
	if _, err := st.pool.Exec(ctx, `UPDATE game_event_cut SET audited_at = audited_at - interval '5 days'`); err != nil {
		t.Fatal(err)
	}
	report := auditEconomy(t, ctx, st, EconomyAuditConfig{})
	if report.GrowthTotal != 1 || report.Growth[0].Kind != EconomyGrowthDoublePickup || time.Since(report.Since) < 5*economyDay {
		t.Fatalf("since %s: %+v", report.Since, report.Growth)
	}
	cutEconomy(t, ctx, st, testCut)
	if report := auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.GrowthTotal != 0 || time.Since(report.Since) > economyDay {
		t.Fatalf("since %s: %+v", report.Since, report.Growth)
	}
}

// One event has the time of a clock that was a year ahead, and one event of a
// clock that was behind. One event is newer than the last audit that examined it.
func TestEconomyCutKeepsNewEvents(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	ageEconomy(t, ctx, st.pool, 40)
	cutEconomy(t, ctx, st, testCut) // the registration
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,delta,balance_after,created_at)
		SELECT gen_random_uuid(),0,'kill','gold','ecoowner',5,5,now()-days*interval '1 day'
		FROM unnest(ARRAY[6,-365,4,1,9]::integer[]) WITH ORDINALITY x(days, place) ORDER BY place`); err != nil {
		t.Fatal(err)
	}
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, test := range []struct {
		since   time.Duration
		removed int64
	}{{5 * economyDay, 1}, {6 * time.Hour, 1}, {6 * time.Hour, 0}} {
		report, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Since: now.Add(-test.since), Until: now})
		if err != nil || report.Removed != test.removed {
			t.Fatalf("since %s: %+v %v", test.since, report, err)
		}
	}
}

// A statement timeout makes the batch smaller. The cut must not stay at the
// same position forever.
func TestEconomyCutReducesASlowBatch(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 200)
	if _, err := st.pool.Exec(ctx, `CREATE FUNCTION slow_cut() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF (SELECT count(*) FROM gone) > 100 THEN PERFORM pg_sleep(10); END IF; RETURN NULL; END $$;
		CREATE TRIGGER slow_cut AFTER DELETE ON game_events REFERENCING OLD TABLE AS gone FOR EACH STATEMENT EXECUTE FUNCTION slow_cut()`); err != nil {
		t.Fatal(err)
	}
	saved := economyCutTimeout
	economyCutTimeout = 500 * time.Millisecond
	defer func() { economyCutTimeout = saved }()
	sums, events := economySums(t, ctx, st.pool)
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 602 {
		t.Fatalf("%+v", report)
	}
	if after, stored := economySums(t, ctx, st.pool); after != sums || stored != events {
		t.Fatalf("%d of %d events", stored, events)
	}
}

func TestEconomyCutReducesASlowMonth(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_event_totals(account_key,account_since,day,item_index,reason,kind,events,delta,first_at,last_at)
			SELECT 'old'||n,'epoch',(date_trunc('month',now()-interval '200 days')+d*interval '1 day')::date,0,'kill','gold',2,5,now(),now()
			FROM generate_series(1,120) n, generate_series(3,5) d;
		CREATE FUNCTION slow_month() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF (SELECT count(DISTINCT account_key) FROM gone) > 10 THEN PERFORM pg_sleep(10); END IF; RETURN NULL; END $$;
		CREATE TRIGGER slow_month AFTER DELETE ON game_event_totals REFERENCING OLD TABLE AS gone FOR EACH STATEMENT EXECUTE FUNCTION slow_month()`); err != nil {
		t.Fatal(err)
	}
	saved := economyCutTimeout
	economyCutTimeout = 500 * time.Millisecond
	defer func() { economyCutTimeout = saved }()
	cutEconomy(t, ctx, st, testCut)
	var accounts, events, delta int
	if err := st.pool.QueryRow(ctx, `SELECT count(*), sum(events), sum(delta) FROM game_event_totals
		WHERE account_key LIKE 'old%' AND day = date_trunc('month', day)::date`).Scan(&accounts, &events, &delta); err != nil || accounts != 120 || events != 720 || delta != 1800 {
		t.Fatalf("accounts=%d events=%d delta=%d %v", accounts, events, delta, err)
	}
}

// Another process can take a lost audit lock and find a difference. The cut of
// this process must then end.
func TestEconomyCutEndsWithTheAuditLock(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 20_000)
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	pid := auditor.conn.PgConn().PID()
	var group sync.WaitGroup
	group.Go(func() {
		for removed := int64(0); removed == 0; time.Sleep(time.Millisecond) {
			if err := st.pool.QueryRow(ctx, `SELECT COALESCE(max(removed), 0) FROM game_event_cut`).Scan(&removed); err != nil {
				t.Error(err)
				return
			}
		}
		if _, err := st.pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, pid); err != nil {
			t.Error(err)
		}
	})
	report, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now()})
	group.Wait()
	if err == nil || report.Removed == 0 || report.Removed >= 60_000 {
		t.Fatalf("%+v %v", report, err)
	}
}

func TestEconomyCutNeedsTheAuditLock(t *testing.T) {
	st, ctx := economyStore(t)
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	clean := &EconomyAuditReport{Until: time.Now()}
	if _, err := auditor.Cut(ctx, testCut, clean); err == nil {
		t.Fatal("a cut without an audit ran")
	}
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []EconomyCutConfig{{Short: -1}, {Short: 2, Long: 1, Monthly: 3}, {Short: 1, Long: 3, Monthly: 2}} {
		if _, err := auditor.Cut(ctx, cfg, clean); err == nil {
			t.Fatalf("%+v accepted", cfg)
		}
	}
	if _, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{}); err == nil {
		t.Fatal("an empty audit was accepted")
	}
	if _, err := st.pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, auditor.conn.PgConn().PID()); err != nil {
		t.Fatal(err)
	}
	if _, err := auditor.Cut(ctx, testCut, clean); err == nil {
		t.Fatal("a cut without the lock ran")
	}
}

// largeEconomy adds many hunting items and gold rewards of both accounts.
func largeEconomy(t *testing.T, ctx context.Context, pool *pgxpool.Pool, items int) {
	t.Helper()
	ageEconomy(t, ctx, pool, 250) // the events before these must be older
	if _, err := pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after,created_at)
		SELECT gen_random_uuid(), 0, e.reason, e.kind, CASE n % 2 WHEN 0 THEN 'ecoowner' ELSE 'ecopeer' END,
			CASE WHEN e.kind <> 'gold' THEN md5('large' || n)::uuid END, CASE WHEN e.kind <> 'gold' THEN 400 + n % 50 ELSE 0 END,
			e.delta, e.balance, now() - interval '200 days' + n * interval '1 minute'
		FROM generate_series(1, $1) n, LATERAL (VALUES (1, 'kill', 'create', 1, 1), (2, 'kill', 'gold', n, 5), (3, 'shop_sale', 'destroy', -1, 0))
			AS e(place, reason, kind, delta, balance) ORDER BY n, e.place`, items); err != nil {
		t.Fatal(err)
	}
}

// PostgreSQL ends the connection at different points of the cut. No event may
// be lost or counted twice.
func TestEconomyCutSurvivesALostConnection(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 20_000)
	sums, events := economySums(t, ctx, st.pool)
	ends := 0
	for attempt := range 40 {
		auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
		if err := auditor.acquire(ctx); err != nil {
			t.Fatal(err)
		}
		var group sync.WaitGroup
		done := make(chan struct{})
		group.Go(func() {
			time.Sleep(time.Duration(60+attempt*13%90) * time.Millisecond)
			for ended := false; !ended; time.Sleep(time.Millisecond) {
				select {
				case <-done:
					return
				default:
				}
				if err := st.pool.QueryRow(ctx, `SELECT COALESCE(bool_or(pg_terminate_backend(pid)), false) FROM pg_stat_activity
					WHERE datname = current_database() AND pid <> pg_backend_pid() AND state <> 'idle' AND query LIKE '%game_event%'`).Scan(&ended); err != nil {
					t.Error(err)
					return
				}
			}
		})
		report, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now()})
		close(done)
		group.Wait()
		auditor.Close()
		after, stored := economySums(t, ctx, st.pool)
		if after != sums || stored != events {
			t.Fatalf("attempt %d (%v): %d of %d events", attempt, err, stored, events)
		}
		if err == nil && report.Removed == 0 {
			break
		} else if err != nil {
			ends++
		}
	}
	report := cutEconomy(t, ctx, st, testCut)
	var removed, stored int64
	if err := st.pool.QueryRow(ctx, `SELECT (SELECT removed FROM game_event_cut), (SELECT sum(events)::bigint FROM game_event_totals)`).
		Scan(&removed, &stored); err != nil || removed != stored || removed != 60_002 {
		t.Fatalf("position says %d and the sums %d, the last run %d: %v", removed, stored, report.Removed, err)
	}
	if ends < 3 {
		t.Fatalf("only %d interruptions", ends)
	}
	t.Logf("%d interruptions", ends)
}

// Two processes cut, a player saves and the audit reads, all together.
func TestEconomyCutWithConcurrentWork(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 20_000)
	// The generated history explains no real balance, so give it to an old account.
	if _, err := st.pool.Exec(ctx, `UPDATE game_events SET account_key = 'removed' WHERE created_at > now() - interval '201 days'`); err != nil {
		t.Fatal(err)
	}
	var events int64
	if _, events = economySums(t, ctx, st.pool); events != 60_004 {
		t.Fatalf("%d events", events)
	}
	var cuts, saves sync.WaitGroup
	failures := make(chan error, 8)
	for range 2 {
		cuts.Go(func() {
			auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
			defer auditor.Close()
			conn, err := auditor.connect(ctx, nil) // without the audit lock
			if err == nil {
				auditor.conn = conn
				_, err = auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now()})
			}
			if err != nil {
				failures <- err
			}
		})
	}
	stop := make(chan struct{})
	saved := 0
	saves.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			owner.Chars[0].Gold++
			economyContext(model.EconomyReasonKill, "mob death", owner)
			if err := st.SaveCriticalAccounts(owner); err != nil {
				failures <- err
				return
			}
			saved++
		}
	})
	audits := 0
	done := make(chan struct{})
	go func() { cuts.Wait(); close(done) }()
	for running := true; running; {
		report := auditEconomy(t, ctx, st, EconomyAuditConfig{})
		if report.DifferenceTotal != 0 {
			t.Fatalf("audit during the cut: %+v", report.Differences)
		}
		audits++
		select {
		case <-done:
			running = false
		default:
		}
	}
	close(stop)
	saves.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	_, stored := economySums(t, ctx, st.pool)
	var removed int64
	if err := st.pool.QueryRow(ctx, `SELECT removed FROM game_event_cut`).Scan(&removed); err != nil || removed < 60_000 {
		t.Fatalf("removed %d: %v", removed, err)
	}
	if saved == 0 || stored != events+int64(saved) {
		t.Fatalf("%d events after %d saves", stored, saved)
	}
	t.Logf("%d saves and %d audits during two cuts", saved, audits)
}

func TestEconomyCutMakesMonthlySums(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 20_000)
	sums, events := economySums(t, ctx, st.pool)
	daily := testCut
	daily.Monthly = 400 * economyDay
	cutEconomy(t, ctx, st, daily)
	rows := func(where string) (n int) {
		t.Helper()
		if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM game_event_totals WHERE `+where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	days := rows("true")
	cutEconomy(t, ctx, st, testCut)
	if months := rows("true"); months*5 > days {
		t.Fatalf("%d monthly rows from %d daily rows", months, days)
	}
	if after, stored := economySums(t, ctx, st.pool); after != sums || stored != events {
		t.Fatalf("%d of %d events", stored, events)
	}
	if n := rows("extract(day FROM day) <> 1"); n != 0 {
		t.Fatalf("%d daily rows remain", n)
	}
	// An item can end long after its first event. Its old events then belong to
	// a month that is already complete.
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after,created_at)
		VALUES (gen_random_uuid(),0,'kill','create','ecoowner',md5('late')::uuid,777,1,1,now()-interval '190 days'),
			(gen_random_uuid(),0,'shop_sale','destroy','ecoowner',md5('late')::uuid,777,-1,0,now()-interval '5 days')`); err != nil {
		t.Fatal(err)
	}
	if report := cutEconomy(t, ctx, st, testCut); report.Removed != 2 {
		t.Fatalf("%+v", report)
	}
	if n := rows("item_index = 777 AND kind = 'create' AND extract(day FROM day) = 1"); n != 1 {
		t.Fatal("the old event did not join its month")
	}
	page, err := st.ListEconomyTotals(ctx, control.EconomyTotalsQuery{Account: "ecoowner", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	newest, oldest := page.Entries[0], page.Entries[len(page.Entries)-1]
	if newest.Month || newest.ItemID != 777 || newest.Delta != -1 || newest.Events != 1 || newest.Reason != "shop_sale" || newest.Kind != "destroy" ||
		!oldest.Month || !strings.HasSuffix(oldest.Day, "-01") || oldest.From.After(oldest.To) {
		t.Fatalf("newest %+v oldest %+v", newest, oldest)
	}
}

func TestListEconomyTotalsPages(t *testing.T) {
	st, ctx := economyStore(t)
	economyAccounts(t, st)
	largeEconomy(t, ctx, st.pool, 3000)
	cutEconomy(t, ctx, st, testCut)
	var want int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM game_event_totals WHERE account_key='ecopeer'`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var days []string
	for offset := 0; ; {
		page, err := st.ListEconomyTotals(ctx, control.EconomyTotalsQuery{Account: "ecopeer", Offset: offset, Limit: 40})
		if err != nil || page.AsOf.IsZero() || page.CutPaused {
			t.Fatal(page, err)
		}
		for _, entry := range page.Entries {
			seen[fmt.Sprint(entry.Day, entry.ItemID, entry.Reason, entry.Kind)] = true
			days = append(days, entry.Day)
		}
		if offset = page.NextOffset; offset == 0 {
			break
		}
	}
	slices.Reverse(days)
	if len(seen) != want || want < 50 || !slices.IsSorted(days) {
		t.Fatalf("%d of %d rows, in order=%t", len(seen), want, slices.IsSorted(days))
	}
	for _, q := range []control.EconomyTotalsQuery{{Limit: 10}, {Account: "ecopeer"}, {Account: "ecopeer", Limit: 101}, {Account: "bad name", Limit: 1}, {Account: "ecopeer", Limit: 1, Offset: -1}} {
		if _, err := st.ListEconomyTotals(ctx, q); err == nil {
			t.Fatalf("%+v accepted", q)
		}
	}
}

func TestEconomyCutRefusesAReadOnlyStoreAndStops(t *testing.T) {
	st, ctx := economyStore(t)
	reader := newPostgresStore(st.pool, PostgresConfig{})
	reader.readOnly = true
	auditor := reader.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if err := auditor.acquire(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := auditor.Cut(ctx, testCut, &EconomyAuditReport{Until: time.Now()}); err == nil {
		t.Fatal("a read-only store ran the cut")
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	auditor.store = st
	if _, err := auditor.Cut(stopped, testCut, &EconomyAuditReport{Until: time.Now()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a stopped cut returned %v", err)
	}
}
