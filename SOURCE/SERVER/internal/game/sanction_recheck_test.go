package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"wydgo/internal/store"
)

type sanctionRecheckStore struct {
	*sanctionTestStore
	states   map[string]store.SanctionState
	batchErr error
}

func (s *sanctionRecheckStore) ActiveSanctionStates(context.Context, []string) (map[string]store.SanctionState, error) {
	return s.states, s.batchErr
}

// recheckOnce runs one due check while the World queue is served, and waits for it.
func recheckOnce(t *testing.T, w *World, clock *fakeClock) {
	t.Helper()
	w.tickSanctionRecheck(clock.Now())
	settleWrites(w)
	clock.Advance(sanctionRecheckInterval)
	w.tickSanctionRecheck(clock.Now())
	settleWrites(w)
	deadline := time.After(5 * time.Second)
	for w.staffOps.rechecking.Load() {
		select {
		case cmd := <-w.commands:
			w.handle(cmd)
			settleWrites(w)
		case <-time.After(time.Millisecond):
		case <-deadline:
			t.Fatal("the check did not end")
		}
	}
}

// The other channel wrote the sanction, and its message never arrived here.
func TestSanctionRecheckAppliesALostMessage(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	setup := func(state store.SanctionState) (*World, *Player, *fakeClock, *sanctionRecheckStore) {
		w, p, base := handlerTestWorld(t)
		p.Account.Name = "Player"
		claimPlayers(w)
		w.claimAccountSession(p.Session, p.Account.Name)
		clock := newFakeClock(now)
		w.clock = clock
		w.commands = make(chan command, 8)
		backend := &sanctionRecheckStore{sanctionTestStore: &sanctionTestStore{craftStore: base, state: state},
			states: map[string]store.SanctionState{}}
		if state != (store.SanctionState{}) {
			backend.states["player"] = state
		}
		w.store = backend
		return w, p, clock, backend
	}

	w, p, clock, _ := setup(store.SanctionState{BanUntil: store.PermanentSanction})
	recheckOnce(t, w, clock)
	if !p.Session.IsClosed() {
		t.Fatal("a banned account stayed connected")
	}

	until := now.Add(time.Hour)
	w, p, clock, _ = setup(store.SanctionState{MuteUntil: until})
	recheckOnce(t, w, clock)
	if got, _ := activeUntil(w.staffOps.mutes, "player", clock.Now()); !got.Equal(until) || p.Session.IsClosed() {
		t.Fatalf("mute until %v, closed %t", got, p.Session.IsClosed())
	}

	w, p, clock, _ = setup(store.SanctionState{})
	setSanctionEntry(&w.staffOps.mutes, "player", until, now)
	recheckOnce(t, w, clock)
	if _, muted := activeUntil(w.staffOps.mutes, "player", clock.Now()); muted {
		t.Fatal("a revoked mute stayed active")
	}

	// A failed read changes nothing.
	w, p, clock, backend := setup(store.SanctionState{})
	backend.batchErr = errors.New("database unavailable")
	setSanctionEntry(&w.staffOps.mutes, "player", until, now)
	recheckOnce(t, w, clock)
	if _, muted := activeUntil(w.staffOps.mutes, "player", clock.Now()); !muted || p.Session.IsClosed() {
		t.Fatal("a failed check changed the player")
	}

	// An account without a sanction starts no second read and no change.
	w, p, clock, _ = setup(store.SanctionState{})
	recheckOnce(t, w, clock)
	if p.Session.IsClosed() || len(w.staffOps.sanctionVersions) != 0 {
		t.Fatal("the check changed an account without a sanction")
	}
}
