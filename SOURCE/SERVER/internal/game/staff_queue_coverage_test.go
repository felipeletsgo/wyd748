package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestStaffNoticeCancelReturnsNoResultWhileWorldIsStillRunning(t *testing.T) {
	w := inlineWorld(&World{commands: make(chan command, 1)})
	w.staffOps.notices = []*staffNotice{{id: 1}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	release, resume := criticalGate(t)
	type reply struct {
		result control.NoticeResult
		err    error
	}
	response := make(chan reply, 1)
	cmd := control.NoticeCancelCommand{Version: 1, OperationID: "staff-cancel-queue-test"}
	go func() {
		result, err := w.CancelNotice(ctx, "operator", 1, cmd, func() bool {
			close(started)
			<-release
			return true
		})
		response <- reply{result, err}
	}()
	var pending command
	select {
	case pending = <-w.commands:
	case early := <-response:
		t.Fatalf("request failed before admission: %v", early.err)
	case <-ctx.Done():
		t.Fatal("staff request did not enqueue")
	}
	actorDone := make(chan struct{})
	go func() {
		defer close(actorDone)
		w.handleStaff(pending.staff)
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the World did not start the admitted operation")
	}
	cancel()
	select {
	case got := <-response:
		if !errors.Is(got.err, context.Canceled) || got.result.OperationID != "" || got.result.Code != "" {
			t.Errorf("canceled caller received a partial actor result: %+v, %v", got.result, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the caller waited for the actor after cancellation")
	}
	resume()
	select {
	case <-actorDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the World did not finish the admitted operation")
	}
	result, replayed, conflict := w.staffReceiptFor("notice-cancel", "operator", cmd.OperationID, "1")
	if !replayed || conflict || result.(control.NoticeResult).Code != "ok" ||
		len(w.staffOps.notices) != 0 || w.staffOps.pending.Load() != 0 {
		t.Fatal("the operation did not complete once and release its admission slot")
	}
}

func TestQueueStaffRunsAndReleasesHandledRequest(t *testing.T) {
	w := inlineWorld(&World{commands: make(chan command, 1)})
	run := make(chan struct{}, 1)
	release := make(chan struct{}, 1)
	result := make(chan error, 1)
	go func() {
		result <- w.queueStaff(context.Background(), "coverage", func() { run <- struct{}{} }, func() { release <- struct{}{} })
	}()
	queued := <-w.commands
	if queued.staff == nil || queued.staff.label != "coverage" {
		t.Fatalf("queued staff command = %+v", queued)
	}
	w.handleStaff(queued.staff)
	if err := <-result; err != nil {
		t.Fatalf("queueStaff() error = %v", err)
	}
	select {
	case <-run:
	default:
		t.Fatal("handled request did not run")
	}
	select {
	case <-release:
	default:
		t.Fatal("handled request did not release its admission slot")
	}
}

func TestQueueStaffReleasesFullAndCancelledRequests(t *testing.T) {
	full := inlineWorld(&World{commands: make(chan command, 1)})
	full.commands <- command{}
	releaseCalls := 0
	if err := full.queueStaff(context.Background(), "full", func() {}, func() { releaseCalls++ }); !errors.Is(err, control.ErrBusy) {
		t.Fatalf("full queue error = %v, want busy", err)
	}
	if releaseCalls != 1 {
		t.Fatalf("full queue released %d times, want 1", releaseCalls)
	}

	cancelled := inlineWorld(&World{commands: make(chan command, 1)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runCalls := 0
	releaseCalls = 0
	err := cancelled.queueStaff(ctx, "cancelled", func() { runCalls++ }, func() { releaseCalls++ })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled queue error = %v, want context.Canceled", err)
	}
	queued := <-cancelled.commands
	cancelled.handleStaff(queued.staff)
	if runCalls != 0 || releaseCalls != 1 {
		t.Fatalf("cancelled request ran %d times and released %d times", runCalls, releaseCalls)
	}
}
