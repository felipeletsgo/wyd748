package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/lang"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type maintenanceProcessCommand struct {
	Change    *control.ShutdownCommand
	Deny      bool
	Drain     bool
	FailDrain bool
}

type maintenanceProcessResult struct {
	Result  control.ShutdownResult
	Status  control.ShutdownStatus
	Error   string
	Blocked bool
	Notices []string
	Pending int
	Drained bool
}

func TestMaintenanceProcessWorker(t *testing.T) {
	channel := uint8(1)
	switch os.Getenv("WYD_MAINTENANCE_PROCESS_CHANNEL") {
	case "1":
	case "2":
		channel = 2
	default:
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: os.Getenv("WYD_MAINTENANCE_PROCESS_DB"), MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	w := newZoneTestWorld()
	w.store, w.channel, w.commands = pg, channel, make(chan command, 64)
	player := addZonePlayer(w, 1, 2100, 2100, 100)
	if channel == 2 {
		WithLanguage(lang.Portuguese)(w)
	}
	requests := make(chan MaintenanceRequest, 4)
	WithRemoteChannels(3 - channel)(w)
	WithDistributedMaintenance(func(request MaintenanceRequest) { requests <- request })(w)
	if err := w.loadMaintenanceAtBoot(); err != nil {
		t.Fatal(err)
	}
	actorDone := make(chan struct{})
	go func() { defer close(actorDone); w.run(nil, ctx.Done()); settleWrites(w) }()
	tickDone := make(chan struct{})
	go func() {
		defer close(tickDone)
		ticks := time.NewTicker(50 * time.Millisecond)
		defer ticks.Stop()
		for {
			select {
			case now := <-ticks.C:
				_ = w.submitStaff(ctx, "test.maintenance.tick", func() {
					if !w.shuttingDown {
						w.tickStaffOps(now)
					}
				})
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() { cancel(); <-actorDone; <-tickDone }()

	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	if err := out.Encode(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	for {
		var cmd maintenanceProcessCommand
		if err := in.Decode(&cmd); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		reply := maintenanceProcessResult{}
		if cmd.Change != nil {
			reply.Result, err = w.ShutdownCommand(ctx, "maintenance-operator", *cmd.Change, func() bool { return !cmd.Deny })
		} else if cmd.Drain {
			select {
			case request := <-requests:
				err = w.submitStaff(ctx, "test.maintenance.failure", func() {
					player.InWorld = false
					if cmd.FailDrain {
						w.shutdownErr = errors.New("injected critical write failure")
					}
				})
				if err == nil {
					reply.Drained = w.Shutdown(3 * time.Second)
				}
				if reply.Drained {
					err = w.CompleteScheduledMaintenance(ctx, request.PlanID)
				}
			default:
				err = errors.New("maintenance request did not reach the supervisor")
			}
		} else {
			reply.Status, err = w.ShutdownStatus(ctx)
		}
		if err != nil {
			reply.Error = err.Error()
		}
		blocked := make(chan bool, 1)
		if err := w.submitStaff(ctx, "test.maintenance.observation", func() {
			blocked <- w.shutdownLoginsBlocked(w.now())
		}); err != nil {
			t.Fatal(err)
		}
		reply.Blocked, reply.Pending = <-blocked, len(requests)
		for {
			packet, ok := player.Session.DequeuePacketForTest()
			if !ok {
				break
			}
			if wire.Decrypt(packet) && wire.ParseHeader(packet).Type == wire.OpMessagePanel {
				reply.Notices = append(reply.Notices, strings.TrimRight(string(packet[12:107]), "\x00"))
			}
		}
		if err := out.Encode(reply); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMaintenanceAcrossOSProcessesPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	conn, database := isolatedAuditProcessSchema(t, ctx)
	start := func(channel uint8) *npcTestProcess {
		t.Helper()
		return startAuditChannelProcess(t, ctx, channel, "TestMaintenanceProcessWorker",
			"WYD_MAINTENANCE_PROCESS_DB="+database, fmt.Sprintf("WYD_MAINTENANCE_PROCESS_CHANNEL=%d", channel))
	}
	one, two := start(1), start(2)
	call := func(p *npcTestProcess, cmd maintenanceProcessCommand) maintenanceProcessResult {
		t.Helper()
		var result maintenanceProcessResult
		if err := p.exchange(cmd, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	change := func(p *npcTestProcess, cmd control.ShutdownCommand, code string, replay bool) maintenanceProcessResult {
		t.Helper()
		got := call(p, maintenanceProcessCommand{Change: &cmd})
		if got.Error != "" || got.Result.Code != code || got.Result.Replayed != replay {
			t.Fatalf("command %s: expected %s, replay=%v, got %+v", cmd.OperationID, code, replay, got)
		}
		return got
	}
	wait := func(p *npcTestProcess, check func(maintenanceProcessResult) bool) maintenanceProcessResult {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			got := call(p, maintenanceProcessCommand{})
			if check(got) {
				return got
			}
			if time.Now().After(deadline) {
				t.Fatalf("channel did not converge: %+v", got)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	command := func(id, action, mode string, delay int) control.ShutdownCommand {
		return control.ShutdownCommand{Version: 1, OperationID: "maintenance-test-" + id, Action: action, Mode: mode, DelaySeconds: delay, Reason: "Validate shared maintenance"}
	}
	first := command("same-operation", "schedule", "restart", 600)
	if got := call(one, maintenanceProcessCommand{Change: &first, Deny: true}); got.Result.Code != "capability_required" {
		t.Fatalf("an unauthorized command was accepted: %+v", got)
	}
	// Concurrent attempts with the same authorized operation share one receipt.
	results := make(chan maintenanceProcessResult, 2)
	for _, peer := range []*npcTestProcess{one, two} {
		go func() {
			var got maintenanceProcessResult
			if err := peer.exchange(maintenanceProcessCommand{Change: &first}, &got); err != nil {
				got.Error = err.Error()
			}
			results <- got
		}()
	}
	left, right := <-results, <-results
	if left.Error != "" || right.Error != "" || left.Result.Code != "ok" || right.Result.Code != "ok" ||
		left.Result.Replayed == right.Result.Replayed || !left.Result.Status.At.Equal(*right.Result.Status.At) {
		t.Fatalf("one command did not produce one durable plan: %+v %+v", left, right)
	}
	gotNotices := append(left.Notices, right.Notices...)
	if len(gotNotices) != 2 {
		t.Fatalf("schedule should send one notice per channel: %q", gotNotices)
	}
	change(two, command("same-operation", "schedule", "shutdown", 600), "operation_conflict", false)
	change(two, command("another-schedule", "schedule", "shutdown", 600), "already_scheduled", false)
	altered := command("replace-plan", "reschedule", "shutdown", 60)
	altered.ExpectedRevision = left.Result.Status.Revision
	change(two, altered, "ok", false)
	wait(one, func(p maintenanceProcessResult) bool { return p.Blocked && p.Status.Mode == "shutdown" })
	replayed := change(one, altered, "ok", true)
	if len(replayed.Notices) != 0 {
		t.Fatal("replaying a receipt issued another notice")
	}
	cancelPlan := command("cancel-plan", "cancel", "", 0)
	cancelPlan.ExpectedRevision = replayed.Result.Status.Revision
	cancelled := change(two, cancelPlan, "ok", false)
	if len(cancelled.Notices) != 1 || !strings.Contains(cancelled.Notices[0], "foi cancelada") {
		t.Fatalf("Portuguese cancellation notice: %q", cancelled.Notices)
	}
	wait(one, func(p maintenanceProcessResult) bool {
		return !p.Blocked && len(p.Notices) == 1 && strings.Contains(p.Notices[0], "was cancelled")
	})

	// Fail the receipt insert after the plan update. Neither mutation can commit.
	if _, err := conn.Exec(ctx, `ALTER TABLE game_maintenance_operations ADD CONSTRAINT test_receipt_failure CHECK (operation_id <> 'maintenance-test-retry')`); err != nil {
		t.Fatal(err)
	}
	retry := command("retry", "schedule", "restart", 60)
	if got := call(one, maintenanceProcessCommand{Change: &retry}); got.Error == "" {
		t.Fatal("injected transaction failure was ignored")
	}
	if got := call(two, maintenanceProcessCommand{}); got.Status.Scheduled || got.Pending != 0 {
		t.Fatalf("failed operation changed shared state: %+v", got)
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE game_maintenance_operations DROP CONSTRAINT test_receipt_failure`); err != nil {
		t.Fatal(err)
	}
	change(one, retry, "ok", false)
	two.stop()
	two = start(2)
	wait(two, func(p maintenanceProcessResult) bool { return p.Blocked && p.Status.Scheduled && p.Pending == 0 })
	change(two, retry, "ok", true)
	if _, err := conn.Exec(ctx, `UPDATE game_maintenance SET execute_at=clock_timestamp() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	wait(one, func(p maintenanceProcessResult) bool { return p.Pending == 1 })
	wait(two, func(p maintenanceProcessResult) bool { return p.Pending == 1 })
	late := command("too-late", "cancel", "", 0)
	late.ExpectedRevision = call(one, maintenanceProcessCommand{}).Status.Revision
	change(one, late, "already_started", false)
	if got := call(two, maintenanceProcessCommand{Drain: true, FailDrain: true}); got.Drained || got.Error != "" {
		t.Fatalf("failed critical drain was acknowledged: %+v", got)
	}
	if got := call(one, maintenanceProcessCommand{Drain: true}); !got.Drained || got.Error != "" {
		t.Fatalf("channel 1 drain failed: %+v", got)
	}
	var completed []int16
	if err := conn.QueryRow(ctx, `SELECT completed FROM game_maintenance WHERE singleton`).Scan(&completed); err != nil || !reflect.DeepEqual(completed, []int16{1}) {
		t.Fatalf("durable completion: %v, %v", completed, err)
	}
	one.stop()
	two.stop()
	one, two = start(1), start(2)
	wait(two, func(p maintenanceProcessResult) bool { return p.Pending == 1 })
	if got := call(one, maintenanceProcessCommand{}); got.Pending != 0 || got.Blocked {
		t.Fatalf("completed channel restarted its drain: %+v", got)
	}
	if got := call(two, maintenanceProcessCommand{Drain: true}); !got.Drained || got.Error != "" {
		t.Fatalf("recovered channel drain failed: %+v", got)
	}
	wait(one, func(p maintenanceProcessResult) bool { return !p.Status.Scheduled && !p.Blocked && p.Pending == 0 })
}
