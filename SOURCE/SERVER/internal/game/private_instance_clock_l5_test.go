package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestL5PrivateWaterEntryStartsOnInstallation(t *testing.T) {
	w, leader, member, _, _, backend, queue, rule, release := criticalInstanceEntryFixture(t, "private", "commit")
	clock := w.clock.(*fakeClock)
	if !w.admitCriticalInstanceTicket(leader, 0, rule, "entry-ticket") {
		t.Fatal("entry was refused")
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	pending := proposal.instances.Instances[0]
	if pending.PrivateClock.OperationID == "" || pending.PrivateClock.Seconds <= 0 ||
		!pending.PrivateClock.StartedAt.IsZero() || !pending.CombatDeadline.IsZero() {
		t.Fatal("entry proposal already counted down")
	}
	clock.Advance(time.Duration(pending.PrivateClock.Seconds+1) * time.Second)
	settleCriticalCelestialWrite(t, w, queue, release)
	inst := w.itemInstances[pending.RuntimeID]
	if inst == nil || !inst.PrivateClock.StartedAt.Equal(clock.Now()) || inst.PrivateClock.OperationID != pending.PrivateClock.OperationID ||
		!instanceCombatDeadline(inst).Equal(clock.Now().Add(time.Duration(pending.PrivateClock.Seconds)*time.Second)) ||
		leader.Char.Inv[0].Index != 0 || !itemInstanceHasMember(inst, leader.ID) || !itemInstanceHasMember(inst, member.ID) {
		t.Fatal("ticket delivery shortened the private combat window")
	}
}

func TestL5PrivateWaterGraceStartsAfterRewardDelivery(t *testing.T) {
	w, _, _, inst, backend, queue, release := criticalWaterItemRewardFixture(t)
	clock := w.clock.(*fakeClock)
	w.completeItemInstance(inst, clock.Now())
	proposal := awaitCriticalWrite(t, backend.entered)
	pending := proposal.instances.Instances[0]
	if !pending.RewardGranted || !pending.ExitAt.IsZero() || !pending.PrivateClock.Exit ||
		pending.PrivateClock.OperationID == "" || pending.PrivateClock.Seconds != 10 || !pending.PrivateClock.StartedAt.IsZero() {
		t.Fatal("earned Water reward lacks its pending exit activation")
	}
	clock.Advance(15 * time.Second)
	settleCriticalCelestialWrite(t, w, queue, release)
	if !inst.ExitAt.Equal(clock.Now().Add(10*time.Second)) || inst.PrivateClock.OperationID != pending.PrivateClock.OperationID {
		t.Fatal("reward persistence consumed exit grace")
	}
}

func TestL5PrivateMagicMovesActivateNineStages(t *testing.T) {
	for _, family := range []string{"normal", "mystic", "arcane"} {
		t.Run(family, func(t *testing.T) {
			w, leader, member, inst, backend, queue, release := criticalWaterItemRewardFixture(t)
			clock := w.clock.(*fakeClock)
			base := instanceStages(&inst.Config)[0]
			inst.Config.ID = "magic-chamber-" + family
			inst.Config.Stages = make([]model.VolatileInstanceStage, 4)
			for i := range inst.Config.Stages {
				stage := base
				offset := uint16(i * 36)
				stage.X += offset
				stage.SpawnX += offset
				if stage.AreaX != 0 {
					stage.AreaX += offset
				}
				stage.DurationSeconds = 180 + i
				inst.Config.Stages[i] = stage
			}
			operationIDs := make(map[string]bool)
			for i := 1; i < 4; i++ {
				for id := range inst.MobIDs {
					w.removeMobInstance(w.mobsByID[id])
				}
				inst.MobIDs = make(map[uint16]struct{})
				inst.Remaining = 0
				if ok, _ := w.spawnItemInstanceStage(inst, i, clock.Now(), true, true); !ok {
					t.Fatalf("stage %d move was refused", i+1)
				}
				proposal := awaitCriticalWrite(t, backend.entered)
				pending := proposal.instances.Instances[0]
				token := pending.PrivateClock.OperationID
				if pending.CurrentStage != i || token == "" || operationIDs[token] || !pending.PrivateClock.StartedAt.IsZero() ||
					!pending.CombatDeadline.IsZero() || inst.CurrentStage != i-1 {
					t.Fatalf("stage %d proposed a premature or duplicate activation", i+1)
				}
				operationIDs[token] = true
				clock.Advance(5 * time.Minute)
				release()
				awaitReadyCriticalResults(t, queue, 1)
				w.processCriticalCompletions(1)
				expected := clock.Now().Add(time.Duration(inst.Config.Stages[i].DurationSeconds) * time.Second)
				if inst.CurrentStage != i || inst.PrivateClock.OperationID != token || !inst.CombatDeadline.Equal(expected) ||
					!itemInstanceHasMember(inst, leader.ID) || !itemInstanceHasMember(inst, member.ID) {
					t.Fatalf("stage %d did not start both members on the full timer", i+1)
				}
			}
		})
	}
}

func TestL5PrivateRestorePendingAndConfirmedActivation(t *testing.T) {
	cfg := *instanceTestRule().Instance
	baseline := time.Unix(2_000_000_000, 0)
	for _, confirmed := range []bool{false, true} {
		saved := model.InstanceRuntimeState{RuntimeID: cfg.ID, ConfigID: cfg.ID,
			MemberCharacterUIDs: []string{"11111111111141118111111111111111"},
			PrivateClock:        model.PrivateInstanceClock{OperationID: "restored-phase", Seconds: 45}}
		expected := baseline.Add(45 * time.Second)
		if confirmed {
			saved.PrivateClock.StartedAt = baseline.Add(-10 * time.Second)
			expected = baseline.Add(35 * time.Second)
			saved.CombatDeadline = expected
		}
		snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{saved}}
		w, clock := coverageRestoreWorld(snapshot, cfg)
		if err := w.restoreInstanceState(); err != nil {
			t.Fatal(err)
		}
		inst := w.itemInstances[cfg.ID]
		if inst == nil || inst.PrivateClock.OperationID != "restored-phase" || !inst.CombatDeadline.Equal(expected) {
			t.Fatalf("confirmed=%v gave the recovered phase a different deadline", confirmed)
		}
		clock.Advance(5 * time.Second)
		w.startPrivateClock(inst, clock.Now())
		if !inst.CombatDeadline.Equal(expected) {
			t.Fatal("activation extended the saved deadline")
		}
	}
}
