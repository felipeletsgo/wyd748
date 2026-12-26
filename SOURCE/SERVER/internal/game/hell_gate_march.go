package game

import "time"

// Defense attackers have an event objective, not an ordinary home leash.
// Membership in MobIDs prevents summons or unrelated actors sharing the map
// from acquiring Dionys. Nightmare and restored version-2 events keep their AI.
func (w *World) hellGateMarchTarget(m *Mob) *Mob {
	inst := w.instanceForMob(m)
	cfg, ok := hellGateInstance(inst)
	if !ok || cfg.Version != 3 || inst.State != "protection" ||
		!w.now().Before(inst.HardDeadline) || m == nil || m.Dead || m.HP == 0 ||
		m.SummonerID != 0 || m.Def == nil || !m.Def.IsMonster() {
		return nil
	}
	if _, owned := inst.MobIDs[m.ID]; !owned {
		return nil
	}
	return w.nightmareProtectorTarget(m, 65535)
}

// A single reverse breadth-first search per protector tile avoids a search
// per attacker per tick. Dynamic occupancy is checked at movement time, so a
// blocked group waits instead of walking through another actor or a wall.
func (w *World) hellGateRoute(inst *ItemInstance, guardian *Mob) map[[2]uint16]uint16 {
	target := [2]uint16{guardian.X, guardian.Y}
	if inst.HellGateRouteDistances != nil && inst.HellGateRouteTarget == target {
		return inst.HellGateRouteDistances
	}
	distances := map[[2]uint16]uint16{target: 0}
	queue := [][2]uint16{target}
	areaX, areaY, radius, ok := instanceMobArea(inst, guardian)
	// Bound both memory and CPU even if an invalid configuration reaches here.
	if !ok || radius <= 0 || radius > 256 {
		return nil
	}
	for cursor := 0; cursor < len(queue); cursor++ {
		from := queue[cursor]
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny := int(from[0])+dx, int(from[1])+dy
				if nx <= 0 || ny <= 0 || nx > 65535 || ny > 65535 {
					continue
				}
				to := [2]uint16{uint16(nx), uint16(ny)}
				if _, seen := distances[to]; seen || chebyshev(to[0], to[1], areaX, areaY) > radius ||
					!w.terrain.Walkable(to[0], to[1]) ||
					!w.terrain.RouteHeightCompatible(to[0], to[1], from[0], from[1]) {
					continue
				}
				if dx != 0 && dy != 0 && !w.terrain.Walkable(to[0], from[1]) && !w.terrain.Walkable(from[0], to[1]) {
					continue
				}
				distances[to] = distances[from] + 1
				queue = append(queue, to)
			}
		}
	}
	inst.HellGateRouteTarget, inst.HellGateRouteDistances = target, distances
	return distances
}

const (
	// hellGateProwlChance is the inverse chance that a blocked attacker prowls
	// on one movement retry.
	hellGateProwlChance = 3
	// Beyond the front, an attacker enters only tiles with few neighbours. A
	// packed crowd has no free tiles, so its attackers could not move.
	hellGateFrontRange    = 3
	hellGateMaxNeighbours = 3
)

// tickHellGateAttacker keeps an attacker of Dionys busy. Dionys stays the first
// objective. An attacker with no free way to him fights a member in its normal
// view, as GetEnemyFromView does, instead of waiting behind the crowd. Without
// a member in view it prowls, so the crowd spreads and does not stand still.
func (w *World) tickHellGateAttacker(m, guardian *Mob, now time.Time, attack bool) {
	if chebyshev(m.X, m.Y, guardian.X, guardian.Y) <= mobAttackRange {
		m.TargetID = guardian.ID
		return
	}
	target := w.playerByID(m.TargetID)
	if w.criticalPlayerReserved(target) {
		return
	}
	if !w.mobCanTargetPlayerAt(m, target, now) || chebyshev(m.X, m.Y, target.X, target.Y) > mobRetentionRange {
		m.TargetID = guardian.ID
		if w.marchHellGateAttacker(m, guardian, now) {
			return
		}
		target = w.nearestInstanceMember(m)
		if !w.mobCanTargetPlayerAt(m, target, now) || chebyshev(m.X, m.Y, target.X, target.Y) > mobAggroRange {
			w.prowlHellGateAttacker(m, guardian, now)
			return
		}
		m.TargetID = target.ID
	}
	if chebyshev(m.X, m.Y, target.X, target.Y) <= mobAttackRange && w.combatLineOfSight(m.X, m.Y, target.X, target.Y) {
		if attack {
			m.NextAttack = now.Add(mobAttackInterval)
			if !w.hellGateCastAtPlayer(m, target, now) {
				w.mobAttackPlayer(m, target, now)
			}
		}
		return
	}
	if w.moveMobToward(m, target.X, target.Y, mobAttackRange, now) == 0 {
		m.TargetID = guardian.ID
	}
}

