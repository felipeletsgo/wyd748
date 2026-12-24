package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

func auditEconomy(t *testing.T, ctx context.Context, st *PostgresStore, cfg EconomyAuditConfig) *EconomyAuditReport {
	t.Helper()
	cfg.MaxRows = max(cfg.MaxRows, 20)
	auditor := st.NewEconomyAuditor(cfg)
	defer auditor.Close()
	report, err := auditor.Run(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func auditKinds(report *EconomyAuditReport) string {
	kinds := make([]string, len(report.Differences))
	for i, difference := range report.Differences {
		kinds[i] = difference.Kind + ":" + difference.Account
	}
	slices.Sort(kinds)
	return strings.Join(kinds, " ")
}

func growthKinds(report *EconomyAuditReport) string {
	kinds := make([]string, len(report.Growth))
	for i, growth := range report.Growth {
		kinds[i] = fmt.Sprintf("%s:%s:%s:%d", growth.Kind, growth.Account, growth.Reason, growth.Amount)
	}
	slices.Sort(kinds)
	return strings.Join(kinds, " ")
}

// auditedStore holds two players after a trade, a ground move and a Donate
// credit, and one website account that never entered the game.
func auditedStore(t *testing.T) (*PostgresStore, context.Context, *model.Account, *model.Account) {
	t.Helper()
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	stack := owner.Chars[0].Inv[0]
	owner.Chars[0].Inv[0], peer.Chars[0].Inv[5] = model.Item{}, stack
	owner.Chars[0].Gold, peer.Chars[0].Gold = 700, 300
	economyContext(model.EconomyReasonTrade, "exchange", owner, peer)
	if err := st.SaveCriticalAccounts(owner, peer); err != nil {
		t.Fatal(err)
	}
	peer.Chars[0].Inv[5] = model.Item{}
	economyContext(model.EconomyReasonGround, "drop", peer).Dropped = []model.EconomyGroundItem{{Account: "ecopeer", Item: stack}}
	if err := st.SaveCriticalAccounts(peer); err != nil {
		t.Fatal(err)
	}
	owner.Chars[0].Inv[7] = stack
	economyContext(model.EconomyReasonGround, "pickup", owner).Picked = []model.EconomyGroundItem{{Account: "ecoowner", Item: stack}}
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	owner.Donate = 40
	economyContext(model.EconomyReasonPremium, "credit", owner)
	if err := st.SaveDonateAccount(owner, nil, []DonateLedgerEntry{
		{Account: "ecoowner", Delta: 50, BalanceAfter: 50, Kind: DonateKindCredit},
		{Account: "ecoowner", Delta: -10, BalanceAfter: 40, Kind: DonateKindPurchase}}, 0); err != nil {
		t.Fatal(err)
	}
	web := &model.Account{Name: "webplayer", PasswordHash: "hash", Chars: []model.Char{}}
	web.Cargo[0] = model.Item{Index: 3314, Eff: [6]byte{61, 5}}
	snapshot, err := snapshotAccount(web)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO accounts(name_key,payload) VALUES($1,$2)`, snapshot.key, snapshot.payload); err != nil {
		t.Fatal(err)
	}
	return st, ctx, owner, peer
}

const (
	economyDefectSlot  = `payload=jsonb_set(payload,'{chars,0,inv,%d}',(%s)) WHERE name_key='%s'`
	economyDefectStack = `SELECT payload#>'{chars,0,inv,7}' FROM accounts WHERE name_key='ecoowner'`
)

// economyDefects are the contradictions that the audit must find.
var economyDefects = []struct{ name, inject, want string }{
	{"valid", `SELECT 1`, ""},
	{"gold", `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','900') WHERE name_key='ecoowner'`, "gold:ecoowner"},
	{"lost gold event", `DELETE FROM game_events WHERE kind='gold' AND account_key='ecopeer' AND reason='trade'`, "gold:ecopeer"},
	{"copied item", `UPDATE accounts SET ` + fmt.Sprintf(economyDefectSlot, 9, economyDefectStack, "ecopeer"), "item_two_owners:ecopeer item_units:ecopeer"},
	{"copied inside one account", `UPDATE accounts SET ` + fmt.Sprintf(economyDefectSlot, 9, economyDefectStack, "ecoowner"),
		"item_repeated:ecoowner item_units:ecoowner"},
	{"copied from a website account", `UPDATE accounts SET ` + fmt.Sprintf(economyDefectSlot, 9,
		`SELECT payload#>'{cargo,0}' FROM accounts WHERE name_key='webplayer'`, "ecopeer"),
		"item_two_owners:webplayer item_units:ecopeer item_unrecorded:ecopeer"},
	{"created item", `UPDATE accounts SET ` + fmt.Sprintf(economyDefectSlot, 9,
		`SELECT jsonb_set(payload#>'{chars,0,inv,7}','{uid}','"00000000000040008000000000000001"') FROM accounts WHERE name_key='ecoowner'`, "ecopeer"),
		"item_units:ecopeer item_unrecorded:ecopeer"},
	{"missing item", `UPDATE accounts SET payload=payload#-'{chars,0,inv,7,uid}'#-'{chars,0,inv,7,index}'#-'{chars,0,inv,7,eff}' WHERE name_key='ecoowner'`,
		"item_missing:ecoowner item_units:ecoowner"},
	{"missing item row", `DELETE FROM item_instances WHERE account_key='ecoowner'`, "item_unrecorded:ecoowner"},
	{"larger stack", `UPDATE accounts SET payload=jsonb_set(payload,'{chars,0,inv,7,eff,1}','99') WHERE name_key='ecoowner'`,
		"item_changed:ecoowner item_units:ecoowner"},
	{"no identity", `UPDATE accounts SET payload=payload#-'{chars,0,inv,7,uid}' WHERE name_key='ecoowner'`,
		"item_identity:ecoowner item_missing:ecoowner"},
	{"donate", `UPDATE accounts SET payload=jsonb_set(payload,'{donate}','41') WHERE name_key='ecoowner'`, "donate:ecoowner"},
	{"donate without a ledger", `UPDATE accounts SET payload=jsonb_set(payload,'{donate}','1') WHERE name_key='ecopeer'`, "donate:ecopeer"},
	{"unreadable", `UPDATE accounts SET payload='{"name":7}' WHERE name_key='ecopeer'`, "account_unreadable:ecopeer"},
}

func TestEconomyAuditFindsEachDefect(t *testing.T) {
	for _, test := range economyDefects {
		t.Run(test.name, func(t *testing.T) {
			st, ctx, _, _ := auditedStore(t)
			tag, err := st.pool.Exec(ctx, test.inject)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("injection changed %d rows: %v", tag.RowsAffected(), err)
			}
			report := auditEconomy(t, ctx, st, EconomyAuditConfig{MaxRows: 20})
			if got := auditKinds(report); got != test.want || report.DifferenceTotal != len(report.Differences) {
				t.Fatalf("got %q, want %q: %+v", got, test.want, report)
			}
			if report.Accounts != 3 || report.PendingAccounts != 1 || report.PendingItems != 1 {
				t.Fatalf("totals %+v", report)
			}
		})
	}
}

// Old accounts exist without a complete history. None is a false alarm.
func TestEconomyAuditAcceptsOldAccounts(t *testing.T) {
	pool, ctx := installSchemaFixture(t, oldestUpgradableSchema)
	st := newPostgresStore(pool, PostgresConfig{})
	old := postgresTestAccount("oldplayer", "OldPlayer", model.Item{Index: 412, Eff: [6]byte{61, 7}})
	old.Chars[0].Gold, old.CargoGold = 1000, 5
	old.Cargo[1] = model.Item{Index: model.MountBabyBase, Eff: [6]byte{61, 9}}
	insertFixtureAccount(t, ctx, pool, old)
	web := &model.Account{Name: "webplayer", PasswordHash: "hash", Chars: []model.Char{}}
	web.Cargo[0] = model.Item{Index: 3314, Eff: [6]byte{61, 5}}
	snapshot, err := snapshotAccount(web)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO accounts(name_key,payload) VALUES($1,$2)`, snapshot.key, snapshot.payload); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE accounts SET version=9 WHERE name_key='oldplayer'`); err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool, oldestUpgradableSchema); err != nil {
		t.Fatal(err)
	}
	report := auditEconomy(t, ctx, st, EconomyAuditConfig{})
	if report.DifferenceTotal != 0 || report.GrowthTotal != 0 || report.PendingAccounts != 1 || report.PendingItems != 1 {
		t.Fatalf("after the upgrade: %+v", report)
	}
	// The baseline is strict: a later edit of the old account is a difference.
	if _, err := pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','6') WHERE name_key='oldplayer'`); err != nil {
		t.Fatal(err)
	}
	if got := auditKinds(auditEconomy(t, ctx, st, EconomyAuditConfig{})); got != "gold:oldplayer" {
		t.Fatalf("edited old account: %q", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','5') WHERE name_key='oldplayer'`); err != nil {
		t.Fatal(err)
	}
	// The player leaves without a change. This write still records the starter
	// items as a registration, not as a gain of the session.
	web.Economy = &model.EconomyOperation{Reason: model.EconomyReasonSession, Channel: 1}
	if err := st.SaveCriticalAccounts(web); err != nil {
		t.Fatal(err)
	}
	report = auditEconomy(t, ctx, st, EconomyAuditConfig{})
	if report.DifferenceTotal != 0 || report.GrowthTotal != 0 || report.PendingAccounts != 0 {
		t.Fatalf("after the first write: %+v", report)
	}
	if rows := economyRows(t, ctx, pool, "account_key='webplayer'"); len(rows) != 1 || rows[0].Reason != "registration" {
		t.Fatalf("starter items recorded as %+v", rows)
	}
	// A new account can take the name of a deleted account.
	if _, err := pool.Exec(ctx, `DELETE FROM accounts WHERE name_key='oldplayer'`); err != nil {
		t.Fatal(err)
	}
	again := postgresTestAccount("oldplayer", "OldPlayer", model.Item{Index: 412})
	if err := st.CreateAccount(again); err != nil {
		t.Fatal(err)
	}
	if report = auditEconomy(t, ctx, st, EconomyAuditConfig{}); report.DifferenceTotal != 0 {
		t.Fatalf("after the second registration: %+v", report)
	}
}

