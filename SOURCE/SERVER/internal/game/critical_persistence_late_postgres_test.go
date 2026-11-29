package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
)

// Model the uncertain interval separately from settlement: the worker reports
// an unknown outcome before a real PostgreSQL write finishes. This controlled
// adapter is not a TCP fault injector and does not certify restart recovery.
type criticalLatePostgresStore struct {
	*store.PostgresStore
	entered  chan criticalWrite
	release  <-chan struct{}
	finished chan struct{}
	err      error // Read only after finished closes.
}

func (s *criticalLatePostgresStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	proposal := accountStateSnapshotsForTest(accounts)
	s.entered <- criticalWrite{accounts: proposal}
	go func() {
		<-s.release
		s.err = s.PostgresStore.SaveCriticalAccounts(proposal...)
		close(s.finished)
	}()
	return errors.New("transaction outcome unavailable before delayed settlement")
}

func TestCriticalAccountPostgresLateCommitRetainsContainment(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w, p, _ := handlerTestWorld(t)
	const name = "latepg"
	p.Account.Name, p.Char.UID = name, ""
	healthy := addShutdownPlayer(w, p.ID+1, newShutdownAccount("healthy"))
	healthy.Account.PasswordHash = "test-only"
	for _, player := range []*Player{p, healthy} {
		if err := st.CreateAccount(player.Account); err != nil {
			t.Fatal(err)
		}
		w.indexPlayerCharacter(player)
	}
	claimCriticalTestPlayers(t, w, p, healthy)
	w.store = st
	clock := newFakeClock(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	gate, release := criticalGate(t)
	backend := &criticalLatePostgresStore{PostgresStore: st, entered: make(chan criticalWrite, 1),
		release: gate, finished: make(chan struct{})}
	q := newCriticalTestQueue(t, backend, 1, 2)
	t.Cleanup(func() {
		release()
		select {
		case <-backend.finished:
		case <-time.After(5 * time.Second):
			t.Error("delayed PostgreSQL writer did not settle before fixture cleanup")
		}
	})
	w.criticalWrites = newCriticalPersistenceOwner(q)
	w.criticalAccountContainment = true
	gold := p.Char.Gold
	proposal := accountStateSnapshot(p.Account)
	proposal.Chars[p.CharSlot].Gold += 123
	if _, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{proposal}}, []*Player{p},
		func(criticalPersistenceResult) error { t.Fatal("unknown result applied"); return nil }); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	assertContained := func() {
		t.Helper()
		if w.shuttingDown || !p.PersistencePoisoned || !p.Session.IsClosed() || p.Char.Gold != gold ||
			!w.criticalAccountReserved(name) || len(q.pending) != 1 || len(w.criticalQuarantine) != 1 ||
			w.claimAccountSession(gameNet.NewTestSession(99, 8), name) {
			t.Fatal("uncertain account was installed, unlocked or readmitted")
		}
	}
	assertContained()
	clock.Advance(24 * time.Hour)
	w.tick()
	assertContained()
	loaded, err := st.LoadAccount(name)
	if err != nil || loaded == nil || loaded.Chars[p.CharSlot].Gold != gold {
		t.Fatalf("held database state changed before delayed settlement: %v", err)
	}
	release()
	select {
	case <-backend.finished:
	case <-time.After(5 * time.Second):
		t.Fatal("delayed PostgreSQL write timed out")
	}
	if backend.err != nil {
		t.Fatal(backend.err)
	}
	loaded, err = st.LoadAccount(name)
	if err != nil || loaded == nil || loaded.Chars[p.CharSlot].Gold != gold+123 {
		t.Fatalf("real delayed commit did not become durable: %v", err)
	}
	clock.Advance(30 * 24 * time.Hour)
	w.tick()
	assertContained()

	healthy.Char.Gold = 456
	done := make(chan error, 1)
	w.runShutdown(done)
	if err := <-done; !errors.Is(err, errCriticalPersistenceIndeterminate) {
		t.Fatalf("shutdown lost the unresolved outcome: %v", err)
	}
	for account, want := range map[string]uint32{name: gold + 123, healthy.Account.Name: 456} {
		reloaded, err := st.LoadAccount(account)
		if err != nil || reloaded == nil || len(reloaded.Chars) != 1 {
			t.Fatalf("load account %q after shutdown: %v", account, err)
		}
		if got := reloaded.Chars[0].Gold; got != want {
			t.Fatalf("account %q after shutdown: gold=%d, want %d", account, got, want)
		}
	}
	if !w.criticalAccountReserved(name) || len(backend.entered) != 0 {
		t.Fatal("shutdown released or retried the uncertain write")
	}
}