// marchHellGateAttacker moves one tile along the route to the protector. When
// other actors hold every closer tile, it steps aside to a tile with a free way
// ahead. It reports a step.
func (w *World) marchHellGateAttacker(m, guardian *Mob, now time.Time) bool {
	if chebyshev(m.X, m.Y, guardian.X, guardian.Y) <= mobAttackRange {
		return false
	}
	distances := w.hellGateRoute(w.instanceForMob(m), guardian)
	current := [2]uint16{m.X, m.Y}
	if _, reachable := distances[current]; !reachable {
		return false
	}
	next, found := w.hellGateStep(m, distances, current)
	if !found {
		next = w.hellGateSidestep(m, distances, current)
	}
	return w.stepHellGateAttacker(m, next, now)
}

// prowlHellGateAttacker sometimes takes a random free adjacent tile, at most
// one step farther from the protector.
func (w *World) prowlHellGateAttacker(m, guardian *Mob, now time.Time) {
	distances := w.hellGateRoute(w.instanceForMob(m), guardian)
	current := [2]uint16{m.X, m.Y}
	if _, reachable := distances[current]; !reachable || w.intn(hellGateProwlChance) != 0 {
		return
	}
	next, count := current, 0
	w.eachHellGateStep(m, distances, current, 0, distances[current]+1, func(to [2]uint16, _ uint16) bool {
		count++
		if w.intn(count) == 0 {
			next = to
		}
		return true
	})
	w.stepHellGateAttacker(m, next, now)
}

// stepHellGateAttacker paces the next move and publishes the step, if any.
func (w *World) stepHellGateAttacker(m *Mob, next [2]uint16, now time.Time) bool {
	attackRun := effectiveMobAttackRunAt(m, now)
	speed := mobMovementSpeed(attackRun)
	m.NextMove = now.Add(mobBaseStepInterval / time.Duration(speed))
	current := [2]uint16{m.X, m.Y}
	if next == current {
		return false
	}
	// One adjacent step has an unambiguous native client route, including
	// detours that initially move away from the target around an obstacle.
	m.X, m.Y = next[0], next[1]
	m.recordTrail(current[0], current[1], [][2]uint16{next}, mobMoveDelay(attackRun), now)
	w.publishMobMove(m, current[0], current[1], speed)
	return true
}

func (w *World) hellGateCrowded(m *Mob, tile [2]uint16) bool {
	neighbours := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x, y := uint16(int(tile[0])+dx), uint16(int(tile[1])+dy)
			if (dx != 0 || dy != 0) && w.terrain.Walkable(x, y) &&
				w.positionOccupiedInGameplaySpace(x, y, m.InstanceID, m, nil, nil) {
				if neighbours++; neighbours > hellGateMaxNeighbours {
					return true
				}
			}
		}
	}
	return false
}

// hellGateStep returns the free adjacent tile nearest to the protector, or
// from itself when no free tile is closer. The rear keeps space to move.
func (w *World) hellGateStep(m *Mob, distances map[[2]uint16]uint16, from [2]uint16) ([2]uint16, bool) {
	next := from
	if distances[from] == 0 {
		return next, false
	}
	// Each step changes the distance by at most one, so the first free closer
	// tile is as near as any other.
	w.eachHellGateStep(m, distances, from, distances[from]-1, distances[from]-1, func(to [2]uint16, distance uint16) bool {
		if distance > hellGateFrontRange && w.hellGateCrowded(m, to) {
			return true
		}
		next = to
		return false
	})
	return next, next != from
}

func (w *World) hellGateSidestep(m *Mob, distances map[[2]uint16]uint16, from [2]uint16) [2]uint16 {
	next := from
	w.eachHellGateStep(m, distances, from, distances[from], distances[from], func(to [2]uint16, _ uint16) bool {
		if _, ahead := w.hellGateStep(m, distances, to); !ahead {
			return true
		}
		next = to
		return false
	})
	return next
}

// eachHellGateStep visits the free tiles one step from a tile on the route, in
// a range of distances. The occupancy scan is the expensive check, so it is last.
func (w *World) eachHellGateStep(m *Mob, distances map[[2]uint16]uint16, from [2]uint16, nearest, farthest uint16, visit func([2]uint16, uint16) bool) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			to := [2]uint16{uint16(int(from[0]) + dx), uint16(int(from[1]) + dy)}
			distance, found := distances[to]
			if to == from || !found || distance < nearest || distance > farthest || w.mobStepBlockedFrom(m, from[0], from[1], to[0], to[1]) {
				continue
			}
			if dx != 0 && dy != 0 && !w.terrain.Walkable(to[0], from[1]) && !w.terrain.Walkable(from[0], to[1]) {
				continue
			}
			if !visit(to, distance) {
				return
			}
		}
	}
}