func TestEconomyAuditReadsAlternateFaceWithoutIdentity(t *testing.T) {
	st, ctx, owner, _ := auditedStore(t)
	owner.Chars[0].Equip[0] = model.Item{Index: 21}
	economyContext(model.EconomyReasonQuest, "", owner)
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	// Old servers stored the other form with the UID of the visible face.
	owner.Chars[0].Evolution = "celestial"
	owner.Chars[0].AlternateCelestial = &model.CelestialForm{Evolution: "subcelestial", Face: owner.Chars[0].Equip[0], Score: owner.Chars[0].Score}
	payload, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=$1 WHERE name_key='ecoowner'`, payload); err != nil {
		t.Fatal(err)
	}
	report := auditEconomy(t, ctx, st, EconomyAuditConfig{})
	if report.DifferenceTotal != 0 || report.PendingItems != 2 {
		t.Fatalf("%+v", report)
	}
}

func TestEconomyAuditReportsGrowth(t *testing.T) {
	st, ctx, owner, peer := auditedStore(t)
	last := economyRows(t, ctx, st.pool, "true")
	report := auditEconomy(t, ctx, st, EconomyAuditConfig{GoldPerHour: 1})
	if report.GrowthTotal != 0 || report.MaxGoldHour != 0 {
		t.Fatalf("valid history of %d events: %+v", len(last), report)
	}
	owner.Chars[0].Gold += 500
	owner.Chars[0].Inv[20] = model.Item{Index: 413, Eff: [6]byte{61, 3}}
	economyContext(model.EconomyReasonSession, "autosave", owner)
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	owner.Chars[0].Inv[21] = model.Item{Index: 414}
	owner.Economy = nil
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	owner.Chars[0].Gold, peer.Chars[0].Gold = owner.Chars[0].Gold-100, peer.Chars[0].Gold+150
	economyContext(model.EconomyReasonTrade, "exchange", owner, peer)
	if err := st.SaveCriticalAccounts(owner, peer); err != nil {
		t.Fatal(err)
	}
	peer.Chars[0].Gold += 2000
	economyContext(model.EconomyReasonShopSale, "", peer)
	if err := st.SaveCriticalAccounts(peer); err != nil {
		t.Fatal(err)
	}
	report = auditEconomy(t, ctx, st, EconomyAuditConfig{GoldPerHour: 1999})
	want := "gold_per_hour:ecopeer::2000 unexplained_gold:ecoowner:session:500 unexplained_gold:ecopeer:trade:50 " +
		"unexplained_item:ecoowner:session:3 unexplained_item:ecoowner:unknown:1"
	if got := growthKinds(report); got != want || report.MaxGoldHour != 2000 || report.DifferenceTotal != 0 {
		t.Fatalf("got  %q\nwant %q\n%+v", got, want, report)
	}
	report = auditEconomy(t, ctx, st, EconomyAuditConfig{MinUnexplainedUnits: 2})
	if got := growthKinds(report); strings.Contains(got, "unknown") || strings.Contains(got, "gold_per_hour") || report.MaxGoldHour != 2000 {
		t.Fatalf("other limits: %q %+v", got, report)
	}
	// The second pickup of one drop is a duplication, also after its removal.
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_events(operation_id,ordinal,reason,kind,account_key,item_uid,item_index,delta,balance_after)
		SELECT gen_random_uuid(),0,reason,kind,'ecopeer',item_uid,item_index,0,balance_after FROM game_events WHERE kind='ground_pickup'`); err != nil {
		t.Fatal(err)
	}
	if got := growthKinds(auditEconomy(t, ctx, st, EconomyAuditConfig{MinUnexplainedUnits: 99})); !strings.Contains(got, "double_pickup:ecopeer") {
		t.Fatalf("second pickup: %q", got)
	}
}

