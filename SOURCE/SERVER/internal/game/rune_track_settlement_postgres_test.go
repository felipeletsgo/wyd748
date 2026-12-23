package game

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type runeTrackPostgresStore struct {
	*store.PostgresStore
	foreign    model.Item
	rejectNext atomic.Bool
}

func (s *runeTrackPostgresStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if s.rejectNext.Swap(false) {
		// Force a real item-ledger conflict after the account update starts.
		accounts[0].Chars[0].Inv[0] = s.foreign
	}
	return s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...)
}

func TestRuneTrackSettlementKeepsDeferredRewardPostgres(t *testing.T) {
	ctx := context.Background()
	pg, conn := newIsolatedAccountStoreWithConn(t) // this test writes the row of channel 1
	w, leader, member, _, clock := runeTrackTestWorld(t)
	for _, p := range []*Player{leader, member} {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		p.Account.Name, p.Account.PasswordHash = "rt"+uid[:9], "rune-track-test-hash"
		p.Char.Name, p.Char.UID = "RT"+uid[:9], uid
		w.indexPlayerCharacter(p)
	}
	inst := enterRuneTrack(t, w, leader, clock, 0)
	clock.Advance(31 * time.Second)
	w.tickItemInstances(clock.Now())
	for slot := range model.PlayerCarrySlots {
		item, err := materializeItem(model.Item{Index: 100})
		if err != nil {
			t.Fatal(err)
		}
		leader.Char.Inv[slot] = item
	}
	for _, p := range []*Player{leader, member} {
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	claimCriticalTestPlayers(t, w, leader, member)
	backend := &runeTrackPostgresStore{PostgresStore: pg}
	q := newCriticalTestQueue(t, backend, 2, 4)
	w.store, w.criticalWrites = backend, newCriticalPersistenceOwner(q)
	lock, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, `SELECT 1 FROM accounts WHERE name_key=$1 FOR UPDATE`, leader.Account.Name); err != nil {
		t.Fatal(err)
	}
	previous := criticalWrite{accounts: []*model.Account{accountStateSnapshot(leader.Account)}}
	if _, err := w.submitCriticalWritePhased(previous, []*Player{leader}, false,
		func(result criticalPersistenceResult) error { return result.err }, nil); err != nil {
		t.Fatal(err)
	}
	acknowledge := func() {
		t.Helper()
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		w.applyCriticalCompletion(result)
		if w.shuttingDown {
			t.Fatal("committed write entered maintenance")
		}
	}
	inst.RuneTrack.Parties[0].PendingReward = true
	clock.Advance(inst.RuneTrack.Start.Add(runeTrackDuration).Sub(clock.Now()))
	w.tickItemInstances(clock.Now())
	acknowledge() // the awards
	w.tickItemInstances(clock.Now())
	acknowledge() // the member's exit
	if !inst.RuneTrack.Settled || len(inst.MobIDs) != 0 || len(inst.RuneTrack.Generators) != 0 ||
		!slices.Equal(inst.MemberIDs, []uint16{leader.ID}) || w.playerRuntimeInstanceID(member.ID) != "" {
		t.Fatal("busy leader delayed the other member's exit or room teardown")
	}
	w.deliverRuneTrackRewards(clock.Now())
	acknowledge()
	memberAccount, err := pg.LoadAccount(member.Account.Name)
	if err != nil || memberAccount == nil || !slices.Contains(w.uxmal.Uxmal.Runes[0], memberAccount.Chars[0].Inv[0].Index) ||
		len(w.runeTrackRewards[member.Char.UID]) != 0 || len(w.runeTrackRewards[leader.Char.UID]) != 1 {
		t.Fatalf("ready member was not rewarded independently: %v", err)
	}
	backend.foreign = memberAccount.Chars[0].Inv[0]
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	acknowledge()
	w.tickItemInstances(clock.Now())
	acknowledge()
	if w.itemInstances[inst.RuntimeID] != nil || w.playerRuntimeInstanceID(leader.ID) != "" {
		t.Fatal("pending reward prevented the final durable exit")
	}
	backend.rejectNext.Store(true)
	clock.Advance(time.Second)
	w.deliverRuneTrackRewards(clock.Now())
	result := awaitCriticalResult(t, q)
	if !store.IsWriteRejected(result.err) {
		t.Fatalf("ledger conflict was not certified as rejected: %v", result.err)
	}
	if len(w.groundItems) != 2 {
		t.Fatal("full inventory did not reserve both ground rewards")
	}
	for _, drop := range w.groundItems {
		if drop.criticalDrop == 0 || drop.OwnerUID != leader.Char.UID || drop.InstanceID != "" {
			t.Fatal("unconfirmed reward was visible or scoped to the closed room")
		}
	}
	w.applyCriticalCompletion(result)
	if len(w.groundItems) != 0 || len(w.runeTrackRewards[leader.Char.UID]) != 1 || w.shuttingDown {
		t.Fatal("rejection did not remove provisional drops and preserve a retry")
	}
	clock.Advance(time.Second)
	w.deliverRuneTrackRewards(clock.Now())
	acknowledge()
	if len(w.runeTrackRewards) != 0 || len(w.groundItems) != 2 {
		t.Fatal("retry did not settle the remaining claim once")
	}
	for _, drop := range w.groundItems {
		if drop.criticalDrop != 0 || drop.OwnerUID != leader.Char.UID || drop.ProtectedUntil.Before(clock.Now()) {
			t.Fatal("confirmed drop lost its publication or ownership protection")
		}
	}
	clock.Advance(time.Second)
	w.deliverRuneTrackRewards(clock.Now())
	if len(q.pending) != 0 || len(w.groundItems) != 2 {
		t.Fatal("a finished claim could be repeated")
	}
}
