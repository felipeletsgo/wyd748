package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestDonatePendingCursorSnapshot(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	key := fmt.Sprintf("dc%010d", time.Now().UnixNano()%10_000_000_000)
	owner := postgresTestAccount(key, "PageCredit", model.Item{Index: 4011})
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	defer st.pool.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", key)
	defer st.pool.Exec(ctx, "DELETE FROM donate_ledger WHERE account_key=$1", key)
	defer st.pool.Exec(ctx, "DELETE FROM donate_credits WHERE account_key=$1", key)
	page := func(after int64, size int, more bool) DonateSummary {
		t.Helper()
		v, err := st.DonateSummaryPage(ctx, key, 20, after)
		if err != nil || v.Pending == nil || len(v.Pending) != size || more != (v.NextPendingID != 0) || more && v.NextPendingID != v.Pending[size-1].ID {
			t.Fatal(len(v.Pending), v.NextPendingID, err)
		}
		return v
	}
	page(0, 0, false)
	add := func(n int) {
		t.Helper()
		_, err := st.pool.Exec(ctx, `INSERT INTO donate_credits(account_key,amount,reason,source,actor)
 SELECT $1,7,'cursor case','staff','operator' FROM generate_series(1,$2::int)`, key, n)
		if err != nil {
			t.Fatal(err)
		}
	}
	add(50)
	exact := page(0, 50, false)
	add(53)
	poll, cursor, err := st.PollDonateCredits(ctx, []string{key}, 3, DonateCreditCursor{})
	if err != nil || len(poll) != 3 || poll[0].ID != exact.Pending[0].ID {
		t.Fatal(poll, err)
	}
	first := page(0, 50, true)
	second := page(first.NextPendingID, 50, true)
	last := page(second.NextPendingID, 3, false)
	all, err := st.PendingDonateCredits(ctx, []string{key}, 104)
	if err != nil || len(all) != 103 {
		t.Fatal(len(all), err)
	}
	i := 0
	for _, p := range []DonateSummary{first, second, last} {
		for _, credit := range p.Pending {
			if credit.ID != all[i].ID || credit.Account != key {
				t.Fatal(i, credit)
			}
			i++
		}
	}
	resumed, _, err := st.PollDonateCredits(ctx, []string{key}, 3, cursor)
	if err != nil || len(resumed) != 3 || resumed[0].ID != all[3].ID {
		t.Fatal(resumed, err)
	}
	// Settle the boundary and the first unseen row during the next staff read.
	ids := []int64{first.NextPendingID, second.Pending[0].ID}
	owner.Donate = 14
	ledger := []DonateLedgerEntry{
		{Account: key, Delta: 7, BalanceAfter: 7, Kind: DonateKindCredit, CreditID: ids[0]},
		{Account: key, Delta: 7, BalanceAfter: 14, Kind: DonateKindCredit, CreditID: ids[1]},
	}
	done := make(chan error, 1)
	go func() { done <- st.SaveDonateAccount(owner, ids, ledger, 0) }()
	concurrent, readErr := st.DonateSummaryPage(ctx, key, 20, first.NextPendingID)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if readErr != nil || len(concurrent.Pending) != 50 {
		t.Fatal(readErr, len(concurrent.Pending))
	}
	before := concurrent.Pending[0].ID == ids[1] && concurrent.Balance == 0 && len(concurrent.Ledger) == 0
	after := concurrent.Pending[0].ID == all[51].ID && concurrent.Balance == 14 && len(concurrent.Ledger) == 2
	if !before && !after {
		t.Fatal("mixed pending and ledger snapshot")
	}
	next := page(first.NextPendingID, 50, true)
	if next.Pending[0].ID != all[51].ID || next.Balance != 14 || len(next.Ledger) != 2 {
		t.Fatal("settled credit still visible")
	}
	page(next.NextPendingID, 2, false)
	if _, err := st.DonateSummaryPage(ctx, key, 20, -1); err == nil {
		t.Fatal("negative cursor")
	}
}
