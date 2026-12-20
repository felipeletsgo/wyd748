package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestColosseumCancelsMissedFirstWaveTick(t *testing.T) {
	for tier, name := range []string{"N", "M", "A"} {
		t.Run(name, func(t *testing.T) {
			start := time.Date(2026, 10, 21, 18+tier, 5, 0, 0, time.UTC)
			w, clock := colosseumWorld(t, start)
			w.startColosseum(tier, start)
			clock.Advance(time.Minute + time.Second)
			w.tickColosseum(clock.Now())
			if w.colosseum.stage != 8 || colosseumMobs(w) != 0 {
				t.Fatal("missed first wave tick opened a shortened run")
			}
			colosseumFixturesState(t, w, arenaGateItem, gateClosed)
		})
	}
}

func TestColosseumLateRosterReceiptRefundsCreditPostgres(t *testing.T) {
	st := newIsolatedAccountStore(t)
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	w, clock := colosseumWorld(t, start)
	w.store = st
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	account := newShutdownAccount("deadlineregistration")
	account.PasswordHash = "test-only"
	account.Chars[0].ColosseumElixirCredit = true
	account.Chars[0].Inv[2] = model.Item{Index: colosseumElixirItem}
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	p := addShutdownPlayer(w, 1, account)
	p.X, p.Y = 2615, 1726
	w.updatePlayerSpatial(p)
	claimCriticalTestPlayers(t, w, p)
	w.startColosseum(model.ColosseumTierA, start)
	w.tickColosseum(start)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	c := w.colosseum
	if p.Char.ColosseumPendingCredit != c.runToken || p.Char.ColosseumElixirCredit {
		t.Fatal("test did not obtain a durable refundable debit")
	}
	if !w.decideColosseumCombat(c) || c.decisionID == 0 {
		t.Fatal("test did not submit the roster decision")
	}
	awaitReadyCriticalResults(t, q, 1)
	clock.Advance(119 * time.Second)
	w.processCriticalCompletions(1)
	w.tickColosseum(clock.Now())
	if c.stage != 8 || colosseumMobs(w) != 0 || len(c.publishedCredits) != 0 {
		t.Fatalf("late decision did not cancel: stage=%d mobs=%d published=%d", c.stage, colosseumMobs(w), len(c.publishedCredits))
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	stored, err := st.LoadAccount(account.Name)
	if err != nil || stored == nil || !stored.Chars[0].ColosseumElixirCredit || stored.Chars[0].ColosseumPendingCredit != "" ||
		stored.Chars[0].Inv[2].Index != colosseumElixirItem || !p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != "" {
		t.Fatalf("cancellation did not restore exactly the reserved credit: %v", err)
	}
}