func TestEconomyAuditLimitsTheListButNotTheTotal(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(jsonb_set(payload,'{cargoGold}','900'),'{donate}','3')`); err != nil {
		t.Fatal(err)
	}
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{MaxRows: 2})
	defer auditor.Close()
	report, err := auditor.Run(ctx, time.Now())
	// Each kind has its own limit.
	if err != nil || auditKinds(report) != "donate:ecoowner donate:ecopeer gold:ecoowner gold:ecopeer" || report.DifferenceTotal != 6 {
		t.Fatalf("%q %+v %v", auditKinds(report), report, err)
	}
}

func TestEconomyAuditListsEachAccount(t *testing.T) {
	audit := economyAudit{cfg: EconomyAuditConfig{MaxRows: 100}, report: &EconomyAuditReport{}}
	for range 500 {
		audit.differs(EconomyDifference{Kind: EconomyDifferenceTwoOwners, Account: "aaa"})
	}
	audit.differs(EconomyDifference{Kind: EconomyDifferenceTwoOwners, Account: "zzz"})
	audit.differs(EconomyDifference{Kind: EconomyDifferencePayment, Account: "zzz"})
	if found := audit.report; found.DifferenceTotal != 502 || len(found.Differences) != 7 || found.Differences[5].Account != "zzz" ||
		found.Differences[6].Kind != EconomyDifferencePayment {
		t.Fatalf("%+v", found)
	}
}

func TestEconomyAuditHasOneRunner(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	first, second := st.NewEconomyAuditor(EconomyAuditConfig{}), st.NewEconomyAuditor(EconomyAuditConfig{})
	defer first.Close()
	defer second.Close()
	// Both processes start together: exactly one audits.
	done := make(chan error, 2)
	for _, auditor := range []*EconomyAuditor{first, second} {
		go func() { _, err := auditor.Run(ctx, time.Now()); done <- err }()
	}
	busy := 0
	for range 2 {
		if err := <-done; errors.Is(err, ErrEconomyAuditBusy) {
			busy++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if busy != 1 {
		t.Fatalf("%d of 2 runners were refused", busy)
	}
	if first.conn == nil {
		first, second = second, first
	}
	for range 2 { // The owner keeps the lock between two audits.
		if _, err := first.Run(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := second.Run(ctx, time.Now()); !errors.Is(err, ErrEconomyAuditBusy) {
			t.Fatalf("second runner: %v", err)
		}
	}
	// The other process takes over when the backend of the owner ends.
	if _, err := st.pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, first.conn.PgConn().PID()); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := second.Run(ctx, time.Now()); err == nil {
			break
		} else if !errors.Is(err, ErrEconomyAuditBusy) || time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	if _, err := first.Run(ctx, time.Now()); err == nil {
		t.Fatal("the ended owner still runs")
	}
}

func TestEconomyAuditCannotWriteAndStops(t *testing.T) {
	st, ctx, _, _ := auditedStore(t)
	auditor := st.NewEconomyAuditor(EconomyAuditConfig{})
	defer auditor.Close()
	if _, err := auditor.Run(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	var denied *pgconn.PgError
	if _, err := auditor.conn.Exec(ctx, `UPDATE accounts SET version=version`); !errors.As(err, &denied) || denied.Code != "25006" {
		t.Fatalf("a write returned %v", err)
	}
	if _, err := auditor.conn.Exec(ctx, `SET statement_timeout=20`); err != nil {
		t.Fatal(err)
	}
	if _, err := auditor.conn.Exec(ctx, `SELECT pg_sleep(5)`); !errors.As(err, &denied) || denied.Code != "57014" {
		t.Fatalf("a slow statement returned %v", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := auditor.Run(stopped, time.Now()); err == nil || auditor.conn != nil {
		t.Fatalf("a stopped audit returned %v and conn=%v", err, auditor.conn)
	}
	if _, err := auditor.Run(ctx, time.Now()); err != nil {
		t.Fatalf("the next audit: %v", err)
	}
}

// TestEconomyAuditStoredDatabase audits the database of the test URL and
// changes nothing. Use it with a restored copy or a generated load.
func TestEconomyAuditStoredDatabase(t *testing.T) {
	if os.Getenv("WYD_ECONOMY_AUDIT_DATABASE") != "1" {
		t.Skip("set WYD_ECONOMY_AUDIT_DATABASE=1 to audit the stored accounts of WYD_TEST_POSTGRES_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("WYD_TEST_POSTGRES_URL"))
	if err != nil {
		t.Fatal("open the database")
	}
	defer pool.Close()
	auditor := newPostgresStore(pool, PostgresConfig{}).NewEconomyAuditor(EconomyAuditConfig{MaxRows: 20})
	defer auditor.Close()
	report, err := auditor.Run(ctx, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("accounts=%d pending=%d items=%d pendingItems=%d differences=%d growth=%d maxGoldHour=%d duration=%s",
		report.Accounts, report.PendingAccounts, report.Items, report.PendingItems, report.DifferenceTotal,
		report.GrowthTotal, report.MaxGoldHour, report.Duration)
	for _, difference := range report.Differences {
		t.Errorf("%+v", difference)
	}
	for _, growth := range report.Growth {
		t.Logf("%+v", growth)
	}
}
