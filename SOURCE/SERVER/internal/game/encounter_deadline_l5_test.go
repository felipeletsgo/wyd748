package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestL5CutoffWaterExitOwnsDeadline(t *testing.T) {
	w, leader, _, inst, backend, queue, release := criticalWaterItemRewardFixture(t)
	clock := w.clock.(*fakeClock)
	cutoff := clock.Now().Add(time.Second)
	inst.CombatDeadline = cutoff
	inst.HardDeadline = cutoff
	w.completeItemInstance(inst, clock.Now())
	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.instances.Instances) != 1 || !proposal.instances.Instances[0].CombatDeadline.IsZero() {
		t.Fatal("completion retained the combat clock in its durable proposal")
	}
	settleCriticalCelestialWrite(t, w, queue, release)
	clock.Advance(2 * time.Second)
	w.tickItemInstances(clock.Now())
	if !waterExitPhase(inst) || w.itemInstances[inst.RuntimeID] != inst ||
		leader.Char.Inv[0].Index != inst.Config.RewardItem || len(queue.pending) != 0 {
		t.Fatal("the old deadline ended completed Water grace")
	}
	clock.Advance(8 * time.Second)
	w.tickItemInstances(clock.Now())
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	w.tickItemInstances(clock.Now())
	if w.itemInstances[inst.RuntimeID] != nil || len(queue.pending) != 0 {
		t.Fatal("exit was missing or repeated")
	}
}

func TestL5CutoffWaterAcceptedKillPersistsClear(t *testing.T) {
	w, leader, _, inst, backend, queue, release := criticalWaterItemRewardFixture(t)
	clock := w.clock.(*fakeClock)
	var mob *Mob
	for id := range inst.MobIDs {
		mob = w.mobsByID[id]
	}
	if mob == nil {
		t.Fatal("fixture has no Water mob")
	}
	hit := clock.Now()
	inst.CombatDeadline = hit.Add(time.Second)
	w.killMobStateAt(leader, mob, mob.HP, mob.HP, hit)
	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.instances.Instances) != 1 || !proposal.instances.Instances[0].ClearedAt.Equal(hit) {
		t.Fatal("final kill did not include the room clear")
	}
	clock.Advance(3 * time.Second)
	w.tickItemInstances(clock.Now())
	if w.mobsByID[mob.ID] != mob || inst.Remaining != 1 || len(queue.pending) != 1 {
		t.Fatal("expiry removed the retained room before the kill completed")
	}
	settleCriticalCelestialWrite(t, w, queue, release)
	reward := awaitCriticalWrite(t, backend.entered)
	if inst.Remaining != 0 || !inst.ClearedAt.Equal(hit) || !reward.instances.Instances[0].RewardGranted ||
		!reward.instances.Instances[0].ExitAt.IsZero() || reward.instances.Instances[0].PrivateClock.Seconds != 10 {
		t.Fatal("late acknowledgement lost the reward or charged persistence time to exit grace")
	}
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !inst.ClearedAt.IsZero() || !waterExitPhase(inst) || w.mobsByID[mob.ID] != nil ||
		leader.Char.Inv[0].Index != inst.Config.RewardItem || len(queue.pending) != 0 {
		t.Fatal("clear did not settle exactly once")
	}
}

func TestL5CutoffCrystalDirectAndPeriodicAdmission(t *testing.T) {
	w, clock, mob := crystalTestWorld(t)
	p := addZonePlayer(w, 1, mob.X+1, mob.Y, 1000)
	p.Char.UID = "cutoff-crystal"
	claimPlayers(w)
	w.indexPlayerCharacter(p)
	p.Char.Score.Attack, p.Char.Score.Accuracy = 1000, 1000
	applyScore(p.Char)
	w.rng = fixedRNG{value: 0}
	cutoff := clock.Now().Add(time.Second)
	w.corruptedCrystal.deadline = cutoff
	if !w.playerCanInteractWithMobAt(p, mob, cutoff.Add(-time.Nanosecond)) || w.playerCanInteractWithMobAt(p, mob, cutoff) {
		t.Fatal("direct target had an incorrect server-time boundary")
	}
	clock.Advance(time.Second)
	before := mob.HP
	w.onAttack(p.Session, physicalAttackPacket(1000, mob.ID, mob.X, mob.Y))
	settleWrites(w)
	tick, _ := bossIndirectHit(t, w, p, mob, "poison")
	tick()
	if mob.HP != before || mob.pendingDefeat || len(w.groundItems) != 0 {
		t.Fatal("expired physical or poison hit changed the crystal")
	}
}

func TestL5CutoffCrystalRetiredClaimDoesNotOwnNextWeek(t *testing.T) {
	w, clock, old := crystalTestWorld(t)
	event := w.corruptedCrystal
	oldStart := event.startsAt
	old.pendingDefeat, old.Dead = true, true
	clock.Advance(event.nextStart.Sub(clock.Now()))
	w.tickCorruptedCrystal(clock.Now())
	if event.retired[old] != oldStart || event.startsAt == oldStart ||
		len(event.live) != 1 || event.live[old.ID] != nil || w.mobsByID[old.ID] != old {
		t.Fatal("pending old actor occupied or lost the next claim")
	}
	var newActor *Mob
	for _, mob := range event.live {
		newActor = mob
	}
	w.removeMobInstance(old)
	w.onCrystalMobKilled(old, true, clock.Now())
	before := len(w.groundItems)
	w.onCrystalMobKilled(old, true, clock.Now())
	settleWrites(w)
	if event.phase != crystalLarge || event.live[newActor.ID] != newActor ||
		len(event.retired) != 0 || before != 20 || len(w.groundItems) != before {
		t.Fatal("old callback advanced the new claim or duplicated its powder")
	}
}

func TestL5CutoffTimedRoomTargetUsesRuntime(t *testing.T) {
	w, leader, _, inst, _, _, _ := criticalWaterItemRewardFixture(t)
	cutoff := w.now().Add(time.Second)
	inst.CombatDeadline = cutoff
	var mob *Mob
	for id := range inst.MobIDs {
		mob = w.mobsByID[id]
	}
	if mob == nil {
		t.Fatal("fixture has no Water mob")
	}
	if !w.playerCanInteractWithMobAt(leader, mob, cutoff.Add(-time.Nanosecond)) ||
		w.playerCanInteractWithMobAt(leader, mob, cutoff) ||
		w.planMobKillAt(leader, mob, 100, 100, cutoff) != nil {
		t.Fatal("Water combat and reward disagree at the cutoff")
	}
	inst.Config = model.VolatileInstance{ID: "magic-chamber-normal"}
	if !w.mobCombatOpenAt(mob, cutoff.Add(-time.Nanosecond)) || w.mobCombatOpenAt(mob, cutoff) {
		t.Fatal("Magic Chamber ignored the same cutoff")
	}
	delete(inst.MobIDs, mob.ID)
	if w.mobCombatOpenAt(mob, cutoff.Add(-time.Nanosecond)) {
		t.Fatal("untracked actor passed the room boundary")
	}
}
