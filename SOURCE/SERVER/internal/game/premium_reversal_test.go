package game

import (
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// A refund takes the balance first. The rest is a debt that later credits and
// coins pay, so a player cannot spend Donate twice.
func TestDonateReversalTakesBalanceThenDebt(t *testing.T) {
	w, p, _, backend, queue, release := premiumFixture(t)
	release()
	p.Account.Donate, p.Account.DonateDebt = 300, 0
	apply := func(id, amount int64) criticalWrite {
		t.Helper()
		w.applyDonateCredits([]store.DonateCredit{{ID: id, Account: p.Account.Name, Amount: amount}})
		write := awaitCriticalWrite(t, backend.entered)
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		return write
	}
	for _, step := range []struct {
		amount        int64
		balance, debt uint32
		rows          []int64
	}{
		{-100, 200, 0, []int64{-100}},
		{-500, 0, 300, []int64{-200}},
		{-50, 0, 350, nil},
		{100, 0, 250, []int64{100, -100}},
		{400, 150, 0, []int64{400, -250}},
	} {
		write := apply(step.amount+10_000, step.amount)
		if p.Account.Donate != step.balance || p.Account.DonateDebt != step.debt ||
			write.accounts[0].Donate != step.balance || write.accounts[0].DonateDebt != step.debt {
			t.Fatalf("after %+d: balance=%d debt=%d, want %d and %d", step.amount, p.Account.Donate, p.Account.DonateDebt, step.balance, step.debt)
		}
		if len(write.donate.ledger) != len(step.rows) || len(write.donate.credits) != 1 {
			t.Fatalf("after %+d: ledger %+v", step.amount, write.donate.ledger)
		}
		for i, delta := range step.rows {
			row := write.donate.ledger[i]
			if row.Delta != delta || row.CreditID == 0 || (row.Kind == store.DonateKindReversal) != (delta < 0) {
				t.Fatalf("after %+d: ledger row %+v", step.amount, row)
			}
		}
	}
	// A coin pays the debt before it gives a balance.
	p.Account.Donate, p.Account.DonateDebt = 0, 1500
	w.items[3394] = model.ItemDef{Index: 3394, Name: "Wyden Coin"}
	rule := model.VolatileRule{Action: "grant_counter", Consume: true, Counters: map[string]uint32{donateCounter: 1000}}
	p.Char.Inv[5] = model.Item{Index: 3394, UID: "coin-uid"}
	w.admitDonateCoin(p, 5, rule)
	write := awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if p.Account.Donate != 0 || p.Account.DonateDebt != 500 || p.Char.Inv[5].Index != 0 || len(write.donate.ledger) != 2 {
		t.Fatalf("coin with a debt: balance=%d debt=%d ledger=%+v", p.Account.Donate, p.Account.DonateDebt, write.donate.ledger)
	}

	p.Account.Donate, p.Account.DonateDebt = 0, model.MaxDonateBalance
	w.applyDonateCredits([]store.DonateCredit{{ID: 77, Account: p.Account.Name, Amount: -1}})
	if len(backend.entered) != 0 || p.Account.DonateDebt != model.MaxDonateBalance {
		t.Fatal("a debt passed its limit")
	}
}
