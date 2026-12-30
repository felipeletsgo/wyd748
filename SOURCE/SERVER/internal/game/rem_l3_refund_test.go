package game

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type remL3RefundBatchWrite struct {
	accounts []string
	credits  []bool
	sidecar  bool
}

// remL3RefundStore is a deterministic, atomic multi-account store implementing
// criticalAccountStore, playerStateStore, and transactionStatusStore.
type remL3RefundStore struct {
	mu          sync.Mutex
	accounts    map[string]*model.Account
	writes      []remL3RefundBatchWrite
	entered     chan remL3RefundBatchWrite
	gates       map[string]<-chan struct{}
	batchGate   <-chan struct{}
	sidecarGate <-chan struct{}
	failures    map[string]error
	globalErr   error
	commitOnErr bool
	txStatus    string
	txStatusErr error
}

func newRemL3RefundStore() *remL3RefundStore {
	return &remL3RefundStore{
		accounts: make(map[string]*model.Account),
		entered:  make(chan remL3RefundBatchWrite, 32),
		gates:    make(map[string]<-chan struct{}),
		failures: make(map[string]error),
	}
}

func (s *remL3RefundStore) LoadAccount(name string) (*model.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc := s.accounts[name]; acc != nil {
		return accountStateSnapshot(acc), nil
	}
	return nil, nil
}

func (s *remL3RefundStore) SaveAccount(account *model.Account) error {
	return s.persistBatch([]*model.Account{account}, false)
}

func (s *remL3RefundStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	return s.persistBatch(accounts, false)
}

func (s *remL3RefundStore) SavePlayerState(_ *model.GuildRegistry, account *model.Account, _ string, _ *model.CharState) error {
	return s.persistBatch([]*model.Account{account}, true)
}

func (s *remL3RefundStore) TransactionStatus(string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.txStatus, s.txStatusErr
}

func (s *remL3RefundStore) persistBatch(accounts []*model.Account, sidecar bool) error {
	ev := remL3RefundBatchWrite{
		accounts: make([]string, len(accounts)),
		credits:  make([]bool, len(accounts)),
		sidecar:  sidecar,
	}
	var gates []<-chan struct{}
	s.mu.Lock()
	for i, acc := range accounts {
		ev.accounts[i] = acc.Name
		if len(acc.Chars) > 0 {
			ev.credits[i] = acc.Chars[0].ColosseumElixirCredit
		}
		if g := s.gates[acc.Name]; g != nil {
			gates = append(gates, g)
		}
	}
	if sidecar && s.sidecarGate != nil {
		gates = append(gates, s.sidecarGate)
	}
	if !sidecar && s.batchGate != nil {
		gates = append(gates, s.batchGate)
	}
	s.mu.Unlock()

	s.entered <- ev
	for _, g := range gates {
		<-g
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var err error
	for _, acc := range accounts {
		if err = s.failures[acc.Name]; err != nil {
			break
		}
	}
	if err == nil {
		err = s.globalErr
	}
	if err != nil {
		if s.commitOnErr {
			for _, acc := range accounts {
				s.accounts[acc.Name] = accountStateSnapshot(acc)
			}
			s.writes = append(s.writes, ev)
		}
		return err
	}
	for _, acc := range accounts {
		s.accounts[acc.Name] = accountStateSnapshot(acc)
	}
	s.writes = append(s.writes, ev)
	return nil
}

func (s *remL3RefundStore) storedCredit(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.accounts[name]
	return acc != nil && len(acc.Chars) > 0 && acc.Chars[0].ColosseumElixirCredit
}

// writeCount returns the committed writes that hold the account.
func (s *remL3RefundStore) writeCount(name string, sidecar bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, w := range s.writes {
		if w.sidecar == sidecar && slices.Contains(w.accounts, name) {
			n++
		}
	}
	return n
}

func (s *remL3RefundStore) committedBatchWrites() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, w := range s.writes {
		if !w.sidecar {
			n++
		}
	}
	return n
}

func awaitRemL3RefundWrite(t *testing.T, ch <-chan remL3RefundBatchWrite) remL3RefundBatchWrite {
	t.Helper()
	select {
	case w := <-ch:
		return w
	case <-time.After(10 * time.Second):
		t.Fatal("expected critical batch write did not start")
		return remL3RefundBatchWrite{}
	}
}

