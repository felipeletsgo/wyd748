package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestValidatePremiumEntries(t *testing.T) {
	valid := []PremiumCatalogEntry{{Slot: 0, Item: model.Item{Index: 3394}, Price: 1000}, {Slot: 26, Item: model.Item{Index: 412}, Price: 5}}
	if err := ValidatePremiumEntries(valid); err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][]PremiumCatalogEntry{
		"category":  {{Slot: 1, Item: model.Item{Index: 1}, Price: 1, Category: 4}},
		"slot":      {{Slot: 27, Item: model.Item{Index: 1}, Price: 1}},
		"repeat":    {{Slot: 1, Item: model.Item{Index: 1}, Price: 1}, {Slot: 1, Item: model.Item{Index: 2}, Price: 1}},
		"item":      {{Slot: 1, Item: model.Item{Index: 0}, Price: 1}},
		"big item":  {{Slot: 1, Item: model.Item{Index: model.ItemListSize}, Price: 1}},
		"uid":       {{Slot: 1, Item: model.Item{Index: 1, UID: "x"}, Price: 1}},
		"price":     {{Slot: 1, Item: model.Item{Index: 1}, Price: 0}},
		"big price": {{Slot: 1, Item: model.Item{Index: 1}, Price: model.MaxDonateBalance + 1}},
	} {
		if ValidatePremiumEntries(entries) == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestPremiumCategoryJSONCompatibility(t *testing.T) {
	var old PremiumCatalogEntry
	if err := json.Unmarshal([]byte(`{"slot":2,"item":{"index":400},"price":1000}`), &old); err != nil || old.Category != 0 {
		t.Fatalf("old catalogs must default to Featured: %+v %v", old, err)
	}
	for category := uint8(0); category < 4; category++ {
		entry := PremiumCatalogEntry{Slot: 2, Item: model.Item{Index: 400}, Price: 1000, Category: category}
		encoded, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		var decoded PremiumCatalogEntry
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != entry || ValidatePremiumEntries([]PremiumCatalogEntry{decoded}) != nil {
			t.Fatalf("category %d failed JSON storage round trip: %+v %v", category, decoded, err)
		}
	}
}

func TestPostgresPremiumCatalogAndDonateCredits(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	owner := postgresTestAccount("dn"+time.Now().UTC().Format("150405.00")[:9], "DonateOwner", model.Item{Index: 4011})
	owner.Name = strings.ReplaceAll(owner.Name, ".", "")
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(owner.Name))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	previous, err := st.LoadPremiumCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if previous.Version == 0 {
			_, _ = st.pool.Exec(context.Background(), `DELETE FROM premium_shop`)
		} else {
			current, _ := st.LoadPremiumCatalog(context.Background())
			_, _ = st.SavePremiumCatalog(context.Background(), current.Version, previous.Entries, previous.UpdatedBy)
		}
	})

	entries := []PremiumCatalogEntry{{Slot: 3, Item: model.Item{Index: 3394, Eff: [6]byte{61, 2}}, Price: 1000, Category: 3}}
	saved, err := st.SavePremiumCatalog(ctx, previous.Version, entries, "staffer")
	if err != nil || saved.Version == 0 || saved.Version <= previous.Version {
		t.Fatalf("save catalog: %+v %v", saved, err)
	}
	loaded, err := st.LoadPremiumCatalog(ctx)
	if err != nil || loaded.Version != saved.Version || len(loaded.Entries) != 1 ||
		loaded.Entries[0] != entries[0] || loaded.UpdatedBy != "staffer" {
		t.Fatalf("load catalog: %+v %v", loaded, err)
	}
	again, err := st.SavePremiumCatalog(ctx, saved.Version, entries, "staffer")
	if err != nil || again.Version != saved.Version+1 {
		t.Fatalf("catalog version must grow: %d -> %d (%v)", saved.Version, again.Version, err)
	}
	if _, err := st.SavePremiumCatalog(ctx, saved.Version, entries, "late"); !errors.Is(err, ErrPremiumCatalogStale) {
		t.Fatalf("a save from an outdated version must be refused: %v", err)
	}
	if _, err := st.SavePremiumCatalog(ctx, again.Version, []PremiumCatalogEntry{{Slot: 99, Item: model.Item{Index: 1}, Price: 1}}, "x"); err == nil {
		t.Fatal("invalid catalog saved")
	}

	requestID := "req-" + strings.ToLower(owner.Name)
	credit, duplicate, err := st.AddDonateCredit(ctx, DonateCredit{Account: owner.Name, Amount: 700,
		Reason: "test credit", Source: DonateSourceStaff, Actor: "staffer", RequestID: requestID})
	if err != nil || duplicate || credit.ID == 0 {
		t.Fatalf("add credit: %+v %v %v", credit, duplicate, err)
	}
	replay, duplicate, err := st.AddDonateCredit(ctx, DonateCredit{Account: owner.Name, Amount: 700,
		Reason: "test credit", Source: DonateSourceWeb, RequestID: requestID})
	if err != nil || !duplicate || replay.ID != credit.ID {
		t.Fatalf("request ID replay must return the same credit: %+v %v %v", replay, duplicate, err)
	}
	if _, _, err := st.AddDonateCredit(ctx, DonateCredit{Account: owner.Name, Amount: 701,
		Reason: "test credit", Source: DonateSourceWeb, RequestID: requestID}); !errors.Is(err, ErrDonateCreditConflict) {
		t.Fatalf("reused request ID with another amount: %v", err)
	}
	if _, _, err := st.AddDonateCredit(ctx, DonateCredit{Account: "nobody" + strings.ToLower(owner.Name[:4]),
		Amount: 1, Reason: "test credit", Source: DonateSourceStaff}); !IsAccountMissing(err) {
		t.Fatalf("credit for a missing account: %v", err)
	}
	pending, err := st.PendingDonateCredits(ctx, []string{owner.Name}, 10)
	if err != nil || len(pending) != 1 || pending[0].ID != credit.ID || pending[0].Amount != 700 {
		t.Fatalf("pending credits: %+v %v", pending, err)
	}

	owner.Donate = 700
	ledger := []DonateLedgerEntry{{Account: owner.Name, Delta: 700, BalanceAfter: 700, Kind: DonateKindCredit, CreditID: credit.ID}}
	if err := st.SaveDonateAccount(owner, []int64{credit.ID}, ledger, 0); err != nil {
		t.Fatal(err)
	}
	loadedAccount, err := st.LoadAccount(owner.Name)
	if err != nil || loadedAccount.Donate != 700 {
		t.Fatalf("balance not persisted: %v %+v", err, loadedAccount)
	}
	owner.Donate = 1400
	err = st.SaveDonateAccount(owner, []int64{credit.ID}, ledger, 0)
	if !errors.Is(err, ErrDonateCreditApplied) || !IsWriteRejected(err) {
		t.Fatalf("a credit must apply once: %v", err)
	}
	loadedAccount, _ = st.LoadAccount(owner.Name)
	if loadedAccount.Donate != 700 {
		t.Fatalf("rejected credit changed the balance: %d", loadedAccount.Donate)
	}
	summary, err := st.DonateSummary(ctx, owner.Name, 10)
	if err != nil || summary.Balance != 700 || len(summary.Pending) != 0 || len(summary.Ledger) != 1 ||
		summary.Ledger[0].CreditID != credit.ID || summary.Ledger[0].Kind != DonateKindCredit {
		t.Fatalf("summary: %+v %v", summary, err)
	}
	if err := st.SaveDonateAccount(owner, nil, []DonateLedgerEntry{{Account: "other", Delta: 1, Kind: DonateKindCredit}}, 0); err == nil {
		t.Fatal("ledger for another account accepted")
	}
}

