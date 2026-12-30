package game

import (
	"slices"
	"testing"
	"time"
)

func hellGateDefense759(t *testing.T) (*World, *ItemInstance, *fakeClock, *Mob) {
	t.Helper()
	w, inst, clock := hellGateTestRoom(t)
	inst.Config.HellGate.Version = 3
	if !w.spawnHellGateFinal(inst, clock.Now()) {
		t.Fatal("historical defense spawn failed")
	}
	for id := range inst.NPCIDs {
		return w, inst, clock, w.mobsByID[id]
	}
	t.Fatal("Dionys was not created")
	return nil, nil, nil, nil
}

func TestHellGateHistoricalAttackersMarchWithoutNearbyPlayers(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	distances := w.hellGateRoute(inst, guardian)
	var attacker *Mob
	for id := range inst.MobIDs {
		mob := w.mobsByID[id]
		if _, found := distances[[2]uint16{mob.X, mob.Y}]; !found {
			t.Fatalf("historical spawn %s at %d,%d cannot march to Dionys", mob.Def.Name, mob.X, mob.Y)
		}
		if !mob.Awake || w.hellGateMarchTarget(mob) != guardian {
			t.Fatalf("distant attacker %d is asleep or lacks its event objective", id)
		}
		if attacker == nil || chebyshev(mob.X, mob.Y, guardian.X, guardian.Y) >
			chebyshev(attacker.X, attacker.Y, guardian.X, guardian.Y) {
			attacker = mob
		}
	}
	if chebyshev(attacker.X, attacker.Y, guardian.X, guardian.Y) <= mobActivationRange {
		t.Fatal("fixture does not exercise long-range acquisition")
	}
	// Isolate a complete route from group congestion. Every production spawn's
	// static route was checked above; dynamic occupancy is tested separately.
	for id := range inst.MobIDs {
		if id != attacker.ID {
			w.removeMobInstance(w.mobsByID[id])
			delete(inst.MobIDs, id)
		}
	}
	beforeHP := guardian.HP
	for step := 0; step < 1200 && guardian.HP == beforeHP; step++ {
		oldX, oldY := attacker.X, attacker.Y
		clock.Advance(250 * time.Millisecond)
		w.tickMobCombat(clock.Now(), 0, 1, true)
		w.tickActiveMobActions(clock.Now())
		if chebyshev(oldX, oldY, attacker.X, attacker.Y) > 1 ||
			!w.terrain.Walkable(attacker.X, attacker.Y) ||
			!w.terrain.RouteHeightCompatible(oldX, oldY, attacker.X, attacker.Y) ||
			attacker.InstanceID != inst.RuntimeID {
			t.Fatal("march crossed a blocked edge, skipped tiles, or escaped its runtime")
		}
	}
	if guardian.HP >= beforeHP || inst.HellGateDionysHP != guardian.HP || attacker.TargetID != guardian.ID {
		t.Fatalf("distant attacker never reached and damaged Dionys: at=%d,%d target=%d,%d HP=%d",
			attacker.X, attacker.Y, guardian.X, guardian.Y, guardian.HP)
	}
}

func TestHellGateHistoricalReplacementPreservesSurvivorsAndDeadline(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	ids := hellGatePopulationIDs(inst)
	previous := make(map[uint16]bool, len(ids))
	for _, id := range ids {
		previous[id] = true
	}
	survivor := w.mobsByID[ids[1]]
	survivor.HP--
	guardian.HP--
	inst.HellGateDionysHP = guardian.HP
	survivorHP, guardianHP, deadline := survivor.HP, guardian.HP, inst.HardDeadline
	spawn := inst.HellGateDefenseSpawns[ids[0]]
	killHellGateTestMob(t, w, inst, ids[0])
	if inst.Remaining != 251 || len(inst.HellGateReplacements) != 1 {
		t.Fatal("a single casualty did not schedule its own generator")
	}
	w.tickHellGate(inst, clock.Now())
	if inst.Remaining != 252 || len(inst.HellGateReplacements) != 0 ||
		w.mobsByID[survivor.ID] != survivor || survivor.HP != survivorHP || guardian.HP != guardianHP ||
		!inst.HardDeadline.Equal(deadline) || len(inst.HellGateDefenseSpawns) != 252 {
		t.Fatal("replacement reset survivors, protector, population, or the absolute deadline")
	}
	found := false
	for id, replacement := range inst.HellGateDefenseSpawns {
		if !previous[id] && replacement == spawn && w.mobsByID[id].HP == w.mobsByID[id].Def.Score.MaxHP {
			found = true
		}
	}
	if !found {
		t.Fatal("replacement lost its original generator and NPC")
	}
	killHellGateTestMob(t, w, inst, survivor.ID)
	clock.Advance(deadline.Sub(clock.Now()))
	w.tickHellGate(inst, clock.Now())
	settleWrites(w)
	if inst.Remaining != 251 {
		t.Fatal("deadline spawned another attacker")
	}
}

