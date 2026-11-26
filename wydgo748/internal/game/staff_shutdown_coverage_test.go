package game

import (
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestShutdownCommandCoversAuthorizationCapacityReplayAndConflict(t *testing.T) {
	w, player, _ := handlerTestWorld(t)
	w.clock = newFakeClock(time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC))
	w.staffOps.request = func(string) {}

	cmd := control.ShutdownCommand{
		Version: 1, OperationID: "operation-shutdown-coverage", Action: "schedule",
		Mode: control.ShutdownModeRestart, DelaySeconds: 120, Reason: "coverage case",
	}
	for name, tc := range map[string]struct {
		actor     string
		authorize func() bool
	}{
		"missing actor":    {authorize: func() bool { return true }},
		"missing callback": {actor: "operator"},
		"denied":           {actor: "operator", authorize: func() bool { return false }},
	} {
		result := w.shutdownCommand(tc.actor, cmd, tc.authorize)
		if result.Code != "capability_required" {
			t.Fatalf("%s returned %q, want capability_required", name, result.Code)
		}
	}
	if len(w.staffOps.receipts) != 0 {
		t.Fatal("unauthorized commands were saved as operation receipts")
	}

	w.staffOps.receiptCount = map[string]int{"shutdown": maxStaffReceiptsPerKind}
	cmd.OperationID = "operation-shutdown-capacity"
	if result := w.shutdownCommand("operator", cmd, func() bool { return true }); result.Code != "operation_capacity" {
		t.Fatalf("full receipt set returned %q, want operation_capacity", result.Code)
	}
	w.staffOps.receiptCount["shutdown"] = 0

	w.shuttingDown = true
	cmd.OperationID = "operation-shutdown-maintenance"
	if result := w.shutdownCommand("operator", cmd, func() bool { return true }); result.Code != "server_maintenance" {
		t.Fatalf("maintenance returned %q, want server_maintenance", result.Code)
	}
	w.shuttingDown = false

	cancel := control.ShutdownCommand{
		Version: 1, OperationID: "operation-shutdown-unscheduled", Action: "cancel", Reason: "nothing scheduled",
	}
	if result := w.shutdownCommand("operator", cancel, func() bool { return true }); result.Code != "not_scheduled" {
		t.Fatalf("cancel without a plan returned %q, want not_scheduled", result.Code)
	}

	cmd.OperationID = "operation-shutdown-replay"
	first := w.shutdownCommand("operator", cmd, func() bool { return true })
	if first.Code != "ok" || !first.Status.Scheduled {
		t.Fatalf("schedule result=%+v, want scheduled success", first)
	}
	drainPackets(player)

	replay := w.shutdownCommand("operator", cmd, func() bool { return true })
	if replay.Code != "ok" || !replay.Replayed || !replay.Status.Scheduled || player.Session.QueuedPacketsForTest() != 0 {
		t.Fatalf("retry result=%+v or emitted a duplicate notice", replay)
	}

	conflict := cmd
	conflict.Reason = "different operation payload"
	result := w.shutdownCommand("operator", conflict, func() bool { return true })
	if result.Code != "operation_conflict" || !result.Status.Scheduled || player.Session.QueuedPacketsForTest() != 0 {
		t.Fatalf("conflicting operation result=%+v", result)
	}
}
