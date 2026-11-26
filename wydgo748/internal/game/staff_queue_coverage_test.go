package game

import (
	"context"
	"errors"
	"testing"

	"wydgo/internal/control"
)

func TestQueueStaffRunsAndReleasesHandledRequest(t *testing.T) {
	w := &World{commands: make(chan command, 1)}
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
	full := &World{commands: make(chan command, 1)}
	full.commands <- command{}
	releaseCalls := 0
	if err := full.queueStaff(context.Background(), "full", func() {}, func() { releaseCalls++ }); !errors.Is(err, control.ErrBusy) {
		t.Fatalf("full queue error = %v, want busy", err)
	}
	if releaseCalls != 1 {
		t.Fatalf("full queue released %d times, want 1", releaseCalls)
	}

	cancelled := &World{commands: make(chan command, 1)}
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