func remL3RefundWorld(t *testing.T, st *remL3RefundStore, start time.Time, workers, capacity int) (*World, *fakeClock, *criticalPersistence) {
	t.Helper()
	w, clock := colosseumWorld(t, start)
	w.store = st
	w.commands = make(chan command, 16)
	q := newCriticalTestQueue(t, st, workers, capacity)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return w, clock, q
}

func discardRemL3RefundWorld(t *testing.T, q *criticalPersistence) {
	t.Helper()
	q.closeAdmission()
	select {
	case <-q.stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("discarded world critical workers did not stop")
	}
}

func seedRemL3RefundAccount(st *remL3RefundStore, name, uid string, credit bool) {
	acc := newShutdownAccount(name)
	acc.Chars[0].UID = uid
	acc.Chars[0].ColosseumElixirCredit = credit
	st.mu.Lock()
	st.accounts[name] = accountStateSnapshot(acc)
	st.mu.Unlock()
}

func loadRemL3RefundPlayer(t *testing.T, w *World, st *remL3RefundStore, id uint16, name string, x, y uint16) *Player {
	t.Helper()
	acc, err := st.LoadAccount(name)
	if err != nil || acc == nil {
		t.Fatalf("load account %q: acc=%v err=%v", name, acc, err)
	}
	p := addShutdownPlayer(w, id, acc)
	settleWrites(w)
	p.X, p.Y = x, y
	w.updatePlayerSpatial(p)
	settleWrites(w)
	w.indexPlayerCharacter(p)
	settleWrites(w)
	claimCriticalTestPlayers(t, w, p)
	settleWrites(w)
	return p
}

func openRemL3RefundCombat(t *testing.T, w *World, clock *fakeClock, q *criticalPersistence, st *remL3RefundStore) {
	t.Helper()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	settleWrites(w)
	awaitRemL3RefundWrite(t, st.entered)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	settleWrites(w)
	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 {
		t.Fatal("roster acknowledgement opened combat before the first wave")
	}
	clock.current = w.colosseum.startedAt.Add(time.Minute)
	w.tickColosseum(clock.Now())
	settleWrites(w)
	awaitRemL3RefundWrite(t, st.entered)
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	settleWrites(w)
}

