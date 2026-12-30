package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestUntimedCubeRetriesFinalClear(t *testing.T) {
	for _, mode := range []string{"queue full", "write rejected"} {
		t.Run(mode, func(t *testing.T) {
			w, leader, _, _, clock := instanceTestWorld()
			rule := instanceTestRule()
			rule.Instance.ID = "cube"
			rule.Instance.NoCombatTimeout = true
			rule.Instance.RewardItem = 0
			w.volatiles.Items[100] = rule
			w.onUseItem(leader.Session, useItemPacket(0, 0))
			settleWrites(w)
			inst := w.itemInstances["cube"]
			if inst == nil || inst.Remaining != 1 || !inst.CombatDeadline.IsZero() {
				t.Fatal("fixture did not open an untimed Cube combat room")
			}
			var mob *Mob
			for id := range inst.MobIDs {
				mob = w.mobsByID[id]
			}
			base := &criticalTestStore{entered: make(chan criticalWrite, 2)}
			backend := &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}
			queue := newCriticalTestQueue(t, backend, 1, 1)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			if mode == "queue full" {
				_, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{{Name: "busy"}}},
					func(result criticalPersistenceResult) error { return result.err })
				if err != nil {
					t.Fatal(err)
				}
			} else {
				base.failure = criticalCertifiedRejection(t)
			}
			w.onItemInstanceMobKilled(mob, clock.Now())
			attempt := awaitCriticalWrite(t, base.entered)
			if (attempt.instances == nil) != (mode == "queue full") {
				t.Fatal("initial completion did not encounter the intended failure")
			}
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			base.failure = nil
			if inst.Remaining != 0 || inst.RewardGranted || !inst.ExitAt.IsZero() || w.shuttingDown {
				t.Fatal("initial failure did not leave a cleared room available for retry")
			}
			clock.Advance(time.Second)
			w.tickItemInstances(clock.Now())
			if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
				t.Fatal("tick did not retry the cleared room with no combat deadline")
			}
			if write := awaitCriticalWrite(t, base.entered); write.instances == nil {
				t.Fatal("retry did not submit the completion")
			}
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			w.tickItemInstances(clock.Now())
			if !inst.RewardGranted || !inst.ExitAt.Equal(clock.Now().Add(10*time.Second)) ||
				w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.shuttingDown {
				t.Fatal("completion retry did not start one exit grace period")
			}
		})
	}
}

// The last answer pays its experience in one write and closes the room in
// another. A rejected closure must not open the paid question again.
func TestBigCubeRejectedClosureDoesNotRepeatTheAnswer(t *testing.T) {
	w, leader, _, _, clock := instanceTestWorld()
	inst := &ItemInstance{Config: bigCubeTestConfig(), RuntimeID: "big-cube-test", CurrentStage: 0,
		LeaderID: leader.ID, MemberIDs: []uint16{leader.ID}, State: "big_cube_quiz",
		HardDeadline: clock.Now().Add(5 * time.Minute)}
	w.itemInstances = map[string]*ItemInstance{inst.RuntimeID: inst}
	w.playerInstance = map[uint16]string{leader.ID: inst.RuntimeID}
	quiz := inst.Config.Stages[0].Quiz
	leader.X, leader.Y = quiz.TrueX, quiz.TrueY
	leader.Char.X, leader.Char.Y = leader.X, leader.Y
	w.openInstanceQuiz(inst, clock.Now())
	claimCriticalTestPlayers(t, w, leader)
	base := &criticalTestStore{entered: make(chan criticalWrite, 2)}
	queue := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}, 1, 1)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	settle := func() criticalWrite {
		t.Helper()
		write := awaitCriticalWrite(t, base.entered)
		w.applyCriticalCompletion(awaitCriticalResult(t, queue))
		return write
	}

	w.tickItemInstances(clock.Now())
	answer := awaitCriticalWrite(t, base.entered)
	result := awaitCriticalResult(t, queue)
	base.failure = criticalCertifiedRejection(t)
	before := leader.Char.Exp
	w.applyCriticalCompletion(result)
	paid := leader.Char.Exp
	if len(answer.accounts) != 1 || inst.State != bigCubeCompleteState {
		t.Fatalf("the last answer did not settle: state=%q accounts=%d", inst.State, len(answer.accounts))
	}
	if closure := settle(); len(closure.accounts) != 0 || inst.RewardGranted || !inst.ExitAt.IsZero() {
		t.Fatal("the closure was not rejected")
	}
	base.failure = nil

	clock.Advance(time.Second)
	w.tickItemInstances(clock.Now())
	if !inst.QuizAt.IsZero() {
		t.Fatal("the rejected closure opened the paid question again")
	}
	settle()
	if !inst.RewardGranted || inst.ExitAt.IsZero() {
		t.Fatal("the tick did not close the room")
	}
	if leader.Char.Exp != paid || w.shuttingDown {
		t.Fatalf("experience before=%d paid=%d now=%d", before, paid, leader.Char.Exp)
	}
}
