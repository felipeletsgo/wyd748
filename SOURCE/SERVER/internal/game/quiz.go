package game

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"strings"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/net"
)

// EXTENSAO_COORDENADA: versioned quiz with server-owned rounds and rewards.
// Event lifetime is explicitly process-local; a restart never resumes issuance.
type quizState struct {
	status          control.QuizStatus
	participants    map[*net.Session]*quizParticipant
	claimed         map[string]bool
	criticalRewards int
}
type quizReceipt = commandReceipt[control.QuizCommand, control.QuizResult]
type quizRequest = actorRequest[control.QuizCommand, control.QuizResult]

func (w *World) QuizStatus(ctx context.Context) (control.QuizStatus, error) {
	r, err := w.enqueueQuiz(&quizRequest{ctx: ctx})
	return r.Status, err
}
func (w *World) QuizCommand(ctx context.Context, actor string, cmd control.QuizCommand, authorize func() bool) (control.QuizResult, error) {
	if err := cmd.Validate(); err != nil {
		return control.QuizResult{}, err
	}
	return w.enqueueQuiz(&quizRequest{ctx: ctx, actor: actor, command: &cmd, authorize: authorize})
}
func (w *World) enqueueQuiz(req *quizRequest) (control.QuizResult, error) {
	req.reply = make(chan control.QuizResult, 1)
	return askActor(w, req.ctx, &w.quizPending, command{quiz: req}, req.reply)
}
func (w *World) quizSnapshot() control.QuizStatus {
	ensureEpoch(&w.quizEpoch)
	if !w.shuttingDown && w.quiz != nil && w.quiz.status.EndsAt != nil && !w.now().Before(*w.quiz.status.EndsAt) {
		w.endQuiz("time")
	}
	s := control.QuizStatus{}
	if w.quiz != nil {
		s = w.quiz.status
	}
	s.Version, s.Epoch, s.AsOf = 1, w.quizEpoch, w.now().UTC()
	return s
}
func (w *World) handleQuiz(req *quizRequest) {
	defer w.quizPending.Store(false)
	if req.ctx.Err() != nil {
		return
	}
	result := control.QuizResult{Code: "ok", Status: w.quizSnapshot()}
	if req.command == nil {
		req.reply <- result
		return
	}
	c := *req.command
	result.OperationID = c.OperationID
	finish := func(code string) { result.Code = code; req.reply <- result }
	if refusal := staffCommandRefusal(c, req.actor, req.authorize); refusal != "" {
		finish(refusal)
		return
	}
	if req.ctx.Err() != nil {
		return
	}
	if w.shuttingDown {
		finish("server_maintenance")
		return
	}
	if c.Epoch != w.quizEpoch {
		finish("stale_event")
		return
	}
	key := req.actor + ":" + c.OperationID
	previous, repeated, conflict := repeatedCommand(w.quizReceipts, key, c, w.now())
	if conflict {
		finish("operation_conflict")
		return
	}
	if repeated {
		// Return the current state, not a copy from before later changes.
		previous.Replayed, previous.Status = true, w.quizSnapshot()
		req.reply <- previous
		return
	}
	// Exhausting the bounded receipt cache must never prevent stopping the
	// current event. This permits at most one extra receipt until restart.
	if w.quiz != nil && w.quiz.criticalRewards != 0 {
		// Do not retain a busy receipt: the same authorized operation may retry
		// after the outstanding reward has reached a certified outcome.
		finish("event_busy")
		return
	}
	canStop := c.Action == "stop" && result.Status.Active && c.ExpectedEventID == result.Status.EventID
	if !canStop && !receiptRoom(w.quizReceipts, w.now()) {
		finish("operation_capacity")
		return
	}
	code := "ok"
	switch {
	case c.ExpectedEventID != result.Status.EventID:
		code = "stale_event"
	case c.Action == "start" && result.Status.Active:
		code = "event_active"
	case c.Action == "stop" && !result.Status.Active:
		code = "event_inactive"
	case c.Action == "start":
		item, exists := w.items[c.ItemID]
		if !exists || strings.TrimSpace(item.Name) == "" {
			code = "unknown_item"
			break
		}
		now := w.now().UTC()
		var eventID [16]byte
		if _, err := rand.Read(eventID[:]); err != nil {
			code = "event_id_unavailable"
			break
		}
		s := control.QuizStatus{EventID: hex.EncodeToString(eventID[:]), Active: true, ItemID: c.ItemID, ItemName: item.Name,
			RewardQuantity: c.RewardQuantity, StartedAt: &now, Actor: req.actor, NextRoundAt: &now, OperationID: c.OperationID}
		if c.DurationSeconds > 0 {
			end := now.Add(time.Duration(c.DurationSeconds) * time.Second)
			s.EndsAt = &end
		}
		w.quiz = &quizState{status: s}
		w.tickQuiz(now)
	case c.Action == "stop":
		w.endQuiz("manual")
	}
	result.Code, result.Status = code, w.quizSnapshot()

	keepReceipt(&w.quizReceipts, key, c, result, w.now())
	log.Printf("[web-admin] quiz actor=%q operation=%q action=%q reason=%q result=%q item=%d quantity=%d seconds=%d", req.actor, c.OperationID, c.Action, c.Reason, code, c.ItemID, c.RewardQuantity, c.DurationSeconds)
	req.reply <- result
}