func TestRemL3RefundNoPrematureDebitOnCancellationAndDiscardedWorld(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	st := newRemL3RefundStore()
	seedRemL3RefundAccount(st, "alpha", "uid-alpha", true)
	seedRemL3RefundAccount(st, "beta", "uid-beta", true)

	// World 1: capacity 1, beta causes certified rejection on the atomic group write.
	w1, clock1, q1 := remL3RefundWorld(t, st, start, 1, 1)
	alpha1 := loadRemL3RefundPlayer(t, w1, st, 1, "alpha", 2615, 1726)
	beta1 := loadRemL3RefundPlayer(t, w1, st, 2, "beta", 2616, 1726)
	st.failures["beta"] = criticalCertifiedRejection(t)
	w1.startColosseum(model.ColosseumTierA, start)

	clock1.Advance(50 * time.Second)
	w1.tickColosseum(clock1.Now())
	ev := awaitRemL3RefundWrite(t, st.entered)
	if !slices.Equal(ev.accounts, []string{"alpha", "beta"}) || !slices.Equal(ev.credits, []bool{false, false}) {
		t.Fatalf("expected single atomic batch write for whole group, got %+v", ev)
	}
	awaitReadyCriticalResults(t, q1, 1)
	w1.processCriticalCompletions(1)

	// Neither participant may be debited when the atomic group write rejects.
	if !alpha1.Char.ColosseumElixirCredit || !beta1.Char.ColosseumElixirCredit ||
		!st.storedCredit("alpha") || !st.storedCredit("beta") ||
		w1.colosseum.stage != 1 || colosseumMobs(w1) != 0 {
		t.Fatal("rejected atomic batch debited a participant or published combat")
	}

	// Alpha disconnects and the run cancels at minute 17 with zero in-memory refunds needed.
	removeRemL2ColPlayer(w1, alpha1)
	clock1.Advance(11*time.Minute + 10*time.Second)
	w1.tickColosseum(clock1.Now())
	if len(w1.colosseum.refunds) != 0 || !st.storedCredit("alpha") || !st.storedCredit("beta") {
		t.Fatal("cancellation created premature debit or relied on in-memory refunds")
	}

	// Simulate process exit: discard World 1 completely and reload durable state into World 2.
	discardRemL3RefundWorld(t, q1)
	st.mu.Lock()
	st.failures["beta"] = nil
	st.mu.Unlock()

	nextStart := start.Add(24 * time.Hour)
	w2, clock2, q2 := remL3RefundWorld(t, st, nextStart, 1, 1) // capacity 1
	alpha2 := loadRemL3RefundPlayer(t, w2, st, 10, "alpha", 2615, 1726)
	beta2 := loadRemL3RefundPlayer(t, w2, st, 11, "beta", 2616, 1726)
	alpha2.Char.Inv[0] = model.Item{Index: colosseumElixirItem}
	beta2.Char.Inv[0] = model.Item{Index: colosseumElixirItem}
	if !alpha2.Char.ColosseumElixirCredit || !beta2.Char.ColosseumElixirCredit {
		t.Fatal("discarded World state lost unused durable credits")
	}

	w2.startColosseum(model.ColosseumTierA, nextStart)
	if len(w2.colosseum.unpaid) != 0 || len(w2.colosseum.paid) != 2 ||
		alpha2.Char.Inv[0].Index != colosseumElixirItem || beta2.Char.Inv[0].Index != colosseumElixirItem {
		t.Fatal("preserved credits did not admit both participants without consuming elixirs")
	}

	// Prepare the entire roster atomically under capacity 1.
	clock2.Advance(50 * time.Second)
	w2.tickColosseum(clock2.Now())
	ev2 := awaitRemL3RefundWrite(t, st.entered)
	if !slices.Equal(ev2.accounts, []string{"alpha", "beta"}) || !slices.Equal(ev2.credits, []bool{false, false}) {
		t.Fatalf("unexpected atomic settlement write: %+v", ev2)
	}
	awaitReadyCriticalResults(t, q2, 1)
	w2.processCriticalCompletions(1)
	openRemL3RefundCombat(t, w2, clock2, q2, st)
	if w2.colosseum.stage != 2 || colosseumMobs(w2) == 0 ||
		alpha2.Char.ColosseumElixirCredit || beta2.Char.ColosseumElixirCredit ||
		st.storedCredit("alpha") || st.storedCredit("beta") || st.committedBatchWrites() != 3 {
		t.Fatalf("atomic settlement did not open combat once with both debits durable: stage=%d mobs=%d writes=%d",
			w2.colosseum.stage, colosseumMobs(w2), st.committedBatchWrites())
	}
	colosseumFixturesState(t, w2, arenaGateItem, gateOpen)

	// Simulate another process exit after combat started: no duplication or credit gifting.
	discardRemL3RefundWorld(t, q2)
	w3, _, q3 := remL3RefundWorld(t, st, nextStart.Add(24*time.Hour), 1, 2)
	alpha3 := loadRemL3RefundPlayer(t, w3, st, 20, "alpha", 2615, 1726)
	beta3 := loadRemL3RefundPlayer(t, w3, st, 21, "beta", 2616, 1726)
	if alpha3.Char.ColosseumElixirCredit || beta3.Char.ColosseumElixirCredit {
		t.Fatal("settled credits reappeared after discarding World state")
	}
	discardRemL3RefundWorld(t, q3)
}

func TestRemL3RefundBlockedParticipantPreventsPrematureDebitBeforeDiscardedWorld(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	st := newRemL3RefundStore()
	seedRemL3RefundAccount(st, "alpha", "uid-alpha", true)
	seedRemL3RefundAccount(st, "beta", "uid-beta", true)

	w, clock, q := remL3RefundWorld(t, st, start, 1, 4)
	alpha := loadRemL3RefundPlayer(t, w, st, 1, "alpha", 2615, 1726)
	beta := loadRemL3RefundPlayer(t, w, st, 2, "beta", 2616, 1726)
	w.startColosseum(model.ColosseumTierA, start)

	// Hold an unrelated foreground critical write on beta so beta cannot settle yet.
	betaGate, releaseBeta := criticalGate(t)
	st.gates["beta"] = betaGate
	t.Cleanup(releaseBeta)
	if _, err := w.submitCriticalWrite(
		criticalWrite{accounts: []*model.Account{accountStateSnapshot(beta.Account)}},
		[]*Player{beta},
		func(criticalPersistenceResult) error { return nil },
	); err != nil {
		t.Fatalf("submit blocking write on beta: %v", err)
	}
	awaitRemL3RefundWrite(t, st.entered)

	// Before the busy cutoff, the whole group waits. Alpha is not debited alone.
	clock.Advance(39 * time.Second)
	w.tickColosseum(clock.Now())
	if len(st.entered) != 0 || w.colosseum.stage != 1 || colosseumMobs(w) != 0 ||
		!alpha.Char.ColosseumElixirCredit || !st.storedCredit("alpha") {
		t.Fatal("ready participant was prematurely debited while another participant was blocked")
	}

	// Alpha leaves, run cancels at minute 17, beta's unrelated write finishes, World is discarded.
	removeRemL2ColPlayer(w, alpha)
	clock.Advance(11*time.Minute + 10*time.Second)
	w.tickColosseum(clock.Now())
	if len(w.colosseum.refunds) != 0 {
		t.Fatal("cancellation queued unnecessary in-memory refunds")
	}
	releaseBeta()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	discardRemL3RefundWorld(t, q)

	// Fresh World sees both durable credits intact.
	w2, _, q2 := remL3RefundWorld(t, st, start.Add(24*time.Hour), 1, 2)
	alpha2 := loadRemL3RefundPlayer(t, w2, st, 10, "alpha", 2615, 1726)
	beta2 := loadRemL3RefundPlayer(t, w2, st, 11, "beta", 2616, 1726)
	if !alpha2.Char.ColosseumElixirCredit || !beta2.Char.ColosseumElixirCredit {
		t.Fatal("blocked cancellation lost credits after World discard")
	}
	discardRemL3RefundWorld(t, q2)
}

