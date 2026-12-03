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
			inst := w.itemInstances["cube"]
			if inst == nil || inst.Remaining != 1 || !instanceCombatDeadline(inst).IsZero() {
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
