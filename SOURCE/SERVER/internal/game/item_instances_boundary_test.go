package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestItemInstanceHelpersHandleNilInputs(t *testing.T) {
	if itemInstanceHasMember(nil, 1) {
		t.Fatal("nil instance reported a member")
	}
	if got := firstFreeVisibleInventorySlot(nil); got != -1 {
		t.Fatalf("nil character free slot = %d, want -1", got)
	}
}

func TestFirstFreeVisibleInventorySlotSkipsOccupiedCarrySlots(t *testing.T) {
	var ch model.Char
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		ch.Inv[slot].Index = uint16(slot + 1)
	}
	if got := firstFreeVisibleInventorySlot(&ch); got != -1 {
		t.Fatalf("full visible inventory free slot = %d, want -1", got)
	}
	ch.Inv[model.PlayerCarrySlots-1] = model.Item{}
	if got := firstFreeVisibleInventorySlot(&ch); got != model.PlayerCarrySlots-1 {
		t.Fatalf("last visible free slot = %d, want %d", got, model.PlayerCarrySlots-1)
	}
}

func TestItemInstanceForPlayerPrefersActiveMembershipOverExitGrace(t *testing.T) {
	w, leader, _, _, clock := instanceTestWorld()
	grace := &ItemInstance{
		RuntimeID: "completed-room", MemberIDs: []uint16{leader.ID}, RewardGranted: true,
		ExitAt: clock.Now().Add(5 * time.Second),
		Config: model.VolatileInstance{AllowChainDuringExitGrace: true, RewardItem: 3174},
	}
	active := &ItemInstance{RuntimeID: "active-room", MemberIDs: []uint16{leader.ID}}
	w.itemInstances = map[string]*ItemInstance{
		grace.RuntimeID:  grace,
		active.RuntimeID: active,
	}
	w.playerInstance = map[uint16]string{leader.ID: grace.RuntimeID}

	if got := w.itemInstanceForPlayer(leader.ID); got != active {
		t.Fatalf("active membership = %v, want runtime %q", got, active.RuntimeID)
	}
	if got := w.playerInstance[leader.ID]; got != active.RuntimeID {
		t.Fatalf("repaired membership index = %q, want %q", got, active.RuntimeID)
	}
}

func TestResolveItemInstanceQuizRejectsInvalidQuestionState(t *testing.T) {
	quiz := &model.VolatileInstanceQuiz{Answer: true, TrueX: 10, TrueY: 10}
	tests := []struct {
		name string
		inst *ItemInstance
	}{
		{name: "nil instance"},
		{name: "negative stage", inst: &ItemInstance{
			Config:       model.VolatileInstance{Stages: []model.VolatileInstanceStage{{Quiz: quiz}}},
			CurrentStage: -1,
		}},
		{name: "stage past end", inst: &ItemInstance{
			Config:       model.VolatileInstance{Stages: []model.VolatileInstanceStage{{Quiz: quiz}}},
			CurrentStage: 1,
		}},
		{name: "stage without quiz", inst: &ItemInstance{
			Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{}}},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if (&World{}).resolveItemInstanceQuiz(tc.inst, time.Unix(1, 0)) {
				t.Fatal("invalid quiz state was accepted")
			}
		})
	}
}