func TestRemL3RefundAtomicBatchParksBehindConcurrentAutosaveBeforeFirstWave(t *testing.T) {
	start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
	st := newRemL3RefundStore()
	seedRemL3RefundAccount(st, "alpha", "uid-alpha", true)
	seedRemL3RefundAccount(st, "beta", "uid-beta", true)

	w, clock, q := remL3RefundWorld(t, st, start, 2, 4)
	sidecarGate, releaseSidecar := criticalGate(t)
	st.sidecarGate = sidecarGate
	t.Cleanup(releaseSidecar)

	alpha := loadRemL3RefundPlayer(t, w, st, 1, "alpha", 2615, 1726)
	beta := loadRemL3RefundPlayer(t, w, st, 2, "beta", 2616, 1726)
	w.startColosseum(model.ColosseumTierA, start)

	// Queue a concurrent background autosave on alpha carrying credit=true.
	if err := w.queueAccountAutoSave(alpha, clock.Now()); err != nil {
		t.Fatalf("queue autosave: %v", err)
	}
	autoEv := awaitRemL3RefundWrite(t, st.entered)
	if !autoEv.sidecar || !slices.Equal(autoEv.accounts, []string{"alpha"}) || !slices.Equal(autoEv.credits, []bool{true}) {
		t.Fatalf("unexpected autosave write: %+v", autoEv)
	}

	// Preparation parks the entire group settlement behind alpha's autosave.
	clock.Advance(50 * time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 1 || colosseumMobs(w) != 0 || q.parked != 1 {
		t.Fatalf("group settlement did not park behind autosave: stage=%d mobs=%d parked=%d",
			w.colosseum.stage, colosseumMobs(w), q.parked)
	}
	// Repeated tick while parked must be idempotent.
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if q.parked != 1 || len(st.entered) != 0 || w.colosseum.stage != 1 {
		t.Fatal("parked group settlement duplicated writes or opened combat early")
	}

	releaseSidecar()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	settleWrites(w) // acknowledges autosave -> dispatches parked batch

	batchEv := awaitRemL3RefundWrite(t, st.entered)
	if batchEv.sidecar || !slices.Equal(batchEv.accounts, []string{"alpha", "beta"}) || !slices.Equal(batchEv.credits, []bool{false, false}) {
		t.Fatalf("dispatched parked batch unexpected: %+v", batchEv)
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)

	openRemL3RefundCombat(t, w, clock, q, st)
	if w.colosseum.stage != 2 || colosseumMobs(w) == 0 ||
		alpha.Char.ColosseumElixirCredit || beta.Char.ColosseumElixirCredit ||
		st.storedCredit("alpha") || st.storedCredit("beta") || st.committedBatchWrites() != 3 {
		t.Fatalf("parked atomic settlement did not commit and open combat cleanly: stage=%d mobs=%d writes=%d",
			w.colosseum.stage, colosseumMobs(w), st.committedBatchWrites())
	}
	colosseumFixturesState(t, w, arenaGateItem, gateOpen)
}

func TestRemL3RefundUnknownBatchOutcomeQuarantinesGroupAndReconcilesAcrossDiscardedWorld(t *testing.T) {
	for _, finalStatus := range []string{"aborted", "committed"} {
		t.Run(finalStatus, func(t *testing.T) {
			start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
			st := newRemL3RefundStore()
			seedRemL3RefundAccount(st, "alpha", "uid-alpha", true)
			seedRemL3RefundAccount(st, "beta", "uid-beta", true)
			st.txStatus = "in progress"
			st.globalErr = &store.UnresolvedCommitError{XID: "9301", Cause: errors.New("batch commit ack lost")}
			st.commitOnErr = finalStatus == "committed"

			w, clock, q := remL3RefundWorld(t, st, start, 1, 4)
			alpha := loadRemL3RefundPlayer(t, w, st, 1, "alpha", 2615, 1726)
			beta := loadRemL3RefundPlayer(t, w, st, 2, "beta", 2616, 1726)
			w.startColosseum(model.ColosseumTierA, start)

			clock.Advance(50 * time.Second)
			w.tickColosseum(clock.Now())
			ev := awaitRemL3RefundWrite(t, st.entered)
			if !slices.Equal(ev.accounts, []string{"alpha", "beta"}) {
				t.Fatalf("expected atomic group write, got %+v", ev)
			}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)

			alphaKey := colosseumCharacterKey(alpha, alpha.Char)
			betaKey := colosseumCharacterKey(beta, beta.Char)
			if q.quarantined != 1 || !alpha.PersistencePoisoned || !beta.PersistencePoisoned ||
				!alpha.Session.IsClosed() || !beta.Session.IsClosed() ||
				w.colosseum.stage != 1 || colosseumMobs(w) != 0 ||
				!w.colosseum.creditBlocked(alphaKey) || !w.colosseum.creditBlocked(betaKey) {
				t.Fatal("unknown batch outcome did not quarantine and block the whole group without publishing combat")
			}

			// Cancel run at minute 17: unknown outcome must never authorize refunds or drop blocks.
			clock.Advance(11*time.Minute + 10*time.Second)
			w.tickColosseum(clock.Now())
			if len(w.colosseum.refunds) != 0 ||
				!w.colosseum.creditBlocked(alphaKey) || !w.colosseum.creditBlocked(betaKey) {
				t.Fatal("cancellation authorized refunds or dropped blocks for quarantined group")
			}

			// In-progress status keeps quarantine and blocks held.
			w.quarantineCheckAt = time.Time{}
			w.checkQuarantinedCommits(clock.Now())
			select {
			case cmd := <-w.commands:
				w.handle(cmd)
			case <-time.After(10 * time.Second):
				t.Fatal("in-progress quarantine status not delivered")
			}
			if q.quarantined != 1 || !w.colosseum.creditBlocked(alphaKey) || !w.colosseum.creditBlocked(betaKey) {
				t.Fatal("in-progress status released quarantine or credit blocks")
			}

			// Final status releases quarantine and blocks with zero refunds.
			st.mu.Lock()
			st.txStatus = finalStatus
			st.mu.Unlock()
			w.quarantineCheckAt = time.Time{}
			w.checkQuarantinedCommits(clock.Now())
			select {
			case cmd := <-w.commands:
				w.handle(cmd)
			case <-time.After(10 * time.Second):
				t.Fatal("final quarantine status not delivered")
			}
			if q.quarantined != 0 || len(w.colosseum.refunds) != 0 ||
				w.colosseum.creditBlocked(alphaKey) || w.colosseum.creditBlocked(betaKey) {
				t.Fatalf("final status %q did not release quarantine cleanly", finalStatus)
			}

			// Discard World state and verify reloaded durable credits match final DB outcome exactly.
			discardRemL3RefundWorld(t, q)
			w2, _, q2 := remL3RefundWorld(t, st, start.Add(24*time.Hour), 1, 2)
			alpha2 := loadRemL3RefundPlayer(t, w2, st, 20, "alpha", 2615, 1726)
			beta2 := loadRemL3RefundPlayer(t, w2, st, 21, "beta", 2616, 1726)
			wantCredit := finalStatus == "aborted"
			if alpha2.Char.ColosseumElixirCredit != wantCredit || beta2.Char.ColosseumElixirCredit != wantCredit {
				t.Fatalf("reloaded durable credits for %q = (%v,%v); want (%v,%v)",
					finalStatus, alpha2.Char.ColosseumElixirCredit, beta2.Char.ColosseumElixirCredit, wantCredit, wantCredit)
			}
			discardRemL3RefundWorld(t, q2)
		})
	}
}
