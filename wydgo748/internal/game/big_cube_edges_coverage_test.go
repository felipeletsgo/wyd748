package game

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestResolveBigCubeQuestionRejectsInvalidState(t *testing.T) {
	w, _, _, _, clock := instanceTestWorld()
	tests := []struct {
		name string
		inst *ItemInstance
	}{
		{name: "not big cube", inst: &ItemInstance{Config: model.VolatileInstance{StateMachine: "timed"}}},
		{name: "stage below range", inst: &ItemInstance{Config: bigCubeTestConfig(), CurrentStage: -1}},
		{name: "stage above range", inst: &ItemInstance{Config: bigCubeTestConfig(), CurrentStage: 1}},
		{name: "quiz missing", inst: &ItemInstance{Config: model.VolatileInstance{StateMachine: "big_cube", Stages: []model.VolatileInstanceStage{{}}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if w.resolveBigCubeQuestion(test.inst, clock.Now()) {
				t.Fatal("invalid Big Cube state was resolved")
			}
		})
	}
	if w.resolveBigCubeQuestion(nil, clock.Now()) {
		t.Fatal("nil Big Cube instance was resolved")
	}
}

func TestResolveBigCubeQuestionDropsMissingMembersAndContinuesNonFinalStage(t *testing.T) {
	t.Run("no active members", func(t *testing.T) {
		w, _, _, _, clock := instanceTestWorld()
		inst := &ItemInstance{Config: bigCubeTestConfig(), RuntimeID: "no-members", CurrentStage: 0,
			MemberIDs: []uint16{999}, QuizAt: clock.Now(), QuizDeadline: clock.Now().Add(10 * time.Second)}
		if !w.resolveBigCubeQuestion(inst, clock.Now()) || len(inst.MemberIDs) != 0 ||
			!inst.QuizAt.IsZero() || !inst.QuizDeadline.IsZero() || inst.CombatDeadline.IsZero() {
			t.Fatalf("empty answer set was not safely reset: %+v", inst)
		}
	})

	t.Run("non-final answer uses nonnegative transition", func(t *testing.T) {
		w, leader, _, st, clock := instanceTestWorld()
		cfg := bigCubeTestConfig()
		cfg.Stages = append(cfg.Stages, cfg.Stages[0])
		cfg.TransitionSeconds = -1
		inst := &ItemInstance{Config: cfg, RuntimeID: "next-question", CurrentStage: 0,
			MemberIDs: []uint16{leader.ID}}
		leader.X, leader.Y = cfg.Stages[0].Quiz.TrueX, cfg.Stages[0].Quiz.TrueY
		leader.Char.X, leader.Char.Y = leader.X, leader.Y
		if !w.resolveBigCubeQuestion(inst, clock.Now()) || len(inst.MemberIDs) != 1 ||
			!inst.TransitionAt.Equal(clock.Now()) || !inst.TransitionDeadline.Equal(inst.TransitionAt) || st.gameSaves != 1 {
			t.Fatalf("non-final transition=%+v members=%v saves=%d", inst, inst.MemberIDs, st.gameSaves)
		}
	})
}

func TestResolveBigCubeQuestionRestoresRAMWhenPersistenceFails(t *testing.T) {
	w, leader, _, st, clock := instanceTestWorld()
	inst := &ItemInstance{Config: bigCubeTestConfig(), RuntimeID: "failed-answer", CurrentStage: 0,
		MemberIDs: []uint16{leader.ID}, QuizAt: clock.Now(), QuizDeadline: clock.Now().Add(10 * time.Second)}
	leader.X, leader.Y = inst.Config.Stages[0].Quiz.TrueX, inst.Config.Stages[0].Quiz.TrueY
	leader.Char.X, leader.Char.Y = leader.X, leader.Y
	beforeInstance := *inst
	beforeCharacter := cloneCharacterState(leader.Char)
	beforeX, beforeY := leader.X, leader.Y
	st.err = errors.New("database unavailable")

	if w.resolveBigCubeQuestion(inst, clock.Now()) {
		t.Fatal("uncommitted Big Cube answer was published")
	}
	if !reflect.DeepEqual(*inst, beforeInstance) || !reflect.DeepEqual(*leader.Char, beforeCharacter) ||
		leader.X != beforeX || leader.Y != beforeY {
		t.Fatal("failed answer persistence did not restore the player and instance")
	}
}
