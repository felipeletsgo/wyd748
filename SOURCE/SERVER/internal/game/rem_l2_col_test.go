package game

import (
	"errors"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type remL2ColWrite struct {
	account string
	credit  bool
	sidecar bool
}

// remL2ColStore is a deterministic, goroutine-safe store for Colosseum A
// credit settlement tests. It supports gated writes, per-account or global
// failures, atomic player state (for concurrent autosave), and XID status.
type remL2ColStore struct {
	mu          sync.Mutex
	accounts    map[string]*model.Account
	writes      []remL2ColWrite
	entered     chan remL2ColWrite
	gates       map[string]<-chan struct{}
	globalGate  <-chan struct{}
	failures    map[string]error
	globalErr   error
	txStatus    string
	txStatusErr error
}

func newRemL2ColStore() *remL2ColStore {
	return &remL2ColStore{
		accounts: make(map[string]*model.Account),
		entered:  make(chan remL2ColWrite, 32),
		gates:    make(map[string]<-chan struct{}),
		failures: make(map[string]error),
	}
}

func (s *remL2ColStore) LoadAccount(name string) (*model.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc := s.accounts[name]; acc != nil {
		return accountStateSnapshot(acc), nil
	}
	return nil, nil
}

func (s *remL2ColStore) CharacterNameExists(string) (bool, error) { return false, nil }

func (s *remL2ColStore) SaveAccount(account *model.Account) error {
	return s.persist(account, false)
}

func (s *remL2ColStore) SavePlayerState(_ *model.GuildRegistry, account *model.Account, _ string, _ *model.CharState) error {
	return s.persist(account, true)
}

func (s *remL2ColStore) TransactionStatus(string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.txStatus, s.txStatusErr
}

func (s *remL2ColStore) persist(account *model.Account, sidecar bool) error {
	ev := remL2ColWrite{account: account.Name, credit: account.Chars[0].ColosseumElixirCredit, sidecar: sidecar}
	s.mu.Lock()
	gate := s.gates[account.Name]
	if gate == nil {
		gate = s.globalGate
	}
	s.mu.Unlock()

	s.entered <- ev
	if gate != nil {
		<-gate
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.failures[account.Name]
	if err == nil {
		err = s.globalErr
	}
	if err != nil {
		return err
	}
	s.accounts[account.Name] = accountStateSnapshot(account)
	s.writes = append(s.writes, ev)
	return nil
}

func (s *remL2ColStore) storedCredit(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.accounts[name]
	return acc != nil && len(acc.Chars) > 0 && acc.Chars[0].ColosseumElixirCredit
}

func (s *remL2ColStore) writeCount(name string, sidecar bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, w := range s.writes {
		if w.account == name && w.sidecar == sidecar {
			n++
		}
	}
	return n
}

func awaitRemL2ColWrite(t *testing.T, ch <-chan remL2ColWrite) remL2ColWrite {
	t.Helper()
	select {
	case w := <-ch:
		return w
	case <-time.After(2 * time.Second):
		t.Fatal("expected critical write did not start")
		return remL2ColWrite{}
	}
}

func remL2ColWorld(t *testing.T, start time.Time, workers, capacity int) (*World, *fakeClock, *remL2ColStore, *criticalPersistence) {
	t.Helper()
	w, clock := colosseumWorld(t, start)
	st := newRemL2ColStore()
	w.store = st
	w.commands = make(chan command, 16)
	q := newCriticalTestQueue(t, st, workers, capacity)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return w, clock, st, q
}

func addRemL2ColPlayer(t *testing.T, w *World, st *remL2ColStore, id uint16, name, uid string, x, y uint16, credit bool) *Player {
	t.Helper()
	acc := newShutdownAccount(name)
	acc.Chars[0].UID = uid
	acc.Chars[0].ColosseumElixirCredit = credit
	st.mu.Lock()
	st.accounts[name] = accountStateSnapshot(acc)
	st.mu.Unlock()
	return placeRemL2ColPlayer(t, w, id, acc, x, y)
}

func placeRemL2ColPlayer(t *testing.T, w *World, id uint16, acc *model.Account, x, y uint16) *Player {
	t.Helper()
	p := addShutdownPlayer(w, id, acc)
	p.X, p.Y = x, y
	w.updatePlayerSpatial(p)
	w.indexPlayerCharacter(p)
	claimCriticalTestPlayers(t, w, p)
	return p
}

func removeRemL2ColPlayer(w *World, p *Player) {
	p.Session.Close()
	w.unregisterPlayerSpatial(p)
	delete(w.players, p.Session)
	delete(w.playersByID, p.ID)
	if p.Char != nil && p.Char.UID != "" && w.playersByCharacterUID[p.Char.UID] == p {
		delete(w.playersByCharacterUID, p.Char.UID)
	}
	w.releaseAccountSession(p.Session, p.Account)
}

func TestRemL2ColSettlesCreditDurablyBeforeCombat(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	w, clock, st, q := remL2ColWorld(t, start, 1, 4)
	gate, release := criticalGate(t)
	st.globalGate = gate
	t.Cleanup(release)

	p := addRemL2ColPlayer(t, w, st, 1, "solo", "uid-solo", 2615, 1726, true)
	w.startColosseum(model.ColosseumTierA, start)
	if len(q.pending) != 0 || len(w.colosseum.unpaid) != 0 || w.colosseum.paid[p] != p.Char {
		t.Fatal("saved credit did not admit player without charging again")
	}

	clock.Advance(50 * time.Second)
	w.tickColosseum(clock.Now())
	ev := awaitRemL2ColWrite(t, st.entered)
	if ev.account != "solo" || ev.credit || ev.sidecar {
		t.Fatalf("unexpected settlement write: %+v", ev)
	}
	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 || !p.Char.ColosseumElixirCredit || !st.storedCredit("solo") {
		t.Fatal("combat published or credit changed before acknowledgement")
	}
	colosseumFixturesState(t, w, arenaGateItem, gateClosed)

	// Repeated ticks while in flight must be idempotent (no duplicate write).
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if len(st.entered) != 0 || len(q.pending) != 1 || w.colosseum.stage != 1 {
		t.Fatal("pending settlement queued a duplicate write or opened combat early")
	}

	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if p.Char.ColosseumElixirCredit || st.storedCredit("solo") || w.colosseum.stage != 1 || colosseumMobs(w) != 0 {
		t.Fatal("settlement did not commit durably before combat tick")
	}

	if p.Char.ColosseumPendingCredit != w.colosseum.runToken || len(q.pending) != 0 || st.writeCount("solo", false) != 1 {
		t.Fatalf("expected one refundable debit before the roster decision: stage=%d mobs=%d writes=%d",
			w.colosseum.stage, colosseumMobs(w), st.writeCount("solo", false))
	}
	colosseumFixturesState(t, w, arenaGateItem, gateClosed)
}

func TestRemL2ColSettlesAcrossConcurrentAutosave(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	w, clock, st, q := remL2ColWorld(t, start, 2, 4)
	gate, release := criticalGate(t)
	st.globalGate = gate
	t.Cleanup(release)

	p := addRemL2ColPlayer(t, w, st, 1, "autosaved", "uid-auto", 2615, 1726, true)
	w.startColosseum(model.ColosseumTierA, start)

	// Start a concurrent background autosave carrying ColosseumElixirCredit=true.
	if err := w.queueAccountAutoSave(p, clock.Now()); err != nil {
		t.Fatalf("queue autosave: %v", err)
	}
	autoWrite := awaitRemL2ColWrite(t, st.entered)
	if !autoWrite.sidecar || !autoWrite.credit {
		t.Fatalf("expected held autosave with credit=true, got %+v", autoWrite)
	}

	// Preparation must park the foreground settlement behind the autosave and wait.
	clock.Advance(50 * time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 || q.parked != 1 {
		t.Fatalf("settlement did not park behind autosave: stage=%d mobs=%d parked=%d",
			w.colosseum.stage, colosseumMobs(w), q.parked)
	}

	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1) // acknowledges autosave -> dispatches parked settlement
	settleWrite := awaitRemL2ColWrite(t, st.entered)
	if settleWrite.sidecar || settleWrite.credit {
		t.Fatalf("parked settlement did not clear credit after autosave: %+v", settleWrite)
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if st.storedCredit("autosaved") || p.Char.ColosseumElixirCredit {
		t.Fatal("older autosave overwrote or dropped the settled credit")
	}

	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 ||
		p.Char.ColosseumPendingCredit != w.colosseum.runToken || st.writeCount("autosaved", false) != 1 {
		t.Fatalf("expected one refundable debit after autosave: stage=%d writes=%d",
			w.colosseum.stage, st.writeCount("autosaved", false))
	}
}

func TestRemL2ColSettlesMultipleParticipantsWithLimitedCapacity(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	w, clock, st, q := remL2ColWorld(t, start, 1, 1) // capacity 1!

	alpha := addRemL2ColPlayer(t, w, st, 1, "alpha", "uid-alpha", 2615, 1726, true)
	beta := addRemL2ColPlayer(t, w, st, 2, "beta", "uid-beta", 2616, 1726, true)
	w.startColosseum(model.ColosseumTierA, start)

	clock.Advance(50 * time.Second)
	w.tickColosseum(clock.Now())
	first := awaitRemL2ColWrite(t, st.entered)
	if first.account != "alpha" || first.credit || w.colosseum.stage != 1 || colosseumMobs(w) != 0 {
		t.Fatalf("first capacity-1 settlement unexpected: %+v stage=%d", first, w.colosseum.stage)
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if alpha.Char.ColosseumElixirCredit || !beta.Char.ColosseumElixirCredit || w.colosseum.stage != 1 {
		t.Fatal("alpha did not settle alone while beta awaited capacity")
	}

	// Next tick must settle beta without re-settling alpha.
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	second := awaitRemL2ColWrite(t, st.entered)
	if second.account != "beta" || second.credit || w.colosseum.stage != 1 {
		t.Fatalf("second capacity-1 settlement unexpected: %+v stage=%d", second, w.colosseum.stage)
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if beta.Char.ColosseumElixirCredit || st.storedCredit("alpha") || st.storedCredit("beta") {
		t.Fatal("participants did not durably settle under capacity 1")
	}

	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 ||
		alpha.Char.ColosseumPendingCredit != w.colosseum.runToken || beta.Char.ColosseumPendingCredit != w.colosseum.runToken ||
		st.writeCount("alpha", false) != 1 || st.writeCount("beta", false) != 1 {
		t.Fatalf("expected one refundable debit per player: stage=%d alpha=%d beta=%d",
			w.colosseum.stage, st.writeCount("alpha", false), st.writeCount("beta", false))
	}
}

func TestRemL2ColCertifiedRejectionRetriesWithoutPublishingCombat(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	w, clock, st, q := remL2ColWorld(t, start, 1, 2)
	st.globalErr = criticalCertifiedRejection(t)

	p := addRemL2ColPlayer(t, w, st, 1, "retryable", "uid-retry", 2615, 1726, true)
	w.startColosseum(model.ColosseumTierA, start)

	clock.Advance(50 * time.Second)
	w.tickColosseum(clock.Now())
	awaitRemL2ColWrite(t, st.entered)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if !p.Char.ColosseumElixirCredit || !st.storedCredit("retryable") || p.Session.IsClosed() ||
		w.colosseum.stage != 1 || colosseumMobs(w) != 0 {
		t.Fatal("certified rejection cleared credit, closed session, or published combat")
	}

	st.mu.Lock()
	st.globalErr = nil
	st.mu.Unlock()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	awaitRemL2ColWrite(t, st.entered)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)

	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 || p.Char.ColosseumElixirCredit ||
		st.storedCredit("retryable") || p.Char.ColosseumPendingCredit != w.colosseum.runToken {
		t.Fatal("retry did not prepare a refundable debit with combat still closed")
	}
}

func TestRemL2ColQuarantinesUnknownOutcomeAndBlocksReuseUntilResolved(t *testing.T) {
	for _, finalStatus := range []string{"committed", "aborted"} {
		t.Run(finalStatus, func(t *testing.T) {
			start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
			w, clock, st, q := remL2ColWorld(t, start, 1, 4)
			w.criticalAccountContainment = true
			st.txStatus = "in progress"
			st.globalErr = &store.UnresolvedCommitError{XID: "9101", Cause: errors.New("commit ack lost")}

			p := addRemL2ColPlayer(t, w, st, 1, "uncertain", "uid-uncertain", 2615, 1726, true)
			w.startColosseum(model.ColosseumTierA, start)

			clock.Advance(50 * time.Second)
			w.tickColosseum(clock.Now())
			awaitRemL2ColWrite(t, st.entered)
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)

			charKey := colosseumCharacterKey(p, p.Char)
			if q.quarantined != 1 || !p.PersistencePoisoned || !p.Session.IsClosed() ||
				w.colosseum.stage != 1 || !w.colosseum.creditBlocked(charKey) {
				t.Fatal("unknown settlement was not quarantined or failed to block credit reuse")
			}

			// Cancel the run before combat: unknown outcome must NEVER authorize a refund.
			clock.Advance(11*time.Minute + 10*time.Second)
			w.tickColosseum(clock.Now())
			if len(w.colosseum.refunds) != 0 || !w.colosseum.creditBlocked(charKey) {
				t.Fatal("unknown settlement authorized a refund or cleared its block on cancellation")
			}

			// Still "in progress": quarantine and credit block remain held.
			w.quarantineCheckAt = time.Time{}
			w.checkQuarantinedCommits(clock.Now())
			select {
			case cmd := <-w.commands:
				w.handle(cmd)
			case <-time.After(2 * time.Second):
				t.Fatal("quarantine status not delivered")
			}
			if q.quarantined != 1 || !w.colosseum.creditBlocked(charKey) || len(w.colosseum.refunds) != 0 {
				t.Fatal("in-progress status released quarantine or authorized refund")
			}

			// Final status releases quarantine and clears the block, still with zero refunds.
			st.mu.Lock()
			st.txStatus = finalStatus
			st.mu.Unlock()
			w.quarantineCheckAt = time.Time{}
			w.checkQuarantinedCommits(clock.Now())
			select {
			case cmd := <-w.commands:
				w.handle(cmd)
			case <-time.After(2 * time.Second):
				t.Fatal("final quarantine status not delivered")
			}
			if q.quarantined != 0 || w.colosseum.creditBlocked(charKey) || len(w.colosseum.refunds) != 0 {
				t.Fatalf("final status %q did not release quarantine cleanly", finalStatus)
			}
		})
	}
}

func TestRemL2ColRefundSurvivesDisconnectAndQuarantineAndReturnsOnLaterAdmission(t *testing.T) {
	t.Run("disconnect_and_rejoin_same_uid", func(t *testing.T) {
		start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
		w, clock, st, q := remL2ColWorld(t, start, 1, 1) // capacity 1

		alpha := addRemL2ColPlayer(t, w, st, 1, "alpha", "uid-alpha", 2615, 1726, true)
		beta := addRemL2ColPlayer(t, w, st, 2, "beta", "uid-beta", 2616, 1726, true)
		st.failures["beta"] = criticalCertifiedRejection(t)
		w.startColosseum(model.ColosseumTierA, start)

		// Alpha commits settlement; beta stays rejected until cancellation at minute 17.
		clock.Advance(50 * time.Second)
		w.tickColosseum(clock.Now())
		if write := awaitRemL2ColWrite(t, st.entered); write.account != "alpha" {
			t.Fatalf("unexpected settlement: %+v", write)
		}
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
		if alpha.Char.ColosseumElixirCredit || st.storedCredit("alpha") || w.colosseum.stage != 1 {
			t.Fatal("alpha did not settle before cancellation")
		}

		// Alpha disconnects before minute 17 cancellation runs.
		removeRemL2ColPlayer(w, alpha)
		clock.Advance(11*time.Minute + 10*time.Second)
		w.tickColosseum(clock.Now()) // cancels run -> queues refund for uid-alpha, preserves beta's credit
		if !beta.Char.ColosseumElixirCredit || !st.storedCredit("beta") {
			t.Fatal("unsettled participant lost credit on cancellation")
		}
		for len(q.pending) != 0 {
			if write := awaitRemL2ColWrite(t, st.entered); write.account != "beta" {
				t.Fatalf("cancellation wrote to the disconnected player: %+v", write)
			}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
		}

		// Repeated ticks while offline must neither drop the refund nor write to stale alpha.
		clock.Advance(time.Second)
		w.tickColosseum(clock.Now())
		if len(st.entered) != 0 {
			t.Fatal("offline tick wrote to a disconnected player")
		}

		// Next day: same character UID rejoins on a new Player/Session with credit=false and an Elixir.
		nextStart := start.Add(24 * time.Hour)
		clock.Advance(24*time.Hour - 12*time.Minute - time.Second)
		saved, err := st.LoadAccount("alpha")
		if err != nil || saved == nil || saved.Chars[0].ColosseumPendingCredit == "" {
			t.Fatalf("offline debit marker was not persisted: %v", err)
		}
		rejoined := placeRemL2ColPlayer(t, w, 10, saved, 2615, 1726)
		rejoined.Char.Inv[0] = model.Item{Index: colosseumElixirItem}
		published := false
		if !w.reconcileColosseumPendingCreditsOnAdmission(rejoined.Session, rejoined, nil, func() { published = true }) || published {
			t.Fatal("admission did not wait for the durable refund")
		}

		// Admission must trigger the durable refund on rejoined without consuming Inv[0].
		refWrite := awaitRemL2ColWrite(t, st.entered)
		if refWrite.account != "alpha" || !refWrite.credit {
			t.Fatalf("expected durable credit refund on rejoined player, got %+v", refWrite)
		}
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
		if !published || !rejoined.Char.ColosseumElixirCredit || !st.storedCredit("alpha") ||
			rejoined.Char.Inv[0].Index != colosseumElixirItem || w.colosseum.refunds["uid:uid-alpha"] != nil {
			t.Fatal("refund did not restore credit cleanly on rejoined player without consuming elixir")
		}

		// Next tick admits rejoined using the restored credit (no second elixir, no double-credit).
		w.startColosseum(model.ColosseumTierA, nextStart)
		if w.colosseum.paid[rejoined] != rejoined.Char || len(w.colosseum.unpaid) != 0 ||
			rejoined.Char.Inv[0].Index != colosseumElixirItem || len(st.entered) != 0 {
			t.Fatal("rejoined player was not admitted with the restored credit")
		}
	})

	t.Run("refund_quarantine_preserves_on_abort_and_dedups_on_commit", func(t *testing.T) {
		for _, finalStatus := range []string{"aborted", "committed"} {
			t.Run(finalStatus, func(t *testing.T) {
				start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
				w, clock, st, q := remL2ColWorld(t, start, 1, 2)
				w.criticalAccountContainment = true
				st.txStatus = "in progress"

				p := addRemL2ColPlayer(t, w, st, 1, "qrefund", "uid-qrefund", 2615, 1726, true)
				w.startColosseum(model.ColosseumTierA, start)
				// Queue a second player that blocks combat so p settles first.
				blocker := addRemL2ColPlayer(t, w, st, 2, "zblocker", "uid-zblocker", 2616, 1726, true)
				st.failures["zblocker"] = criticalCertifiedRejection(t)
				w.admitColosseumCredit(blocker)

				// Settle p (uid-qrefund sorts before uid-zblocker).
				clock.Advance(50 * time.Second)
				w.tickColosseum(clock.Now())
				awaitRemL2ColWrite(t, st.entered) // qrefund commits
				awaitRemL2ColWrite(t, st.entered) // zblocker rejected
				awaitReadyCriticalResults(t, q, 2)
				w.processCriticalCompletions(2)
				if p.Char.ColosseumElixirCredit || w.colosseum.stage != 1 {
					t.Fatal("setup: expected p settled and combat still waiting")
				}

				// Make the refund write fail with an unknown outcome.
				st.mu.Lock()
				st.failures["qrefund"] = &store.UnresolvedCommitError{XID: "9202", Cause: errors.New("refund ack lost")}
				st.mu.Unlock()
				clock.Advance(11*time.Minute + 10*time.Second)
				w.tickColosseum(clock.Now()) // cancels run -> submits refund for qrefund
				awaitRemL2ColWrite(t, st.entered)
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)

				if q.quarantined != 1 || w.colosseum.refunds["uid:uid-qrefund"] == nil ||
					!w.colosseum.creditBlocked("uid:uid-qrefund") {
					t.Fatal("quarantined refund was dropped or failed to block reuse")
				}
				// Ticks while quarantined must not drop refund or retry.
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
				if w.colosseum.refunds["uid:uid-qrefund"] == nil || len(st.entered) != 0 {
					t.Fatal("tick dropped quarantined refund or retried before resolution")
				}

				// Resolve quarantine with finalStatus.
				st.mu.Lock()
				st.txStatus = finalStatus
				st.failures["qrefund"] = nil
				st.mu.Unlock()
				w.quarantineCheckAt = time.Time{}
				w.checkQuarantinedCommits(clock.Now())
				select {
				case cmd := <-w.commands:
					w.handle(cmd)
				case <-time.After(2 * time.Second):
					t.Fatal("refund quarantine status not delivered")
				}
				if q.quarantined != 0 {
					t.Fatal("refund quarantine did not release after final status")
				}
				if finalStatus == "committed" {
					if w.colosseum.refunds["uid:uid-qrefund"] != nil {
						t.Fatal("committed refund remained queued (risk of double-credit)")
					}
					return
				}
				// Aborted: refund record survived with writeID cleared; returning player receives credit.
				if w.colosseum.refunds["uid:uid-qrefund"] == nil || w.colosseum.refunds["uid:uid-qrefund"].writeID != 0 {
					t.Fatal("aborted refund did not survive for retry")
				}
				w.onDisconnect(p.Session)
				removeRemL2ColPlayer(w, p)
				saved, err := st.LoadAccount("qrefund")
				if err != nil || saved == nil || saved.Chars[0].ColosseumPendingCredit == "" {
					t.Fatalf("aborted refund lost the debit marker: %v", err)
				}
				returned := placeRemL2ColPlayer(t, w, 20, saved, 2615, 1726)
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
				retryWrite := awaitRemL2ColWrite(t, st.entered)
				if retryWrite.account != "qrefund" || !retryWrite.credit {
					t.Fatalf("expected retry refund on returned player, got %+v", retryWrite)
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				if !returned.Char.ColosseumElixirCredit || !st.storedCredit("qrefund") || w.colosseum.refunds["uid:uid-qrefund"] != nil {
					t.Fatal("aborted refund did not restore credit on returned player")
				}
			})
		}
	})
}