func TestHellGateReplacementsWakeAtNearAndFarAnchors(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	var near, far uint16
	for _, id := range hellGatePopulationIDs(inst) {
		mob := w.mobsByID[id]
		if chebyshev(mob.X, mob.Y, guardian.X, guardian.Y) <= mobActivationRange {
			near = id
			continue
		}
		nearPlayer := false
		for _, p := range w.playersByID {
			nearPlayer = nearPlayer || chebyshev(mob.X, mob.Y, p.X, p.Y) <= mobActivationRange
		}
		if !nearPlayer {
			far = id
		}
	}
	if near == 0 || far == 0 {
		t.Fatal("defense fixture has no near or far casualty")
	}
	anchors := []uint16{near, far}
	for _, id := range anchors {
		killHellGateTestMob(t, w, inst, id)
	}
	if len(inst.HellGateReplacements) != len(anchors) {
		t.Fatal("casualties did not queue their replacements")
	}
	before := hellGatePopulationIDs(inst)
	w.tickHellGate(inst, clock.Now())
	count := 0
	for _, id := range hellGatePopulationIDs(inst) {
		if slices.Contains(before, id) {
			continue
		}
		count++
		mob := w.mobsByID[id]
		if !mob.Awake || w.activeMobs[id] != mob || w.hellGateMarchTarget(mob) != guardian {
			t.Errorf("replacement at %d,%d cannot march immediately", mob.X, mob.Y)
		}
	}
	if count != len(anchors) || len(inst.HellGateReplacements) != 0 {
		t.Fatal("defense tick did not install exactly one replacement per casualty")
	}
}

func TestHellGateHistoricalMarchWaitsForOccupiedRoute(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	attacker := w.mobsByID[hellGatePopulationIDs(inst)[0]]
	for id := range inst.MobIDs {
		if id != attacker.ID {
			w.removeMobInstance(w.mobsByID[id])
			delete(inst.MobIDs, id)
		}
	}
	distances := w.hellGateRoute(inst, guardian)
	current := [2]uint16{attacker.X, attacker.Y}
	var blockers []*Mob
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			tile := [2]uint16{uint16(int(attacker.X) + dx), uint16(int(attacker.Y) + dy)}
			if _, ok := distances[tile]; ok && tile != current {
				blocker := &Mob{ID: uint16(5000 + len(blockers)), X: tile[0], Y: tile[1], HP: 1, Def: attacker.Def, InstanceID: inst.RuntimeID}
				w.registerMobSpatial(blocker)
				blockers = append(blockers, blocker)
			}
		}
	}
	if len(blockers) == 0 {
		t.Fatal("fixture lacks a descending route")
	}
	w.marchHellGateAttacker(attacker, guardian, clock.Now())
	if current != [2]uint16{attacker.X, attacker.Y} || !attacker.NextMove.After(clock.Now()) {
		t.Fatal("attacker crossed occupied tiles or failed to pace its retry")
	}
	for _, blocker := range blockers {
		w.removeMobInstance(blocker)
	}
	clock.Advance(time.Second)
	w.marchHellGateAttacker(attacker, guardian, clock.Now())
	if current == [2]uint16{attacker.X, attacker.Y} {
		t.Fatal("attacker failed to resume after congestion cleared")
	}
}

func TestHellGateHistoricalMarchObjectiveBoundaries(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	attacker := w.mobsByID[hellGatePopulationIDs(inst)[0]]
	cases := []struct {
		name   string
		change func() func()
	}{
		{"old version", func() func() { inst.Config.HellGate.Version = 2; return func() { inst.Config.HellGate.Version = 3 } }},
		{"wrong phase", func() func() { inst.State = "lich_puzzle"; return func() { inst.State = "protection" } }},
		{"summon", func() func() { attacker.SummonerID = 1; return func() { attacker.SummonerID = 0 } }},
		{"unowned", func() func() {
			delete(inst.MobIDs, attacker.ID)
			return func() { inst.MobIDs[attacker.ID] = struct{}{} }
		}},
		{"other runtime", func() func() { guardian.InstanceID = "other"; return func() { guardian.InstanceID = inst.RuntimeID } }},
		{"dead protector", func() func() { hp := guardian.HP; guardian.HP = 0; return func() { guardian.HP = hp } }},
		{"deadline", func() func() {
			deadline := inst.HardDeadline
			inst.HardDeadline = clock.Now()
			return func() { inst.HardDeadline = deadline }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			restore := tc.change()
			defer restore()
			if w.hellGateMarchTarget(attacker) != nil {
				t.Fatal("invalid actor acquired the Hell Gate objective")
			}
		})
	}
}

