package game

import (
	"context"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// twoChannelProcesses joins two worlds as two processes do: each world runs its
// own command loop and the outboxes carry the requests and the replies.
func twoChannelProcesses(t *testing.T) (one, two *World, link chan bool) {
	t.Helper()
	worlds := make([]*World, 2)
	for i := range worlds {
		w := newZoneTestWorld()
		w.channel = byte(i + 1)
		w.commands = make(chan command, 16)
		w.items = map[uint16]model.ItemDef{777: {Index: 777, Name: "Event item"}}
		w.remoteChannels = map[byte]bool{byte(2 - i): true}
		w.outbox = &ChannelOutbox{process: fmt.Sprint("process-", i+1), channel: byte(i + 1), queue: make(chan store.ChannelMessage, 16)}
		worlds[i] = w
	}
	link = make(chan bool, 1)
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	for i, w := range worlds {
		go func() {
			for {
				select {
				case cmd := <-w.commands:
					w.handle(cmd)
					settleWrites(w)
				case <-done:
					return
				}
			}
		}()
		peer := worlds[1-i]
		go func() {
			connected := true
			for {
				select {
				case connected = <-link:
				case message := <-w.outbox.queue:
					if !connected {
						continue
					}
					if message.Kind == outboxReply {
						peer.outbox.deliverReply(message.Payload)
						continue
					}
					peer.commands <- command{queuedAt: time.Now(), apply: func() { peer.onChannelMessage(&message); settleWrites(peer) }}
				case <-done:
					return
				}
			}
		}()
	}
	return worlds[0], worlds[1], link
}

func sharedDropCommand(status control.GlobalDropStatus, operation, action string, limit int) control.GlobalDropCommand {
	c := control.GlobalDropCommand{Version: 1, OperationID: operation, Epoch: status.Epoch,
		ExpectedEventID: status.EventID, Action: action, Reason: "weekend event"}
	if action == "start" {
		c.ItemID, c.RatePercent, c.MaxDrops = 777, 100, limit
	}
	return c
}

func TestSharedGlobalDropCoversBothChannelsWithOneLimit(t *testing.T) {
	one, two, _ := twoChannelProcesses(t)
	shared, ctx := NewSharedEvents(one), context.Background()
	limits := func() (int, int) {
		a, errA := one.GlobalDropStatus(ctx)
		b, errB := two.GlobalDropStatus(ctx)
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if !a.Active {
			a.MaxDrops = 0
		}
		if !b.Active {
			b.MaxDrops = 0
		}
		return a.MaxDrops, b.MaxDrops
	}
	run := func(operation, action string, limit int) (control.GlobalDropCommand, control.GlobalDropResult) {
		t.Helper()
		status, err := shared.GlobalDropStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		c := sharedDropCommand(status, operation, action, limit)
		result, err := shared.GlobalDropCommand(ctx, "operator", c, alwaysAuthorized)
		if err != nil {
			t.Fatal(err)
		}
		return c, result
	}
	command, result := run("operation-start-000001", "start", 7)
	if result.Code != "ok" || !result.Status.Active || result.Status.MaxDrops != 7 || len(result.Status.Channels) != 2 {
		t.Fatalf("start = %+v", result)
	}
	if a, b := limits(); a != 4 || b != 3 {
		t.Fatalf("limits = %d and %d, want 4 and 3", a, b)
	}
	again, err := shared.GlobalDropCommand(ctx, "operator", command, alwaysAuthorized)
	if err != nil || again.Code != "ok" || !again.Replayed || again.Status.EventID != result.Status.EventID {
		t.Fatalf("repeated operation = %+v, %v", again, err)
	}
	command.MaxDrops = 9
	if again, _ = shared.GlobalDropCommand(ctx, "operator", command, alwaysAuthorized); again.Code != "operation_conflict" {
		t.Fatalf("changed operation = %q", again.Code)
	}
	if _, result = run("operation-start-000002", "start", 7); result.Code != "event_active" {
		t.Fatalf("second start = %q", result.Code)
	}
	if _, result = run("operation-stop-0000001", "stop", 0); result.Code != "ok" || result.Status.Active {
		t.Fatalf("stop = %+v", result)
	}
	if _, result = run("operation-stop-0000002", "stop", 0); result.Code != "event_inactive" {
		t.Fatalf("stop without an event = %q", result.Code)
	}
	// A limit of one item must not become "no limit" on the other channel.
	if _, result = run("operation-start-000003", "start", 1); result.Code != "ok" || result.Status.MaxDrops != 1 {
		t.Fatalf("single item start = %+v", result)
	}
	if a, b := limits(); a != 1 || b != 0 {
		t.Fatalf("limits = %d and %d, want 1 and 0", a, b)
	}
}

func TestSharedEventsNeedEveryChannelToStart(t *testing.T) {
	one, two, link := twoChannelProcesses(t)
	shared, ctx := NewSharedEvents(one), context.Background()
	link <- false
	link <- false
	status, err := shared.QuizStatus(ctx)
	if err != nil || len(status.MissingChannels) != 1 || status.MissingChannels[0] != 2 {
		t.Fatalf("status = %+v, %v", status, err)
	}
	c := control.QuizCommand{Version: 1, OperationID: "operation-quiz-000001", Epoch: status.Epoch,
		Action: "start", Reason: "weekend quiz", ItemID: 777, RewardQuantity: 1, DurationSeconds: 60}
	result, err := shared.QuizCommand(ctx, "operator", c, alwaysAuthorized)
	if err != nil || result.Code != "channel_unavailable" || result.Status.Active {
		t.Fatalf("start with a missing channel = %+v, %v", result, err)
	}
	link <- true
	link <- true
	if status, err = shared.QuizStatus(ctx); err != nil {
		t.Fatal(err)
	}
	c.OperationID, c.Epoch = "operation-quiz-000002", status.Epoch
	if result, err = shared.QuizCommand(ctx, "operator", c, func() bool { return false }); err != nil || result.Code != "capability_required" {
		t.Fatalf("unauthorized start = %+v, %v", result, err)
	}
	c.OperationID = "operation-quiz-000003"
	result, err = shared.QuizCommand(ctx, "operator", c, alwaysAuthorized)
	if err != nil || result.Code != "ok" || len(result.Status.Channels) != 2 {
		t.Fatalf("start = %+v, %v", result, err)
	}
	changed := c
	changed.Reason = "another event"
	if result, err = shared.QuizCommand(ctx, "operator", changed, alwaysAuthorized); err != nil || result.Code != "operation_conflict" {
		t.Fatalf("reused operation = %+v, %v", result, err)
	}
	for key, plan := range shared.quiz.plans {
		plan.at = plan.at.Add(-staffReceiptTTL)
		shared.quiz.plans[key] = plan
	}
	if result, err = shared.QuizCommand(ctx, "operator", changed, alwaysAuthorized); err != nil || result.Code == "operation_conflict" {
		t.Fatalf("operation after its receipt expired = %+v, %v", result, err)
	}
	if remote, err := two.QuizStatus(ctx); err != nil || !remote.Active || remote.Actor != "operator" {
		t.Fatalf("channel 2 = %+v, %v", remote, err)
	}
}

func TestEventControlsReachTheSelectedChannel(t *testing.T) {
	one, two, _ := twoChannelProcesses(t)
	ctx := context.Background()
	if one.EventChannel(3) != nil || one.EventChannel(1) != control.EventSources(one) {
		t.Fatal("unexpected channel selection")
	}
	remote := one.EventChannel(2)
	c := control.OXEventCommand{Version: 1, OperationID: "operation-remote-ox-0001", Action: "mode_on", Reason: "saturday event"}
	if result, err := remote.OXEventCommand(ctx, "operator", c, func() bool { return false }); err != nil || result.Code != "capability_required" || result.Status.Version != 1 {
		t.Fatalf("unauthorized command = %+v, %v", result, err)
	}
	two.commands <- command{queuedAt: time.Now(), apply: func() { two.oxQuizMode = true }}
	result, err := remote.OXEventCommand(ctx, "operator", c, alwaysAuthorized)
	if err != nil || result.Code != "unchanged" || result.OperationID != c.OperationID || !result.Status.QuizMode {
		t.Fatalf("command = %+v, %v", result, err)
	}
	if local, err := one.OXEventStatus(ctx); err != nil || local.QuizMode {
		t.Fatal("the request reached the channel of the panel")
	}
	if _, err := remote.BossesStatus(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := remote.ColosseumStatus(ctx); err != nil {
		t.Fatal(err)
	}
}
