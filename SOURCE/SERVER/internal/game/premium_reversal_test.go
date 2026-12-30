package game

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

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

type reversalBanStore struct {
	*premiumTestStore
	sanctionStore // only ActiveSanctionState is in use
	state         store.SanctionState
	reads         atomic.Int32
}

func (s *reversalBanStore) ActiveSanctionState(context.Context, string) (store.SanctionState, error) {
	if s.reads.Add(1) == 1 {
		return store.SanctionState{}, errors.New("the database does not answer")
	}
	return s.state, nil
}

// A refund or dispute bans the account in the payment database. The player in
// the game must leave after the Donate is removed, also after a failed read.
func TestDonateReversalDisconnectsBannedPlayer(t *testing.T) {
	for _, c := range []struct {
		name   string
		amount int64
		ban    bool
		closed bool
		reads  int32
	}{
		{"payment", 100, true, false, 0},
		{"revoked ban", -100, false, false, 2},
		{"refund", -100, true, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, p, _, premium, queue, release := premiumFixture(t)
			release()
			backend := &reversalBanStore{premiumTestStore: premium}
			if c.ban {
				backend.state.BanUntil = store.PermanentSanction
			}
			w.store = backend
			w.commands = make(chan command, 8)
			w.outbox = &ChannelOutbox{channel: 1, queue: make(chan store.ChannelMessage, 4)}
			p.Account.Donate = 300
			w.applyDonateCredits([]store.DonateCredit{{ID: 1, Account: p.Account.Name, Amount: c.amount}})
			awaitCriticalWrite(t, premium.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if p.Session.IsClosed() || p.Account.Donate != uint32(300+c.amount) {
				t.Fatalf("closed=%t balance=%d before the refresh", p.Session.IsClosed(), p.Account.Donate)
			}
			// Each refresh sends two commands. The first read fails after one.
			for range map[bool]int{true: 3}[c.reads > 0] {
				select {
				case cmd := <-w.commands:
					w.handle(cmd)
				case <-time.After(5 * time.Second):
					t.Fatal("no sanction refresh")
				}
			}
			if p.Session.IsClosed() != c.closed || backend.reads.Load() != c.reads {
				t.Fatalf("closed=%t reads=%d", p.Session.IsClosed(), backend.reads.Load())
			}
			// A login on another channel can be past its ban check.
			if sent := len(w.outbox.queue); sent != map[bool]int{true: 1}[c.reads > 0] {
				t.Fatalf("%d messages to the other channels", sent)
			} else if sent == 1 && (<-w.outbox.queue).Kind != outboxSanction {
				t.Fatal("the message is not a sanction refresh")
			}
		})
	}
}

// A debt at its limit keeps the credit pending, but the ban still applies.
func TestDonateReversalAtDebtLimitDisconnects(t *testing.T) {
	w, p, _, premium, _, release := premiumFixture(t)
	release()
	backend := &reversalBanStore{premiumTestStore: premium, state: store.SanctionState{BanUntil: store.PermanentSanction}}
	backend.reads.Store(1)
	w.store, w.commands = backend, make(chan command, 8)
	p.Account.Donate, p.Account.DonateDebt = 0, model.MaxDonateBalance
	w.applyDonateCredits([]store.DonateCredit{{ID: 1, Account: p.Account.Name, Amount: -1}})
	for range 2 {
		select {
		case cmd := <-w.commands:
			w.handle(cmd)
		case <-time.After(5 * time.Second):
			t.Fatal("no sanction refresh")
		}
	}
	if !p.Session.IsClosed() {
		t.Fatal("the banned account stayed connected")
	}
	// The final save of the disconnect can already be here. The credit cannot.
	for len(premium.entered) != 0 {
		if write := <-premium.entered; write.donate != nil {
			t.Fatalf("the pending credit was written: %+v", write.donate)
		}
	}
}
