package game

import (
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

// scriptedCriticalStore answers each write with the next scripted result.
// An exhausted script accepts every later write.
type scriptedCriticalStore struct {
	*criticalTestStore
	accountResults  []error
	instanceResults []error
}

func nextScripted(script *[]error) error {
	if len(*script) == 0 {
		return nil
	}
	err := (*script)[0]
	*script = (*script)[1:]
	return err
}

func (s *scriptedCriticalStore) SaveAccount(account *model.Account) error {
	s.entered <- criticalWrite{accounts: []*model.Account{account}}
	return nextScripted(&s.accountResults)
}

func (s *scriptedCriticalStore) SavePlayerStateBatch(_ *model.GuildRegistry, uid string, state *model.CharState, accounts ...*model.Account) error {
	s.entered <- criticalWrite{accounts: accounts, character: &criticalCharacterState{uid: uid, state: state}}
	return nextScripted(&s.accountResults)
}

func (s *scriptedCriticalStore) LoadInstanceState() (*model.InstanceStateSnapshot, error) {
	return nil, nil
}

func (s *scriptedCriticalStore) SaveInstanceState(state *model.InstanceStateSnapshot) error {
	s.entered <- criticalWrite{instances: state}
	return nextScripted(&s.instanceResults)
}

func (s *scriptedCriticalStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	s.entered <- criticalWrite{accounts: accounts, instances: state, instanceKeys: keys}
	return nextScripted(&s.instanceResults)
}

type retryFixture struct {
	*World
	t       *testing.T
	backend *scriptedCriticalStore
	queue   *criticalPersistence
	player  *Player
	final   *flushCraftStore
	time    *fakeClock
}

func newRetryFixture(t *testing.T, account, instance []error) *retryFixture {
	t.Helper()
	backend := &scriptedCriticalStore{criticalTestStore: &criticalTestStore{entered: make(chan criticalWrite, 64)},
		accountResults: account, instanceResults: instance}
	queue := newCriticalTestQueue(t, backend, 1, 4)
	w, p, final := criticalLifecycleTestWorld(t, queue)
	f := &retryFixture{World: w, t: t, backend: backend, queue: queue, player: p, final: final, time: newFakeClock(w.now())}
	settleWrites(w)
	w.clock = f.time
	return f
}

// settle delivers the write that must be in flight.
func (f *retryFixture) settle() criticalWrite {
	f.t.Helper()
	write := awaitCriticalWrite(f.t, f.backend.entered)
	awaitReadyCriticalResults(f.t, f.queue, 1)
	f.processCriticalCompletions(1)
	return write
}

func (f *retryFixture) advance(delay time.Duration) {
	f.time.Advance(delay)
	f.resumeCriticalDisconnects(8)
}

func (f *retryFixture) idle() bool {
	return len(f.queue.pending) == 0 && len(f.backend.entered) == 0
}

func repeatedRejection(t *testing.T, count int) []error {
	script := make([]error, count)
	for i := range script {
		script[i] = criticalCertifiedRejection(t)
	}
	return script
}

// BUG-080: a database outage during the final save must delay the logout, not
// lock the account until the process restarts.
func TestCriticalDisconnectRetriesCertifiedRejection(t *testing.T) {
	const outages = 12 // more attempts than any sensible retry limit
	f := newRetryFixture(t, repeatedRejection(t, outages), nil)
	p, session := f.player, f.player.Session
	p.Char.Gold = 4321
	f.handle(command{s: session})
	for attempt := range outages {
		if write := f.settle(); write.accounts[0].Chars[0].Gold != 4321 {
			t.Fatalf("attempt %d lost the retained state", attempt)
		}
		if len(f.criticalQuarantine) != 0 || p.PersistencePoisoned || f.shuttingDown || !f.idle() {
			t.Fatalf("attempt %d quarantined or replayed at once", attempt)
		}
		if f.players[session] != p || !f.criticalPlayerReserved(p) ||
			f.claimAccountSession(net.NewTestSession(2, 8), "held") {
			t.Fatalf("attempt %d released the account before it was saved", attempt)
		}
		f.advance(0)
		if !f.idle() {
			t.Fatalf("attempt %d ignored the retry delay", attempt)
		}
		f.advance(criticalRetryMaxDelay)
	}
	f.settle()
	if f.players[session] != nil || len(f.criticalDisconnects) != 0 || !f.idle() || f.final.saves != 0 ||
		!f.claimAccountSession(net.NewTestSession(3, 8), "held") {
		t.Fatal("the recovered database did not release the account exactly once")
	}
}

// An idle server has no command or completion that could resume the save.
func TestCriticalDisconnectRetryRunsOnIdleTick(t *testing.T) {
	f := newRetryFixture(t, repeatedRejection(t, 1), nil)
	f.handle(command{s: f.player.Session})
	f.settle()
	f.time.Advance(criticalRetryMaxDelay)
	f.tick()
	awaitCriticalWrite(t, f.backend.entered)
}

func TestCriticalDisconnectUnknownCommitAfterRejectionStaysQuarantined(t *testing.T) {
	f := newRetryFixture(t, append(repeatedRejection(t, 1), errors.New("commit acknowledgement lost")), nil)
	session := f.player.Session
	f.handle(command{s: session})
	f.settle()
	f.advance(criticalRetryMaxDelay)
	f.settle()
	for range 5 {
		f.advance(criticalRetryMaxDelay)
	}
	if len(f.criticalQuarantine) != 1 || len(f.backend.entered) != 0 || f.players[session] != f.player ||
		f.claimAccountSession(net.NewTestSession(2, 8), "held") {
		t.Fatal("an unknown commit was replayed or released")
	}
}

func TestCriticalDisconnectShutdownSavesRejectedState(t *testing.T) {
	f := newRetryFixture(t, repeatedRejection(t, 1), nil)
	f.player.Char.Gold = 777
	f.handle(command{s: f.player.Session})
	f.settle()
	done := make(chan error, 1)
	f.runShutdown(done)
	if err := <-done; err != nil || f.final.saves != 1 {
		t.Fatalf("shutdown lost the state that was waiting for a retry: saves=%d err=%v", f.final.saves, err)
	}
}

func TestCriticalDisconnectShutdownWithoutDatabaseNamesTheAccount(t *testing.T) {
	f := newRetryFixture(t, repeatedRejection(t, 1), nil)
	f.handle(command{s: f.player.Session})
	f.settle()
	f.final.err = criticalCertifiedRejection(t)
	done := make(chan error, 1)
	f.runShutdown(done)
	if err := <-done; !errors.Is(err, f.final.err) || !strings.Contains(err.Error(), `account "held"`) {
		t.Fatalf("shutdown hid an account that was not saved: %v", err)
	}
}

// Another process owns the account: its durable state is authoritative, and
// this snapshot can never be accepted. Keeping it would lock the account.
func TestCriticalDisconnectLostLeaseDiscardsStaleState(t *testing.T) {
	lost := errors.Join(store.ErrAccountLeaseFenced, criticalCertifiedRejection(t))
	f := newRetryFixture(t, []error{lost}, nil)
	session := f.player.Session
	f.handle(command{s: session})
	f.settle()
	f.advance(criticalRetryMaxDelay)
	if f.players[session] != nil || !f.idle() || len(f.criticalQuarantine) != 0 ||
		!f.claimAccountSession(net.NewTestSession(2, 8), "held") {
		t.Fatal("a lost lease kept or rewrote the account")
	}
}

func TestCriticalDisconnectRetriesMembershipRejection(t *testing.T) {
	f := newRetryFixture(t, nil, repeatedRejection(t, 3))
	p, session := f.player, f.player.Session
	room := addCriticalWaterRoom(f.World, p)
	f.handle(command{s: session})
	f.settle() // the account commits; the membership write follows
	for range 3 {
		f.settle()
		if f.players[session] != p || !itemInstanceHasMember(room, p.ID) || !f.idle() {
			t.Fatal("a rejected membership write changed the room or released the player")
		}
		f.advance(criticalRetryMaxDelay)
	}
	f.settle()
	if f.players[session] != nil || itemInstanceHasMember(room, p.ID) ||
		!f.claimAccountSession(net.NewTestSession(2, 8), "held") {
		t.Fatal("the recovered database did not finish the disconnect")
	}
}

// BUG-081: a rejected background save must not reserve the room forever.
func TestCriticalInstanceSaveRetriesCertifiedRejection(t *testing.T) {
	for _, whole := range []bool{false, true} {
		t.Run(map[bool]string{false: "rows", true: "whole"}[whole], func(t *testing.T) {
			f := newRetryFixture(t, nil, repeatedRejection(t, 3))
			room := addCriticalWaterRoom(f.World, f.player)
			f.markInstanceRuntimeDirty(room.RuntimeID)
			f.instanceStateDirty = whole
			f.flushInstanceStateIfDirty()
			for attempt := range 3 {
				f.settle()
				if len(f.criticalQuarantine) != 0 || f.shuttingDown || f.criticalInstanceReserved() || !f.instanceStateDirtyAny() {
					t.Fatalf("attempt %d kept the room reserved or lost its pending state", attempt)
				}
				f.flushInstanceStateIfDirty()
				if !f.idle() {
					t.Fatalf("attempt %d ignored the retry delay", attempt)
				}
				f.time.Advance(criticalRetryMaxDelay)
				f.flushInstanceStateIfDirty()
			}
			f.settle()
			if f.instanceStateDirtyAny() || f.criticalInstanceReserved() || !f.idle() {
				t.Fatal("the recovered database did not save the room")
			}
		})
	}
}

func TestCriticalInstanceSaveUnknownCommitStaysReserved(t *testing.T) {
	f := newRetryFixture(t, nil, []error{errors.New("commit acknowledgement lost")})
	room := addCriticalWaterRoom(f.World, f.player)
	f.markInstanceRuntimeDirty(room.RuntimeID)
	f.instanceStateDirty = false
	f.flushInstanceStateIfDirty()
	f.settle()
	f.time.Advance(time.Hour)
	f.flushInstanceStateIfDirty()
	if len(f.criticalQuarantine) != 1 || !f.criticalInstanceRuntimeReserved(room.RuntimeID) || len(f.backend.entered) != 0 {
		t.Fatal("an unknown room commit was replayed or released")
	}
}

func TestCriticalRetryDelayIsBounded(t *testing.T) {
	var retry criticalRetry
	now := time.Unix(1000, 0)
	previous := time.Duration(0)
	for range 600 {
		retry.reject(now)
		delay := retry.at.Sub(now)
		if delay <= 0 || delay < previous || delay > criticalRetryMaxDelay {
			t.Fatalf("delay %s after %s", delay, previous)
		}
		previous = delay
	}
	if previous != criticalRetryMaxDelay || !retry.waiting(now) || retry.waiting(retry.at) {
		t.Fatal("the retry delay is not bounded")
	}
}

// rejectingRuntimeStore refuses every write that contains one bad runtime.
type rejectingRuntimeStore struct {
	*scriptedCriticalStore
	bad       string
	rejection error
	saved     map[string]int
}

func (s *rejectingRuntimeStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	s.entered <- criticalWrite{accounts: accounts, instances: state, instanceKeys: keys}
	for _, key := range keys {
		if key.RuntimeID == s.bad {
			return s.rejection
		}
	}
	for _, key := range keys {
		s.saved[key.RuntimeID]++
	}
	return nil
}

// A room that can never be saved must not keep healthy rooms unsaved, even
// while one of them changes again before every flush.
func TestCriticalInstanceSaveIsolatesRejectedRoom(t *testing.T) {
	f := newRetryFixture(t, nil, nil)
	backend := &rejectingRuntimeStore{scriptedCriticalStore: f.backend, bad: "b", rejection: criticalCertifiedRejection(t), saved: map[string]int{}}
	f.queue.store = certified(backend)
	f.instanceStateDirty = false
	for _, id := range []string{"b", "c", "d"} {
		f.markInstanceRuntimeDirty(id)
	}
	for range 12 {
		f.markInstanceRuntimeDirty("a")
		f.flushInstanceStateIfDirty()
		f.settle()
		f.time.Advance(criticalRetryMaxDelay)
	}
	if backend.saved["a"] == 0 || backend.saved["c"] != 1 || backend.saved["d"] != 1 {
		t.Fatalf("a rejected room blocked healthy rooms: %v", backend.saved)
	}
	if _, dirty := f.instanceDirtyRuntimes["b"]; !dirty || len(f.criticalQuarantine) != 0 {
		t.Fatal("the rejected room lost its pending state")
	}
}

func TestCriticalDisconnectShutdownKeepsPendingShopHonor(t *testing.T) {
	f := newRetryFixture(t, nil, nil)
	p := f.player
	// The production adapter stores the account and its counters together.
	f.backend.failure = criticalCertifiedRejection(t)
	f.queue.store = certified(&criticalStateTestStore{&criticalBatchTestStore{f.backend.criticalTestStore}})
	backend := &honorShutdownStore{}
	f.store = backend
	shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
	p.GhostShop = shop
	f.registerGhostShop(shop)
	f.time.Advance(ghostShopHonorInterval)
	f.handle(command{s: p.Session})
	if write := f.settle(); write.character.state.SpecialCoins[honorCounter] != 1 || counterBalance(p, honorCounter) != 0 {
		t.Fatal("the fixture did not reject a save that carried honor")
	}
	done := make(chan error, 1)
	f.runShutdown(done)
	if err := <-done; err != nil || backend.state == nil || backend.state.SpecialCoins[honorCounter] != 1 {
		t.Fatalf("shutdown lost the honor that the rejected save carried: err=%v state=%+v", err, backend.state)
	}
}

type honorShutdownStore struct {
	atomicShutdownStore
	state *model.CharState
}

func (s *honorShutdownStore) SavePlayerState(_ *model.GuildRegistry, _ *model.Account, _ string, state *model.CharState) error {
	s.state = state
	return nil
}
