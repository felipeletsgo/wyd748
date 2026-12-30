package game

import (
	"context"
	"strings"
	"testing"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

func invokeQuizRequest(w *World, ctx context.Context, actor string, command *control.QuizCommand, authorize func() bool) (control.QuizResult, bool) {
	reply := make(chan control.QuizResult, 1)
	w.quizPending.Store(true)
	w.handleQuiz(&quizRequest{ctx: ctx, actor: actor, command: command, authorize: authorize, reply: reply})
	settleWrites(w)
	select {
	case result := <-reply:
		return result, true
	default:
		return control.QuizResult{}, false
	}
}

func validQuizStart(w *World, operationID string) control.QuizCommand {
	status := w.quizSnapshot()
	settleWrites(w)
	return control.QuizCommand{
		Version: 1, OperationID: operationID, Epoch: status.Epoch, ExpectedEventID: status.EventID,
		Action: "start", Reason: "coverage test", ItemID: 500, RewardQuantity: 1, DurationSeconds: 60,
	}
}

func TestQuizHandleRequestRejectsInvalidAndUnauthorizedCommands(t *testing.T) {
	tests := []struct {
		name      string
		actor     string
		authorize func() bool
		mutate    func(*control.QuizCommand)
		want      string
	}{
		{name: "invalid command", actor: "operator", authorize: func() bool { return true }, mutate: func(c *control.QuizCommand) { c.Version = 0 }, want: "invalid_command"},
		{name: "empty actor", actor: "", authorize: func() bool { return true }, want: "capability_required"},
		{name: "missing authorizer", actor: "operator", authorize: nil, want: "capability_required"},
		{name: "denied capability", actor: "operator", authorize: func() bool { return false }, want: "capability_required"},
		{name: "stale epoch", actor: "operator", authorize: func() bool { return true }, mutate: func(c *control.QuizCommand) { c.Epoch = strings.Repeat("0", 32) }, want: "stale_event"},
		{name: "stale event", actor: "operator", authorize: func() bool { return true }, mutate: func(c *control.QuizCommand) { c.ExpectedEventID = strings.Repeat("a", 32) }, want: "stale_event"},
		{name: "unknown item", actor: "operator", authorize: func() bool { return true }, mutate: func(c *control.QuizCommand) { c.ItemID = 65500 }, want: "unknown_item"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, _, _, _ := killRewardTestWorld(t, nil)
			command := validQuizStart(w, "quiz-edge-operation-01")
			if test.mutate != nil {
				test.mutate(&command)
			}
			result, replied := invokeQuizRequest(w, context.Background(), test.actor, &command, test.authorize)
			if !replied || result.Code != test.want || w.quizPending.Load() {
				t.Fatalf("request result=%+v replied=%v pending=%v", result, replied, w.quizPending.Load())
			}
			if w.quiz != nil {
				t.Fatal("rejected start created an event")
			}
		})
	}
}

func TestQuizHandleRequestCancellationAndNilCommand(t *testing.T) {
	w, _, _, _ := killRewardTestWorld(t, nil)
	if result, replied := invokeQuizRequest(w, context.Background(), "operator", nil, nil); !replied || result.Code != "ok" || w.quizPending.Load() {
		t.Fatalf("status request result=%+v replied=%v pending=%v", result, replied, w.quizPending.Load())
	}

	ctx, cancel := context.WithCancel(context.Background())
	command := validQuizStart(w, "quiz-cancel-operation-01")
	result, replied := invokeQuizRequest(w, ctx, "operator", &command, func() bool {
		cancel()
		return true
	})
	if replied || result.Code != "" || w.quizPending.Load() || w.quiz != nil || len(w.quizReceipts) != 0 {
		t.Fatalf("canceled command was applied: result=%+v replied=%v pending=%v", result, replied, w.quizPending.Load())
	}
}

func TestQuizHandleRequestBusyCapacityAndLifecycleCodes(t *testing.T) {
	t.Run("unknown name", func(t *testing.T) {
		w, _, _, _ := killRewardTestWorld(t, nil)
		w.items[500] = model.ItemDef{Index: 500, Name: "   "}
		command := validQuizStart(w, "quiz-unknown-name-01")
		if result := executeQuiz(w, command, true); result.Code != "unknown_item" {
			t.Fatal(result)
		}
	})

	t.Run("active event", func(t *testing.T) {
		w, _, _, _ := killRewardTestWorld(t, nil)
		startTestQuiz(t, w)
		command := validQuizStart(w, "quiz-second-start-01")
		if result := executeQuiz(w, command, true); result.Code != "event_active" {
			t.Fatal(result)
		}
	})

	t.Run("pending critical reward", func(t *testing.T) {
		w, _, _, _ := killRewardTestWorld(t, nil)
		startTestQuiz(t, w)
		w.quiz.criticalRewards = 1
		status := w.quizSnapshot()
		command := control.QuizCommand{Version: 1, OperationID: "quiz-busy-stop-0001", Epoch: status.Epoch,
			ExpectedEventID: status.EventID, Action: "stop", Reason: "test stop"}
		if result := executeQuiz(w, command, true); result.Code != "event_busy" || !result.Status.Active {
			t.Fatal(result)
		}
	})

	t.Run("receipt capacity", func(t *testing.T) {
		w, _, _, _ := killRewardTestWorld(t, nil)
		w.quizReceipts = make(map[string]quizReceipt, 1024)
		for i := 0; i < 1024; i++ {
			w.quizReceipts["occupied:"+string(rune(i+1))] = quizReceipt{}
		}
		command := validQuizStart(w, "quiz-capacity-start-01")
		if result := executeQuiz(w, command, true); result.Code != "operation_capacity" || w.quiz != nil {
			t.Fatal(result)
		}
	})

	t.Run("inactive event", func(t *testing.T) {
		w, _, _, _ := killRewardTestWorld(t, nil)
		start := startTestQuiz(t, w)
		status := w.quizSnapshot()
		stop := control.QuizCommand{Version: 1, OperationID: "quiz-lifecycle-stop-01", Epoch: status.Epoch,
			ExpectedEventID: status.EventID, Action: "stop", Reason: "test stop"}
		if result := executeQuiz(w, stop, true); result.Code != "ok" {
			t.Fatal(result)
		}
		stop.OperationID = "quiz-lifecycle-stop-02"
		if result := executeQuiz(w, stop, true); result.Code != "event_inactive" || result.Status.Active {
			t.Fatal(result)
		}
		if start.OperationID == stop.OperationID {
			t.Fatal("test command IDs collided")
		}
	})
}