func TestResolveItemInstanceQuizClearsUnresolvableMembers(t *testing.T) {
	w, leader, _, _, clock := instanceTestWorld()
	leader.InWorld = false
	now := clock.Now()
	inst := &ItemInstance{
		RuntimeID: "stale-quiz", MemberIDs: []uint16{leader.ID, 65000},
		CurrentStage: 0, QuizAt: now, QuizDeadline: now.Add(10 * time.Second),
		CombatDeadline: now.Add(time.Minute), Deadline: now.Add(time.Minute),
		Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{
			Quiz: &model.VolatileInstanceQuiz{Answer: true, TrueX: 10, TrueY: 10},
		}}},
	}

	if !w.resolveItemInstanceQuiz(inst, now) {
		t.Fatal("quiz with no live members was not retired")
	}
	if len(inst.MemberIDs) != 0 || !inst.QuizAt.IsZero() || !inst.QuizDeadline.IsZero() {
		t.Fatalf("stale quiz membership or deadline remained: %+v", inst)
	}
	if !inst.CombatDeadline.Equal(now) || !inst.Deadline.Equal(now) {
		t.Fatalf("combat deadline = %v/%v, want %v", inst.CombatDeadline, inst.Deadline, now)
	}
	if _, dirty := w.instanceDirtyRuntimes[inst.RuntimeID]; !dirty {
		t.Fatal("retired quiz did not mark its runtime dirty")
	}
}

func TestSaveAccountsAtomicRejectsSynchronousWriteUnderCoordinator(t *testing.T) {
	w, leader, _, st, _ := instanceTestWorld()
	w.criticalWrites = &criticalPersistenceOwner{}

	err := w.saveAccountsAtomic(leader.Account)
	if !errors.Is(err, errSynchronousPersistenceDisabled) {
		t.Fatalf("saveAccountsAtomic error = %v", err)
	}
	if st.gameSaves != 0 {
		t.Fatalf("blocked synchronous save reached storage %d times", st.gameSaves)
	}
}

func TestSaveAccountsAtomicAllowsEmptyLegacyNoOp(t *testing.T) {
	w, _, _, _, _ := instanceTestWorld()
	legacy := &craftStore{}
	w.store = legacy
	if err := w.saveAccountsAtomic(); err != nil {
		t.Fatalf("empty save returned an error: %v", err)
	}
	if legacy.saves != 0 {
		t.Fatalf("empty save reached legacy storage %d times", legacy.saves)
	}
}

func TestResolveItemInstanceQuizAppliesCelestialLevelMilestone(t *testing.T) {
	w, leader, _, _, clock := instanceTestWorld()
	character := celestialCharacter("subcelestial", 119)
	character.UID = leader.Char.UID
	character.CelestialLevel40Unlocked = true
	character.CelestialLevel90Unlocked = true
	character.Exp = celestialNextLevel[119]
	character.Equip[1] = model.Item{Index: 3500}
	leader.Account.Chars[0] = *character
	leader.Char = &leader.Account.Chars[0]

	now := clock.Now()
	inst := &ItemInstance{
		RuntimeID: "celestial-quiz", LeaderID: leader.ID, MemberIDs: []uint16{leader.ID},
		CurrentStage: 0,
		Config: model.VolatileInstance{
			ID: "celestial-quiz", TransitionSeconds: -1,
			Stages: []model.VolatileInstanceStage{{Quiz: &model.VolatileInstanceQuiz{
				Answer: true, TrueX: 2200, TrueY: 2200,
				RewardExp: 20_000_000,
			}}},
		},
	}
	leader.X, leader.Y = 2200, 2200
	leader.Char.X, leader.Char.Y = leader.X, leader.Y

	if !w.resolveItemInstanceQuiz(inst, now) {
		t.Fatal("correct Celestial quiz answer was not admitted")
	}
	if leader.Char.Score.Level != 120 || leader.Char.CelestialCytheraTier != 1 ||
		leader.Char.Equip[1].Eff != [6]byte{3, 30, 4, 40} {
		t.Fatalf("quiz did not commit level and Cythera milestone: level=%d tier=%d item=%+v",
			leader.Char.Score.Level, leader.Char.CelestialCytheraTier, leader.Char.Equip[1])
	}
	if !inst.TransitionAt.Equal(now) || !inst.TransitionDeadline.Equal(now) {
		t.Fatalf("negative transition delay was not clamped: at=%v deadline=%v want=%v",
			inst.TransitionAt, inst.TransitionDeadline, now)
	}
}