// Attackers used to stand in a line behind the first one that reached Dionys.
// They never stepped aside, and they ignored the members beside them.
func TestHellGateHistoricalAttackersStayBusyAroundDionys(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	member := w.playersByID[inst.MemberIDs[0]]
	member.X, member.Y = guardian.X+3, guardian.Y
	w.updatePlayerSpatial(member)
	distances := w.hellGateRoute(inst, guardian)
	attackers := func(x, y uint16, targetID uint16) (count int) {
		for id := range inst.MobIDs {
			if mob := w.mobsByID[id]; mob.TargetID == targetID && chebyshev(mob.X, mob.Y, x, y) <= mobAttackRange {
				count++
			}
		}
		return count
	}
	filledAt, foughtAt := 0, 0
	resting := map[uint16][2]uint16{}
	for tick := 1; tick <= 4*40; tick++ {
		if tick == 4*30 {
			for id := range inst.MobIDs {
				resting[id] = [2]uint16{w.mobsByID[id].X, w.mobsByID[id].Y}
			}
		}
		clock.Advance(250 * time.Millisecond)
		guardian.HP = guardian.Def.Score.MaxHP
		setPlayerCurHP(member.Char, playerMaxHP(member.Char))
		w.tickMobCombat(clock.Now(), 0, 1, true)
		w.tickActiveMobActions(clock.Now())
		if filledAt == 0 && attackers(guardian.X, guardian.Y, guardian.ID) == 8 {
			filledAt = tick
		}
		if foughtAt == 0 && attackers(member.X, member.Y, member.ID) >= 4 {
			foughtAt = tick
		}
		for id := range inst.MobIDs {
			mob := w.mobsByID[id]
			if _, found := distances[[2]uint16{mob.X, mob.Y}]; !found {
				t.Fatalf("attacker %d left the route area at %d,%d", id, mob.X, mob.Y)
			}
			if mob.NextAttack.After(clock.Now()) || resting[id] != [2]uint16{mob.X, mob.Y} {
				delete(resting, id)
			}
		}
	}
	t.Logf("Dionys surrounded after %d ticks, member fought after %d ticks, still for ten seconds %d", filledAt, foughtAt, len(resting))
	if len(resting) > len(inst.MobIDs)/4 {
		t.Fatalf("%d of %d attackers stood still for ten seconds", len(resting), len(inst.MobIDs))
	}
	if filledAt == 0 || foughtAt == 0 {
		t.Fatal("blocked attackers waited instead of surrounding Dionys and fighting the member beside him")
	}
	if member.Char == nil || member.LastAttackerID == 0 {
		t.Fatal("no attacker hit the member beside Dionys")
	}
}

func TestHellGateHistoricalAttackerReturnsToDionys(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	attacker := w.mobsByID[hellGatePopulationIDs(inst)[0]]
	member := w.playersByID[inst.MemberIDs[0]]
	attacker.TargetID = member.ID
	for tile := range w.hellGateRoute(inst, guardian) {
		if chebyshev(tile[0], tile[1], attacker.X, attacker.Y) == 1 && w.combatLineOfSight(attacker.X, attacker.Y, tile[0], tile[1]) {
			member.X, member.Y = tile[0], tile[1]
			break
		}
	}
	w.updatePlayerSpatial(member)
	w.tickHellGateAttacker(attacker, guardian, clock.Now(), false)
	if attacker.TargetID != member.ID {
		t.Fatal("attacker left a member in its reach")
	}
	setPlayerCurHP(member.Char, 0)
	clock.Advance(2 * time.Second)
	w.tickHellGateAttacker(attacker, guardian, clock.Now(), false)
	if attacker.TargetID != guardian.ID {
		t.Fatal("attacker did not return to Dionys after the member died")
	}
}

// An attacker can reach the front while it chases a member. It must then attack
// Dionys, not the member or nothing.
func TestHellGateHistoricalAttackerAtTheFrontHitsDionys(t *testing.T) {
	w, inst, clock, guardian := hellGateDefense759(t)
	attacker := w.mobsByID[hellGatePopulationIDs(inst)[0]]
	member := w.playersByID[inst.MemberIDs[0]]
	oldX, oldY, placed := attacker.X, attacker.Y, false
	for tile, distance := range w.hellGateRoute(inst, guardian) {
		if distance == 1 && w.combatLineOfSight(tile[0], tile[1], guardian.X, guardian.Y) &&
			!w.positionOccupiedInGameplaySpace(tile[0], tile[1], attacker.InstanceID, attacker, nil, nil) {
			attacker.X, attacker.Y, placed = tile[0], tile[1], true
			break
		}
	}
	if !placed {
		t.Fatal("fixture lacks a free tile beside Dionys")
	}
	w.moveMobSpatial(attacker, oldX, oldY)
	attacker.TargetID, attacker.NextMove, attacker.NextAttack = member.ID, clock.Now(), clock.Now()
	w.tickActiveMobActions(clock.Now())
	if attacker.TargetID != guardian.ID || !attacker.NextAttack.After(clock.Now()) {
		t.Fatalf("attacker beside Dionys kept target %d and did not attack him", attacker.TargetID)
	}
}
