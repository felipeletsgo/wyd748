package game

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/store"
)

type remL2CancelStore struct {
	store.Store
	started  chan string
	canceled chan string
	calls    atomic.Int32
}

func (s *remL2CancelStore) TransactionStatusContext(ctx context.Context, xid string) (string, error) {
	s.calls.Add(1)
	s.started <- xid
	<-ctx.Done()
	s.canceled <- xid
	return "", ctx.Err()
}

func TestRemL2ScanCancel(t *testing.T) {
	st := &remL2CancelStore{
		started:  make(chan string, 7),
		canceled: make(chan string, 7),
	}
	xids := make(map[uint64]string, 7)
	for i := uint64(1); i <= 7; i++ {
		xids[i] = fmt.Sprintf("xid-%d", i)
	}
	w := inlineWorld(&World{
		store:                 st,
		commands:              make(chan command, 16),
		criticalQuarantineXID: xids,
	})
	defer w.cancelQuarantineScan()

	w.checkQuarantinedCommits(time.Now())

	if !w.quarantineCheckRunning {
		t.Fatal("expected quarantine check to be running")
	}
	if w.quarantineRemaining != 7 {
		t.Fatalf("expected quarantineRemaining 7, got %d", w.quarantineRemaining)
	}
	if w.quarantineCancel == nil {
		t.Fatal("expected quarantineCancel to be set")
	}

	for i := 0; i < quarantineScanWorkers; i++ {
		select {
		case <-st.started:
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting for worker %d lookup to start", i+1)
		}
	}

	if got := st.calls.Load(); got != quarantineScanWorkers {
		t.Fatalf("expected %d in-flight lookups before cancel, got %d", quarantineScanWorkers, got)
	}

	w.cancelQuarantineScan()

	if w.quarantineCheckRunning {
		t.Fatal("expected quarantineCheckRunning to be false after cancel")
	}
	if w.quarantineRemaining != 0 {
		t.Fatalf("expected quarantineRemaining 0 after cancel, got %d", w.quarantineRemaining)
	}
	if w.quarantineCancel != nil {
		t.Fatal("expected quarantineCancel to be nil after cancel")
	}

	for i := 0; i < quarantineScanWorkers; i++ {
		select {
		case <-st.canceled:
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting for worker %d lookup to observe cancellation", i+1)
		}
	}

	select {
	case xid := <-st.started:
		t.Fatalf("unexpected extra lookup started for %q after cancel", xid)
	case <-time.After(50 * time.Millisecond):
	}

	if got := st.calls.Load(); got != quarantineScanWorkers {
		t.Fatalf("expected %d total lookups, got %d", quarantineScanWorkers, got)
	}
	select {
	case cmd := <-w.commands:
		t.Fatalf("unexpected command enqueued after cancel: %+v", cmd)
	default:
	}
}

func TestRemL2ReleaseOnce(t *testing.T) {
	var nilCont *criticalContinuation
	nilCont.releaseQuarantineOnce("committed")

	empty := &criticalContinuation{}
	empty.releaseQuarantineOnce("committed")

	var calls []string
	var cont *criticalContinuation
	cont = &criticalContinuation{
		releaseQuarantine: func(status string) {
			calls = append(calls, status)
			if len(calls) > 1 {
				return
			}
			cont.releaseQuarantineOnce("aborted")
		},
	}

	cont.releaseQuarantineOnce("committed")
	cont.releaseQuarantineOnce("aborted")

	if len(calls) != 1 || calls[0] != "committed" {
		t.Fatalf("expected single release callback with status committed, got %v", calls)
	}
	if cont.releaseQuarantine != nil {
		t.Fatal("expected releaseQuarantine callback to be cleared")
	}
}

func TestRemL2LeaderChain(t *testing.T) {
	a := runeTrackMember{ID: 1, UID: "char-a"}
	b := runeTrackMember{ID: 2, UID: "char-b"}
	c := runeTrackMember{ID: 3, UID: "char-c"}
	outsider := runeTrackMember{ID: 4, UID: "char-outsider"}

	group := runeTrackParty{
		Leader:  a,
		Members: []runeTrackMember{a, b, c},
	}
	inst := &ItemInstance{
		RuntimeID: "rt-1",
		RuneTrack: &runeTrackRuntime{
			Parties: []runeTrackParty{group},
		},
	}
	w := inlineWorld(&World{
		itemInstances: map[string]*ItemInstance{
			inst.RuntimeID: inst,
		},
		pendingRuneTrackLeaders: []pendingRuneTrackLeader{
			{runtimeID: "rt-other", from: a, to: c},
			{runtimeID: "rt-1", from: a, to: b},
			{runtimeID: "rt-1", from: b, to: outsider},
			{runtimeID: "rt-1", from: a, to: c},
			{runtimeID: "rt-1", from: b, to: c},
		},
	})

	got := w.effectiveRuneTrackLeader("rt-1", &inst.RuneTrack.Parties[0])
	if got != c {
		t.Fatalf("expected effective leader %+v, got %+v", c, got)
	}
	if inst.RuneTrack.Parties[0].Leader != a {
		t.Fatalf("expected stored leader to remain %+v before drain, got %+v", a, inst.RuneTrack.Parties[0].Leader)
	}

	w.drainPendingRuneTrackLeaders()

	if inst.RuneTrack.Parties[0].Leader != c {
		t.Fatalf("expected drained leader %+v, got %+v", c, inst.RuneTrack.Parties[0].Leader)
	}
	if len(w.pendingRuneTrackLeaders) != 0 {
		t.Fatalf("expected pendingRuneTrackLeaders to be empty after drain, got %d", len(w.pendingRuneTrackLeaders))
	}
	if after := w.effectiveRuneTrackLeader("rt-1", &inst.RuneTrack.Parties[0]); after != c {
		t.Fatalf("expected effective leader %+v after drain, got %+v", c, after)
	}
}
