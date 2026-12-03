package game

import (
	"time"

	"wydgo/internal/model"
)

type instanceQuizAnswer struct {
	character *model.Char
	uid       string
	correct   bool
}

// The actor retains choices across admission failures and certified rejections.
// They never enter the durable snapshot or the rollback image of a room.
type instanceQuizAnswers struct {
	stage    int
	deadline time.Time
	players  map[*Player]instanceQuizAnswer
}

func instanceQuizDeadline(inst *ItemInstance) time.Time {
	if !inst.QuizDeadline.IsZero() {
		return inst.QuizDeadline
	}
	return inst.QuizAt
}

func (w *World) openInstanceQuiz(inst *ItemInstance, deadline time.Time) {
	inst.QuizAt, inst.QuizDeadline = deadline, deadline
	delete(w.instanceQuizAnswers, inst)
	w.scheduleInstanceQuizCutoff(deadline)
}

func (w *World) scheduleInstanceQuizCutoff(deadline time.Time) {
	if w.nextInstanceQuizCutoff.IsZero() || deadline.Before(w.nextInstanceQuizCutoff) {
		w.nextInstanceQuizCutoff = deadline
	}
}

func (answers instanceQuizAnswers) matches(inst *ItemInstance) bool {
	return answers.players != nil && answers.stage == inst.CurrentStage &&
		answers.deadline.Equal(instanceQuizDeadline(inst))
}

// Capture before tick, packet or completion effects can move a participant.
// Worlds with no quiz due do not scan their rooms.
func (w *World) captureDueQuizAnswers() {
	if w.oxQuizMode || !w.nextInstanceQuizCutoff.IsZero() {
		w.captureDueQuizAnswersAt(w.now())
	}
}

func (w *World) captureDueQuizAnswersAt(now time.Time) {
	w.captureOXAnswers(now)
	if w.nextInstanceQuizCutoff.IsZero() || w.shuttingDown || now.Before(w.nextInstanceQuizCutoff) {
		return
	}
	w.nextInstanceQuizCutoff = time.Time{}
	for _, inst := range w.itemInstances {
		if inst == nil || inst.QuizAt.IsZero() || w.instanceQuizAnswers[inst].matches(inst) {
			continue
		}
		deadline := instanceQuizDeadline(inst)
		if now.Before(deadline) {
			w.scheduleInstanceQuizCutoff(deadline)
			continue
		}
		if stage, ok := instanceStageForMob(inst); ok && stage.Quiz != nil {
			w.captureInstanceQuizAnswers(inst, stage.Quiz, deadline)
		}
	}
}

func (w *World) captureInstanceQuizAnswers(inst *ItemInstance, quiz *model.VolatileInstanceQuiz, now time.Time) instanceQuizAnswers {
	if answers := w.instanceQuizAnswers[inst]; answers.matches(inst) {
		return answers
	}
	deadline := instanceQuizDeadline(inst)
	if !deadline.IsZero() && deadline.Before(now) {
		now = deadline
	}
	answers := instanceQuizAnswers{stage: inst.CurrentStage, deadline: deadline,
		players: make(map[*Player]instanceQuizAnswer, len(inst.MemberIDs))}
	for _, id := range inst.MemberIDs {
		p := w.playersByID[id]
		if p == nil || !p.InWorld || p.Char == nil || p.Account == nil {
			continue
		}
		// Apply steps due at or before the cutoff. Later steps still run
		// normally and cannot change this answer.
		w.applyDuePlayerMovement(p, now)
		answers.players[p] = instanceQuizAnswer{p.Char, p.Char.UID, instanceQuizCorrect(p, quiz)}
	}
	if w.instanceQuizAnswers == nil {
		w.instanceQuizAnswers = make(map[*ItemInstance]instanceQuizAnswers)
	}
	w.instanceQuizAnswers[inst] = answers
	return answers
}

func (answers instanceQuizAnswers) correct(p *Player) bool {
	answer, ok := answers.players[p]
	return ok && answer.character == p.Char && answer.uid == p.Char.UID && answer.correct
}
