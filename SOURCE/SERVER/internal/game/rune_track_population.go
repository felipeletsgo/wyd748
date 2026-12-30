package game

import (
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Generator labels of RuneTrack0.txt to RuneTrack6.txt. A name follows the
// leader of the generator.
const (
	runeLichKingFirst = 5662 // Room 0: one Lich King for each party.
	runeLichKingLast  = 5663

	runeValkyrie = 5798 // Room 2.
	runeShadow   = 5858 // Room 4.
	runeBalrog   = 5908 // Room 5.

	runeFreyja    = 5775 // Room 6.
	runeBunnyKing = 5776
)

// runeLabels is a closed range of generator labels.
type runeLabels struct{ first, last int }

func (r runeLabels) contains(label int) bool { return label >= r.first && label <= r.last }

func (r runeLabels) count() int { return r.last - r.first + 1 }

var (
	runeTowers           = runeLabels{5715, 5717} // Room 1: the Thor tower of each party.
	runeTowerInvaders    = runeLabels{5718, 5774} // Room 1: Hell Lords that march to the towers.
	runeValkyrieInvaders = runeLabels{5799, 5857} // Room 2: Hell Amon that march to the Valkyrie.
	runeMageBosses       = runeLabels{5957, 5964} // Room 3: only one is present at a time.
	runeSulrangs         = runeLabels{5981, 5984} // Room 3: a death calls a Mage Boss.
	runeTombGuards       = runeLabels{5863, 5907} // Room 4.
	runeTombSwitches     = runeLabels{5863, 5903} // Room 4: a death stops or starts the floor damage.
	runeShadowHosts      = runeLabels{5863, 5902} // Room 4: one of these hides the Shadow.
	runeCarbuncleRaiders = runeLabels{5777, 5783} // Room 6: Hell Zakum that take collected progress.
	runeCarbuncles       = runeLabels{5784, 5797} // Room 6: the kills that each party collects.
	runeTrialGuardians   = runeLabels{5985, 5988} // Room 6.
)

// runeMarcher reports a monster that walks to an objective without a nearby player.
func runeMarcher(label int) bool {
	return runeTowerInvaders.contains(label) || runeValkyrieInvaders.contains(label) || runeCarbuncleRaiders.contains(label)
}

func runeGeneratorRoom(id int) int {
	return model.RuneTrackGeneratorRoom(id)
}

// Reserve exact event spawn origins at admission, independently of decorative
// labels and template aliases. This is a boot check, never a tick scan.
func (w *World) generatorReservedForRuneTrack(g model.NPCGener) bool {
	if w.uxmal == nil || w.uxmal.Uxmal == nil {
		return false
	}
	start := g.Segments[0]
	for _, owned := range w.uxmal.Uxmal.Generators {
		point := owned.Segments[0]
		if start.X == point.X && start.Y == point.Y {
			return true
		}
	}
	return false
}

func (w *World) runeGeneratorCount(inst *ItemInstance, label int) int {
	count := 0
	for id, g := range inst.RuneTrack.Generators {
		if g != label {
			continue
		}
		if m := w.mobsByID[id]; m != nil && !m.Dead && m.HP > 0 {
			count++
		}
	}
	return count
}

// Keep each event template immutable. Only the tower's event-local role is
// changed: players cannot attack their own objective, but invaders can kill it.
func (w *World) spawnRuneGenerator(inst *ItemInstance, label int) bool {
	if inst == nil || inst.RuneTrack == nil || runeGeneratorRoom(label) != inst.UxmalRoom {
		return false
	}
	var selected *model.NPCGener
	for i := range inst.Config.Uxmal.Generators {
		g := &inst.Config.Uxmal.Generators[i]
		if g.Label == label {
			selected = g
			break
		}
	}
	if selected == nil || selected.MaxNumMob <= 0 {
		return false
	}
	g := *selected
	available := g.MaxNumMob - w.runeGeneratorCount(inst, label)
	if available <= 0 {
		return true
	}
	followers := g.MinGroup
	if g.MaxGroup > g.MinGroup {
		followers += w.intn(g.MaxGroup - g.MinGroup + 1)
	}
	count := min(available, 1+followers)
	created := make([]*Mob, 0, count)
	reserved := map[uint32]struct{}{}
	for n := 0; n < count; n++ {
		name := g.Leader
		if n > 0 && g.Follower != "" {
			name = g.Follower
		}
		def := w.npcDefByName(name)
		if def == nil || def.Score == nil || def.Score.MaxHP == 0 {
			break
		}
		if runeTowers.contains(label) {
			copy := *def
			copy.Tipo = model.TipoNPC
			def = &copy
		}
		start := g.Segments[0]
		var x, y uint16
		found := false
		for radius := 0; radius <= max(4, int(start.Range)); radius++ {
			x, y, found = findHellGatePosition(w, inst.RuntimeID, start.X, start.Y, radius, reserved)
			if found {
				break
			}
		}
		if !found {
			break
		}
		id := w.allocMobID()
		if id == 0 {
			break
		}
		mob := &Mob{ID: id, Def: def, X: x, Y: y, HP: def.Score.MaxHP, GenerIndex: -1, InstanceID: inst.RuntimeID,
			Segments: g.Segments, RouteType: g.RouteType}
		if len(created) > 0 {
			mob.LeaderID = created[0].ID
		}
		created = append(created, mob)
		reserved[uint32(x)<<16|uint32(y)] = struct{}{}
	}
	if len(created) != count {
		return false
	}
	for _, m := range created {
		w.appendMobInstance(m)
		inst.RuneTrack.Generators[m.ID] = label
		if m.Def.IsMonster() {
			inst.MobIDs[m.ID] = struct{}{}
		} else {
			inst.NPCIDs[m.ID] = struct{}{}
		}
		w.publishMobSpawn(m)
	}
	inst.Remaining = len(inst.MobIDs)
	return true
}

func (w *World) removeRuneGenerator(inst *ItemInstance, label int) {
	for id, g := range inst.RuneTrack.Generators {
		if g != label {
			continue
		}
		if m := w.mobsByID[id]; m != nil {
			w.publishMobRemoval(m)
			w.removeMobInstance(m)
		}
		delete(inst.RuneTrack.Generators, id)
		delete(inst.MobIDs, id)
		delete(inst.NPCIDs, id)
	}
	inst.Remaining = len(inst.MobIDs)
}

func (w *World) initializeRuneTrack(inst *ItemInstance, now time.Time) bool {
	rt := inst.RuneTrack
	ready := true
	spawn := func(id int) {
		if !w.spawnRuneGenerator(inst, id) {
			ready = false
		}
	}
	switch inst.UxmalRoom {
	case 0:
		spawn(runeLichKingFirst)
		spawn(runeLichKingLast)
	case 1:
		for i, g := range rt.Parties {
			if len(g.Members) > 0 {
				spawn(runeTowers.first + i)
			}
		}
	case 4:
		if rt.HiddenGenerator == 0 {
			rt.HiddenGenerator = runeShadowHosts.first + w.intn(runeShadowHosts.count())
		}
		for id := runeTombGuards.first; id <= runeTombGuards.last; id++ {
			spawn(id)
		}
	case 5:
		spawn(runeBalrog)
	case 6:
		spawn(runeFreyja)
		for id := runeTrialGuardians.first; id <= runeTrialGuardians.last; id++ {
			spawn(id)
		}
	}
	for _, g := range inst.Config.Uxmal.Generators {
		if runeGeneratorRoom(g.Label) == inst.UxmalRoom && g.MinuteGenerate > 0 {
			rt.NextGenerate[g.Label] = now // Event-only generators never enter the public map scheduler.
		}
	}
	return ready
}

func (w *World) tickRunePopulation(inst *ItemInstance, now time.Time, floorDue, portalsDue bool) {
	rt := inst.RuneTrack
	for _, g := range inst.Config.Uxmal.Generators {
		if due, ok := rt.NextGenerate[g.Label]; ok && !now.Before(due) {
			w.spawnRuneGenerator(inst, g.Label)
			rt.NextGenerate[g.Label], _ = advanceScheduledBoundary(due, now, time.Duration(g.MinuteGenerate)*npcGenerMinute)
		}
	}
	switch inst.UxmalRoom {
	case 0:
		for i, pending := range rt.LichSpawnRetry {
			if pending && w.spawnRuneGenerator(inst, runeLichKingFirst+i) {
				rt.LichSpawnRetry[i] = false
			}
		}
	case 1:
		for id := runeTowerInvaders.first; id <= runeTowerInvaders.last; id++ {
			w.spawnRuneGenerator(inst, id)
		}
	case 2:
		if !inst.BossSpawned && !now.Before(rt.Start.Add(5*time.Minute)) {
			if w.spawnRuneGenerator(inst, runeValkyrie) {
				inst.BossSpawned = true
			}
		}
		if !rt.ObjectiveWon {
			for id := runeValkyrieInvaders.first; id <= runeValkyrieInvaders.last; id++ {
				w.spawnRuneGenerator(inst, id)
			}
		}
		w.restrictRuneBossAccess(inst)
	case 4:
		if rt.ShadowSpawnParty != 0 {
			w.spawnRuneShadow(inst)
		}
		if floorDue && !rt.DangerPaused {
			w.runeTrackFloorDamage(inst)
		}
	case 5:
		if portalsDue {
			w.tickRunePortals(inst)
		}
	case 6:
		for id := runeCarbuncleRaiders.first; id <= runeCarbuncleRaiders.last; id++ {
			w.spawnRuneGenerator(inst, id)
		}
		for i, g := range rt.Parties {
			if rt.ObjectiveWon || i >= len(rt.Targets) || rt.Targets[i] <= 0 {
				continue
			}
			for _, p := range w.runeTrackMembers(inst, &g) {
				if p.Session != nil {
					p.Session.Send(wire.MessagePanel(w.trFor(p, fmtRuneProgress(rt.Collected[i], rt.Targets[i]))))
				}
			}
		}
	}
	// Objective marchers must remain active even with no nearby player. This
	// does not wake unrelated monsters or change the public-map AI.
	for id, label := range rt.Generators {
		m := w.mobsByID[id]
		if m != nil && !m.Dead && runeMarcher(label) {
			m.Awake = true
			w.activeMobs[id] = m
		}
	}
}

func (w *World) spawnRuneShadow(inst *ItemInstance) {
	if !w.spawnRuneGenerator(inst, runeShadow) {
		return
	}
	rt := inst.RuneTrack
	rt.Parties[rt.ShadowSpawnParty-1].Destination = [2]uint16{3351, 1335}
	rt.ShadowSpawnParty = 0
}

type runeTrackKill struct {
	room     *ItemInstance
	label    int
	party    int
	eligible bool
}

func (w *World) onRuneTrackKill(killer *Player, m *Mob, now time.Time) {
	kill := w.captureRuneTrackKill(killer, m, now)
	if kill.room != nil && w.criticalInstanceRuntimeReserved(kill.room.RuntimeID) {
		w.pendingRoomDeaths = append(w.pendingRoomDeaths, pendingRoomDeath{inst: kill.room, mob: m, at: now, rune: kill})
		return
	}
	w.applyRuneTrackKill(kill, m, now)
}

func (w *World) captureRuneTrackKill(killer *Player, m *Mob, at time.Time) runeTrackKill {
	if m == nil {
		return runeTrackKill{}
	}
	inst := w.instanceForMob(m)
	if inst == nil || inst.RuneTrack == nil {
		return runeTrackKill{}
	}
	label, ok := inst.RuneTrack.Generators[m.ID]
	if !ok {
		return runeTrackKill{}
	}
	return runeTrackKill{
		room: inst, label: label, party: w.runeTrackPartyFor(inst, killer),
		eligible: inst.State == "combat" && at.Before(inst.RuneTrack.Start.Add(runeTrackDuration)),
	}
}

func (w *World) applyRuneTrackKill(kill runeTrackKill, m *Mob, now time.Time) {
	inst := kill.room
	if inst == nil || w.itemInstances[inst.RuntimeID] != inst || inst.RuneTrack.Generators[m.ID] != kill.label {
		return
	}
	rt, label, index := inst.RuneTrack, kill.label, kill.party
	delete(rt.Generators, m.ID)
	delete(inst.MobIDs, m.ID)
	delete(inst.NPCIDs, m.ID)
	inst.Remaining = len(inst.MobIDs)
	if !kill.eligible {
		return
	}
	if runeTowers.contains(label) {
		i := label - runeTowers.first
		if i < len(rt.Parties) && w.runeGeneratorCount(inst, label) == 0 {
			rt.Parties[i].TowerLost = true
		}
		return
	}
	if index < 0 {
		return
	}
	group := &rt.Parties[index]
	combatOpen := now.Before(rt.Start.Add(runeTrackDuration))
	switch {
	case label == runeLichKingFirst || label == runeLichKingLast:
		if rt.ObjectiveWon {
			return
		}
		if index == label-runeLichKingFirst && w.intn(8) == 0 {
			rt.ObjectiveWon = true
			rt.LichSpawnRetry = [2]bool{}
			group.PendingReward = true
			w.removeRuneGenerator(inst, runeLichKingFirst)
			w.removeRuneGenerator(inst, runeLichKingLast)
		} else if combatOpen {
			w.removeRuneGenerator(inst, label)
			rt.LichSpawnRetry[label-runeLichKingFirst] = !w.spawnRuneGenerator(inst, label)
		}
	case label == runeValkyrie || label == runeBalrog || label == runeShadow:
		if !rt.ObjectiveWon {
			rt.ObjectiveWon = true
			group.PendingReward = true
		}
	case runeSulrangs.contains(label):
		if !combatOpen {
			return
		}
		active := false
		for id := runeMageBosses.first; id <= runeMageBosses.last; id++ {
			active = active || w.runeGeneratorCount(inst, id) > 0
		}
		if !active {
			w.spawnRuneGenerator(inst, runeMageBosses.first+w.intn(runeMageBosses.count()))
		}
	case runeMageBosses.contains(label):
		group.Score++
	case runeTombSwitches.contains(label):
		if w.runeGeneratorCount(inst, label) == 0 {
			if combatOpen && label == rt.HiddenGenerator {
				rt.ShadowSpawnParty = index + 1
				w.spawnRuneShadow(inst)
			}
			rt.DangerPaused = !rt.DangerPaused
		}
	case runeCarbuncles.contains(label):
		if rt.Targets[index] == 0 {
			return
		}
		rt.Collected[index] = min(rt.Targets[index], rt.Collected[index]+1)
		if combatOpen && rt.Collected[index] == rt.Targets[index] && rt.Targets[0] != 0 && rt.Targets[1] != 0 && rt.Targets[2] != 0 {
			w.spawnRuneGenerator(inst, runeBunnyKing)
		}
	case label == runeBunnyKing:
		if w.runeGeneratorCount(inst, runeBunnyKing) == 0 && rt.Targets[0] != 0 && rt.Targets[1] != 0 && rt.Targets[2] != 0 {
			group.Gold = uint32(500_000 * (2 * (rt.Collected[0] + rt.Collected[1] + rt.Collected[2] + rt.Targets[index]) / 3))
			group.PendingReward = true
			rt.Targets = [3]int{}
			rt.ObjectiveWon = true
		}
	}
}

// Objective AI bypasses only the ordinary home leash. All movement still uses
// the server's terrain, collision and visibility machinery.
func (w *World) tickRuneMarch(m *Mob, now time.Time, allowMovement bool) bool {
	inst := w.instanceForMob(m)
	if inst == nil || inst.RuneTrack == nil {
		return false
	}
	label := inst.RuneTrack.Generators[m.ID]
	if !runeMarcher(label) {
		return false
	}
	if !w.runeTrackCombatActor(m, now) {
		return true
	}
	var target *Mob
	var x, y uint16
	if inst.UxmalRoom == 1 {
		best := int(^uint(0) >> 1)
		for id, g := range inst.RuneTrack.Generators {
			if !runeTowers.contains(g) {
				continue
			}
			n := w.mobsByID[id]
			if n != nil && !n.Dead && n.HP > 0 {
				d := chebyshev(m.X, m.Y, n.X, n.Y)
				if d < best || d == best && (target == nil || n.ID < target.ID) {
					target = n
					best = d
				}
			}
		}
		if target == nil {
			return false
		}
		x, y = target.X, target.Y
		m.TargetID = target.ID
		if chebyshev(m.X, m.Y, x, y) <= mobAttackRange {
			if !now.Before(m.NextAttack) && w.combatLineOfSight(m.X, m.Y, x, y) {
				m.NextAttack = now.Add(mobAttackInterval)
				if !w.runeTrackCastAtTower(m, target, now) {
					w.mobAttackNightmareProtector(m, target, now)
				}
			}
			return true
		}
	} else if inst.UxmalRoom == 2 {
		x, y = 3391, 1438
		for id, g := range inst.RuneTrack.Generators {
			if g == runeValkyrie {
				target = w.mobsByID[id]
				break
			}
		}
		if target != nil && runeInside(m.X, m.Y, [4]uint16{3382, 1426, 3394, 1466}) {
			target.HP = min(uint32(1_280_000), target.HP+2000)
			if target.HP > target.Def.Score.MaxHP {
				def, score := *target.Def, *target.Def.Score
				score.MaxHP = target.HP
				def.Score = &score
				target.Def = &def
			}
			w.sendToMobView(target, func() []byte {
				return wire.MobHpMp(target.ID, target.HP, max(target.HP, target.Def.Score.MaxHP), 0, target.Def.Score.MaxMP)
			})
			w.removeRuneGeneratorMob(inst, m)
			return true
		}
	} else {
		x, y = 3425, 1507
		if m.X >= 3422 {
			for i := range inst.RuneTrack.Collected {
				inst.RuneTrack.Collected[i] = max(0, inst.RuneTrack.Collected[i]-1)
			}
			w.removeRuneGeneratorMob(inst, m)
			return true
		}
	}
	if allowMovement && !now.Before(m.NextMove) {
		w.moveMobToward(m, x, y, 0, now)
	}
	return true
}

func (w *World) removeRuneGeneratorMob(inst *ItemInstance, m *Mob) {
	w.publishMobRemoval(m)
	w.removeMobInstance(m)
	delete(inst.RuneTrack.Generators, m.ID)
	delete(inst.MobIDs, m.ID)
	delete(inst.NPCIDs, m.ID)
	inst.Remaining = len(inst.MobIDs)
}

func runeInside(x, y uint16, r [4]uint16) bool {
	return x >= r[0] && y >= r[1] && x <= r[2] && y <= r[3]
}

func (w *World) restrictRuneBossAccess(inst *ItemInstance) {
	if w.runeGeneratorCount(inst, runeValkyrie) == 0 {
		return
	}
	area := [4]uint16{3384, 1428, 3392, 1464}
	for id, g := range inst.RuneTrack.Generators {
		m := w.mobsByID[id]
		if g != runeValkyrie || m == nil || m.Dead || w.criticalGuildMobReserved(m) || runeInside(m.X, m.Y, area) {
			continue
		}
		x, y, ok := w.searchLanding(3389, 1437, 27, func(x, y uint16) bool {
			return runeInside(x, y, area) && !w.positionOccupiedInGameplaySpace(x, y, inst.RuntimeID, m, nil, nil)
		})
		if !ok {
			continue
		}
		oldX, oldY := m.X, m.Y
		w.publishMobRemoval(m)
		m.X, m.Y = x, y
		w.moveMobSpatial(m, oldX, oldY)
		w.publishRegisteredMobSpawn(m)
	}
	rt := inst.RuneTrack
	type intruder struct {
		p     *Player
		group int
	}
	var candidates []intruder
	for i := range rt.Parties {
		group := &rt.Parties[i]
		for _, p := range w.runeTrackMembers(inst, group) {
			if runeTrackRef(p) != group.Leader && runeInside(p.X, p.Y, [4]uint16{3382, 1426, 3394, 1466}) {
				candidates = append(candidates, intruder{p, i})
			}
		}
	}
	start := rt.nextIntruder
	for offset := range candidates {
		i := (start + offset) % len(candidates)
		c := candidates[i]
		if w.criticalPlayerReserved(c.p) {
			continue
		}
		pos := w.uxmal.Uxmal.RoomPositions[2][c.group]
		inst.RuneTrack.nextIntruder = (i + 1) % len(candidates)
		if w.moveRuneIntruder(inst, c.p, pos.X, pos.Y) {
			return
		}
	}
}

func (w *World) moveRuneIntruder(inst *ItemInstance, p *Player, x, y uint16) bool {
	positions, ok := w.planInstancePositionsIgnoringForInstance([]*Player{p}, x, y, map[*Player]struct{}{p: {}}, inst.RuntimeID)
	if !ok {
		return false
	}
	return w.runeTrackMutation(inst, []*Player{p}, "Rune Track boss boundary", false, func() {
		p.X, p.Y = positions[0][0], positions[0][1]
		p.Char.X, p.Char.Y = p.X, p.Y
	}, nil)
}