func TestPostgresDonateSummaryUsesOneSnapshot(t *testing.T) {
	st, fixtureCtx := newIsolatedPostgresStoreForCoverage(t)
	ctx, cancel := context.WithTimeout(fixtureCtx, 10*time.Second)
	defer cancel()
	owner := postgresTestAccount("prauditsum", "PrAuditSum", model.Item{Index: 4011})
	owner.Donate = 10
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	credit, _, err := st.AddDonateCredit(ctx, DonateCredit{Account: owner.Name, Amount: 5, Reason: "summary race", Source: DonateSourceStaff, Actor: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, "LOCK TABLE donate_credits IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		view DonateSummary
		err  error
	}
	done := make(chan result, 1)
	go func() {
		view, err := st.DonateSummary(ctx, owner.Name, 3)
		done <- result{view: view, err: err}
	}()
	for {
		var waiting bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_locks WHERE relation='donate_credits'::regclass AND mode='AccessShareLock' AND NOT granted)").Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := tx.Exec(ctx, "UPDATE accounts SET payload=jsonb_set(payload, '{donate}', '15') WHERE name_key=$1", owner.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE donate_credits SET applied_at=now() WHERE id=$1", credit.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO donate_ledger(account_key, delta, balance_after, kind, credit_id) VALUES ($1, 5, 15, 'credit', $2)", owner.Name, credit.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		old := got.view.Balance == 10 && len(got.view.Pending) == 1 && got.view.Pending[0].ID == credit.ID && len(got.view.Ledger) == 0
		current := got.view.Balance == 15 && len(got.view.Pending) == 0 && len(got.view.Ledger) == 1 && got.view.Ledger[0].CreditID == credit.ID
		if !old && !current {
			t.Fatalf("summary mixed snapshots: balance=%d pending=%d ledger=%d", got.view.Balance, len(got.view.Pending), len(got.view.Ledger))
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestPostgresDonatePollWrapsWithoutFollowingNewCredits(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	owner := postgresTestAccount("prcursor", "PrCursor", model.Item{Index: 4011})
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	add := func() DonateCredit {
		t.Helper()
		credit, _, err := st.AddDonateCredit(ctx, DonateCredit{Account: owner.Name, Amount: 1, Reason: "cursor pass", Source: DonateSourceStaff})
		if err != nil {
			t.Fatal(err)
		}
		return credit
	}
	first, second, third, fourth := add(), add(), add(), add()
	var cursor DonateCreditCursor
	poll := func(a, b DonateCredit) {
		t.Helper()
		credits, next, err := st.PollDonateCredits(ctx, []string{owner.Name}, 2, cursor)
		if err != nil || len(credits) != 2 || credits[0].ID != a.ID || credits[1].ID != b.ID {
			t.Fatalf("cursor %+v returned %+v, want [%d %d]: %v", cursor, credits, a.ID, b.ID, err)
		}
		cursor = next
	}
	poll(first, second)
	if cursor.ThroughID != fourth.ID {
		t.Fatalf("first page did not set the end of the pass: %+v", cursor)
	}
	add()
	poll(third, fourth)
	if cursor != (DonateCreditCursor{}) {
		t.Fatalf("new credits kept the old pass open: %+v", cursor)
	}
	poll(first, second)
}

func TestPostgresPremiumPurchaseWaitsForConcurrentCatalogEdit(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	owner := postgresTestAccount("prbuyer", "PrBuyer", model.Item{Index: 4011})
	owner.Donate = 100
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	const itemID = 412
	entries := []PremiumCatalogEntry{{Slot: 0, Item: model.Item{Index: itemID}, Price: 10}}
	catalog, err := st.SavePremiumCatalog(ctx, 0, entries, "first-editor")
	if err != nil || catalog.Version != 1 {
		t.Fatalf("create catalog: %+v %v", catalog, err)
	}
	editor, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = editor.Rollback(context.Background()) }()
	if _, err := editor.Exec(ctx, `UPDATE premium_shop SET version=2, entries=jsonb_set(entries,'{0,price}','20') WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	uid, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	next := *owner
	next.Chars = append([]model.Char(nil), owner.Chars...)
	next.Donate = 90
	next.Chars[0].Inv[1] = model.Item{Index: itemID, UID: uid}
	ledger := []DonateLedgerEntry{{Account: owner.Name, Delta: -10, BalanceAfter: 90,
		Kind: DonateKindPurchase, ItemIndex: itemID, ItemUID: uid, Character: owner.Chars[0].Name}}
	settled := make(chan error, 1)
	go func() { settled <- st.SaveDonateAccount(&next, nil, ledger, catalog.Version) }()
	for {
		var waiting bool
		if err := editor.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_locks WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-settled:
			t.Fatalf("purchase settled before the edit committed: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := editor.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-settled:
		if !IsWriteRejected(err) || !errors.Is(err, ErrPremiumCatalogStale) {
			t.Fatalf("stale purchase should roll back with a certified rejection: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	account, err := st.LoadAccount(owner.Name)
	if err != nil || account.Donate != 100 || account.Chars[0].Inv[1].Index != 0 {
		t.Fatalf("stale purchase changed balance or inventory: %+v %v", account, err)
	}
	summary, err := st.DonateSummary(ctx, owner.Name, 10)
	if err != nil || len(summary.Ledger) != 0 {
		t.Fatalf("stale purchase wrote a ledger row: %+v %v", summary, err)
	}
	current, err := st.LoadPremiumCatalog(ctx)
	if err != nil || current.Version != 2 || len(current.Entries) != 1 || current.Entries[0].Price != 20 {
		t.Fatalf("edited catalog: %+v %v", current, err)
	}
	// A refund that the game did not apply yet blocks the purchase.
	var reversal int64
	if err := st.pool.QueryRow(ctx, `WITH paid AS (INSERT INTO payment_orders(order_id,account_key,package_id,locale,donate,state)
			VALUES (gen_random_uuid(),'prbuyer','p','en',50,'paid') RETURNING order_id)
		INSERT INTO donate_credits(account_key,amount,reason,source,actor,payment_order)
		SELECT 'prbuyer',-50,'refund','web','stripe',order_id FROM paid RETURNING id`).Scan(&reversal); err != nil {
		t.Fatal(err)
	}
	next.Donate, ledger[0].Delta, ledger[0].BalanceAfter = 80, -20, 80
	if err := st.SaveDonateAccount(&next, nil, ledger, current.Version); !IsWriteRejected(err) || !errors.Is(err, ErrDonateReversalPending) {
		t.Fatalf("purchase with a pending reversal: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE donate_credits SET applied_at=now() WHERE id=$1`, reversal); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveDonateAccount(&next, nil, ledger, current.Version); err != nil {
		t.Fatal(err)
	}
	account, err = st.LoadAccount(owner.Name)
	if err != nil || account.Donate != 80 || account.Chars[0].Inv[1].UID != uid {
		t.Fatalf("current purchase did not grant the item at the edited price: %+v %v", account, err)
	}
	summary, err = st.DonateSummary(ctx, owner.Name, 10)
	if err != nil || len(summary.Ledger) != 1 || summary.Ledger[0].Delta != -20 || summary.Ledger[0].ItemUID != uid {
		t.Fatalf("purchase ledger should contain only the current-price settlement: %+v %v", summary, err)
	}
}
