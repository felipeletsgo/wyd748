package game

import (
	"log"
	"math"
	"strings"
	"time"

	"wydgo/internal/wire"
)

// TMSrv uses GetEnemyFromView while a mob is in MOB_PEACE. Normal acquisition
// uses a 9x9 window (Chebyshev radius 4); mobActivationRange only wakes
// the AI and grants neither aggro nor additional attack range.
const (
	mobAggroRange     = 4
	mobAttackRange    = 1
	mobRetentionRange = 7
	mobLeashRange     = 16
	// Mobs wake before they enter the view window of a walking player (BUG-126).
	mobActivationMargin    = 4
	mobActivationRange     = max(viewHalfX, viewHalfY) + mobActivationMargin
	mobInstanceCombatRange = 16
	mobAttackInterval      = 1500 * time.Millisecond
)

// tickMobCombat follows StandingByProcessor -> SetBattle -> BattleProcessor.
// activeMobs contains proximity-awakened monsters; acquisition and pursuit run
// every second. World owns target, HP and position together on one goroutine.
func (w *World) tickMobCombat(now time.Time, shard, shardCount int, allowMovement bool) {
	defer w.batchRoster()()
	for _, m := range w.activeMobs {
		if w.criticalGuildMobReserved(m) {
			continue
		}
		if shardCount > 1 && int(m.ID)%shardCount != shard {
			continue
		}
		if m == nil || m.Dead || m.Def == nil || m.SummonerID != 0 || m.GuildWarTower || m.isNoatumGate() || m.crystalRole != crystalNone {
			continue
		}
		if m.Def.IsCityGuard() {
			w.tickCityGuard(m, now, allowMovement)
			continue
		}
		if !m.Def.IsMonster() {
			continue
		}
		if w.tickRuneMarch(m, now, allowMovement) {
			continue
		}
		if guardian := w.hellGateMarchTarget(m); guardian != nil {
			if allowMovement && !now.Before(m.NextMove) {
				w.tickHellGateAttacker(m, guardian, now, false)
			}
			continue
		}
		// Recheck presence before target selection. Dead and hidden players
		// keep patrols active while they remain in the same space.
		nearbyPlayer := false
		if m.InstanceID != "" {
			nearbyPlayer = w.instanceMobHasNearbyMember(m, mobActivationRange) ||
				w.nightmareProtectorTarget(m, mobInstanceCombatRange) != nil
		} else {
			nearbyPlayer = w.hasNearbyPlayerInGameplaySpace(m.X, m.Y, mobActivationRange, "")
		}
		if !nearbyPlayer && w.retainedContractTank(m, mobRetentionRange) == nil {
			m.Awake = false
			m.TargetID = 0
			delete(w.activeMobs, m.ID)
			continue
		}
		if m.InstanceID != "" && !w.instanceMobInsideArea(m) {
			// Stale references or failed movement must not release an instance mob
			// into the public map. Return to the room center before retargeting.
			m.TargetID = 0
			if allowMovement {
				x, y, _, ok := instanceMobArea(w.instanceForMob(m), m)
				if ok {
					w.moveMobToward(m, x, y, 0, now)
				}
			}
			continue
		}
		if !m.insideHomeLeash() {
			m.TargetID = 0
			if x, y, _, ok := m.leashAnchor(m.X, m.Y); allowMovement && ok {
				w.moveMobToward(m, x, y, 0, now)
			}
			continue
		}
		if guardian := w.retainedNightmareProtector(m, mobRetentionRange); guardian != nil {
			if allowMovement && !now.Before(m.NextMove) && chebyshev(m.X, m.Y, guardian.X, guardian.Y) > mobAttackRange {
				w.moveMobToward(m, guardian.X, guardian.Y, mobAttackRange, now)
			}
			continue
		}
		if tank := w.retainedContractTank(m, mobRetentionRange); tank != nil {
			if !w.criticalPlayerReserved(w.playerByID(tank.SummonerID)) &&
				allowMovement && !now.Before(m.NextMove) && chebyshev(m.X, m.Y, tank.X, tank.Y) > mobAttackRange {
				w.moveMobToward(m, tank.X, tank.Y, mobAttackRange, now)
			}
			continue
		}
		var target *Player
		if m.InstanceID != "" {
			target = w.playerByID(m.TargetID)
		} else {
			target = w.playerByID(m.TargetID)
		}
		// Keep the retained target while its write is unsettled; do not turn
		// a persistence pause into target loss or a chase/deadline mutation.
		if w.criticalPlayerReserved(target) {
			continue
		}
		allowedTarget := w.mobCanTargetPlayerAt(m, target, now)
		if !allowedTarget || chebyshev(m.X, m.Y, target.X, target.Y) > mobRetentionRange {
			m.TargetID = 0
			if m.InstanceID != "" {
				// Keep the existing presence gate for room-wide target selection.
				if !w.instanceMobHasNearbyMember(m, mobInstanceCombatRange) &&
					w.nightmareProtectorTarget(m, mobInstanceCombatRange) == nil {
					continue
				}
				target = w.nearestInstanceMember(m)
			} else {
				target = w.nearestPlayerMatching(m.X, m.Y, mobAggroRange, "",
					func(p *Player) bool { return w.mobCanTargetPlayerAt(m, p, now) && !sameKingdomGuard(m, p) })
			}
			guardian := w.nightmareProtectorTarget(m, mobAggroRange)
			if guardian != nil && (target == nil || chebyshev(m.X, m.Y, guardian.X, guardian.Y) < chebyshev(m.X, m.Y, target.X, target.Y)) {
				m.TargetID = guardian.ID
				if allowMovement && !now.Before(m.NextMove) && chebyshev(m.X, m.Y, guardian.X, guardian.Y) > mobAttackRange {
					w.moveMobToward(m, guardian.X, guardian.Y, mobAttackRange, now)
				}
				continue
			}
			if target == nil {
				continue
			}
			if w.criticalPlayerReserved(target) {
				continue
			}
			m.TargetID = target.ID
		}

		distance := chebyshev(m.X, m.Y, target.X, target.Y)
		if allowMovement && distance > mobAttackRange {
			w.chasePlayer(m, target, now)
		}
	}
}

// tickActiveMobActions executes attack deadlines and advances the cached Hell
// Gate objective route at movement speed. Ordinary perception runs every second;
// the configured 1.5-second attack interval remains authoritative for DPS.
func (w *World) tickActiveMobActions(now time.Time) {
	defer w.batchRoster()()
	for _, m := range w.activeMobs {
		if w.criticalGuildMobReserved(m) {
			continue
		}
		if m == nil || m.Dead || m.Def == nil || (!m.Def.IsMonster() && !m.Def.IsCityGuard()) || m.SummonerID != 0 {
			if m != nil {
				m.Awake = false
				m.TargetID = 0
				delete(w.activeMobs, m.ID)
			}
			continue
		}
		if m.GuildWarTower || m.isNoatumGate() || m.crystalRole != crystalNone || !w.mobCombatOpenAt(m, now) {
			continue
		}
		if inst := w.instanceForMob(m); inst != nil && inst.RuneTrack != nil && !w.runeTrackCombatActor(m, now) {
			continue
		}
		if w.tickRuneMarch(m, now, true) {
			continue
		}
		if now.Before(m.NextMove) || now.Before(m.NextAttack) {
			continue
		}
		if guardian := w.hellGateMarchTarget(m); guardian != nil {
			if chebyshev(m.X, m.Y, guardian.X, guardian.Y) > mobAttackRange {
				w.tickHellGateAttacker(m, guardian, now, true)
				continue
			}
			// A chase after a member can end beside Dionys, the first objective.
			m.TargetID = guardian.ID
		}
		if m.Def.IsCityGuard() {
			w.cityGuardAttack(m, now)
			continue
		}
		if guardian := w.retainedNightmareProtector(m, mobAttackRange); guardian != nil {
			// A protected death changes the retained instance aggregate. Do not
			// damage it behind an unsettled entry/departure or snapshot write.
			if w.criticalInstanceRuntimeReserved(m.InstanceID) {
				continue
			}
			if w.combatLineOfSight(m.X, m.Y, guardian.X, guardian.Y) {
				m.NextAttack = now.Add(mobAttackInterval)
				if !w.hellGateCastAtProtector(m, guardian, now) {
					w.mobAttackNightmareProtector(m, guardian, now)
				}
			}
			continue
		}
		if tank := w.retainedContractTank(m, mobAttackRange); tank != nil {
			if !w.criticalPlayerReserved(w.playerByID(tank.SummonerID)) &&
				w.combatLineOfSight(m.X, m.Y, tank.X, tank.Y) {
				m.NextAttack = now.Add(mobAttackInterval)
				w.mobAttackContractTank(m, tank, now)
			}
			continue
		}
		target := w.playerByID(m.TargetID)
		allowedTarget := w.mobCanTargetPlayerAt(m, target, now)
		if !allowedTarget || chebyshev(m.X, m.Y, target.X, target.Y) > mobAttackRange {
			continue
		}
		// Final attack boundary is self-contained: pathfinding/aggro may have
		// accepted the target earlier, but a mob never hits through a wall or an
		// incompatible terrain edge at the actual damage deadline.
		if !w.combatLineOfSight(m.X, m.Y, target.X, target.Y) {
			continue
		}
		m.NextAttack = now.Add(mobAttackInterval)
		if !w.hellGateCastAtPlayer(m, target, now) && !w.runeTrackCastAtPlayer(m, target, now) {
			w.mobAttackPlayer(m, target, now)
		}
	}
}

func (m *Mob) insideHomeLeash() bool {
	if m == nil {
		return false
	}
	_, _, distance, ok := m.leashAnchor(m.X, m.Y)
	return !ok || distance <= mobLeashRange
}

// leashAnchor returns the point of the generator route nearest to (x, y) and
// its Chebyshev distance. The leash follows the whole patrol route: a route
// leg can be longer than mobLeashRange, and a patrolling mob must stay a valid
// target at its destination. ok is false when the mob has no home.
func (m *Mob) leashAnchor(x, y uint16) (ax, ay uint16, distance int, ok bool) {
	home := m.Segments[0]
	if home.X == 0 || home.Y == 0 {
		return 0, 0, 0, false
	}
	ax, ay, distance = home.X, home.Y, chebyshev(home.X, home.Y, x, y)
	from := home
	for _, to := range m.Segments[1:] {
		if to.X == 0 || to.Y == 0 {
			continue
		}
		px, py := nearestPointOnLeg(from.X, from.Y, to.X, to.Y, x, y)
		if d := chebyshev(px, py, x, y); d < distance {
			ax, ay, distance = px, py, d
		}
		from = to
	}
	return ax, ay, distance, true
}

// nearestPointOnLeg projects (x, y) onto the leg (x0, y0)-(x1, y1).
func nearestPointOnLeg(x0, y0, x1, y1, x, y uint16) (uint16, uint16) {
	dx, dy := float64(x1)-float64(x0), float64(y1)-float64(y0)
	length := dx*dx + dy*dy
	if length == 0 {
		return x0, y0
	}
	t := ((float64(x)-float64(x0))*dx + (float64(y)-float64(y0))*dy) / length
	t = min(max(t, 0), 1)
	return uint16(math.Round(float64(x0) + t*dx)), uint16(math.Round(float64(y0) + t*dy))
}

func validMobTargetAt(p *Player, now time.Time) bool {
	return playerPresentInWorld(p) && playerCurHP(p.Char) > 0 &&
		!hasActiveAffectAt(p.Char, 28, now)
}

func (w *World) playerByID(id uint16) *Player {
	if id == 0 {
		return nil
	}
	return w.playersByID[id]
}

func (w *World) nearestLivingPlayer(x, y uint16, maxDistance int) *Player {
	return w.nearestLivingPlayerInGameplaySpace(x, y, maxDistance, "")
}

// nearestLivingPlayerInGameplaySpace scans the spatial cells directly instead
// of materializing a temporary []Player. Selection semantics stay identical:
// valid target, exact gameplay space, Chebyshev radius, then deterministic
// distance/Player.ID ordering.
func (w *World) nearestLivingPlayerInGameplaySpace(x, y uint16, maxDistance int, space string) *Player {
	return w.nearestPlayerMatching(x, y, maxDistance, space, nil)
}

// nearestPlayerMatching is nearestLivingPlayerInGameplaySpace restricted to
// players accepted by accept (nil accepts all), so a mob skips players it may
// not target, such as members of its own kingdom, instead of locking onto them.
func (w *World) nearestPlayerMatching(x, y uint16, maxDistance int, space string, accept func(*Player) bool) *Player {
	if maxDistance < 0 {
		return nil
	}
	space = strings.TrimSpace(space)
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := maxDistance/spatialCellSize + 1
	now := w.now()
	var best *Player
	bestDistance := maxDistance + 1
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, p := range w.playerCells[uint32(xx)<<16|uint32(yy)] {
				if p == nil {
					continue
				}
				// Reject by distance and current best first (W6/P7); the order of
				// the remaining filters does not change the selected player.
				distance := chebyshev(x, y, p.X, p.Y)
				if distance > maxDistance || distance > bestDistance ||
					distance == bestDistance && best != nil && p.ID >= best.ID {
					continue
				}
				if !validMobTargetAt(p, now) || w.gameplaySpaceForPlayer(p) != space || accept != nil && !accept(p) {
					continue
				}
				best, bestDistance = p, distance
			}
		}
	}
	return best
}

func (w *World) chasePlayer(m *Mob, target *Player, now time.Time) {
	if now.Before(m.NextMove) {
		return
	}
	w.moveMobToward(m, target.X, target.Y, mobAttackRange, now)
}

func (w *World) mobAttackPlayer(m *Mob, target *Player, now time.Time) {
	if m == nil || m.Def == nil || !m.Def.IsMonster() || target == nil || target.Char == nil || w.criticalPlayerReserved(target) {
		return
	}
	hit := mobPhysicalHitPlayerAt(m, target.Char, w.intn, now)
	if !hit.Hit {
		w.sendToMobView(m, func() []byte {
			return wire.AttackHitWideResult(m.ID, target.ID, m.X, m.Y, target.X, target.Y,
				0, playerMaxHP(target.Char), 0, m.Def.Score.MaxMP, 0, true)
		})
		return
	}
	damage := hit.Damage
	// FlagLocal=0 applies damage and displays the floating number in 7.48.
	// Zero damage retains the attack animation and represents MISS.
	w.applyMobDamageToPlayer(m, target, damage, now, func(applied uint32) []byte {
		return wire.AttackHitWide(m.ID, target.ID, m.X, m.Y, target.X, target.Y,
			applied, playerMaxHP(target.Char), 0, m.Def.Score.MaxMP)
	})
}

// applyMobDamageToPlayer applies precomputed damage, mount absorption,
// animation, death and synchronization. Ordinary hits and boss spells share
// this boundary, differing only in damage calculation and packet construction.
func (w *World) applyMobDamageToPlayer(m *Mob, target *Player, damage uint32,
	now time.Time, build func(applied uint32) []byte) {
	if m == nil || m.Def == nil || !m.Def.IsMonster() || target == nil || target.Char == nil || w.criticalPlayerReserved(target) {
		return
	}
	// The launch Kefra animates attacks without damaging players or mounts.
	if isKefraBoss(m) {
		w.sendToMobView(m, func() []byte { return build(0) })
		return
	}
	target.LastAttackerID = m.ID
	damage = w.levelingInstanceDamage(m, damage)
	// Project rule: Colosseum monsters are bonuses during player combat.
	// Cap physical and spell hits before absorption without turning misses into hits.
	if w.colosseumGenerator(m.generator) {
		damage = min(damage, 1)
	}
	damage = absorbFlatDamage(damage, w.playerFlatDamageAbsorb(target.Char))
	// A living adult mount absorbs 25% of damage into its own HP.
	damage = uint32(w.absorbMountDamage(target, int(damage)))
	damage = absorbManaControlDamageAt(target.Char, damage, now)
	currentHP := playerCurHP(target.Char)
	if w.isLoadtestPlayer(target) {
		loadtestMetrics.Add("mob_damage_received", int64(minU32(damage, currentHP)))
	}
	lethal := damage >= currentHP
	if lethal {
		w.cancelTrade(target, "character died")
		w.receiveDeathLetter(target, m.Def.Name, "mob")
		w.mountRiderDied(target)
		setPlayerCurHP(target.Char, 0)
		target.DeadAt = now
		m.TargetID = 0
	} else {
		setPlayerCurHP(target.Char, currentHP-damage)
	}

	w.sendToMobView(m, func() []byte { return build(damage) })
	// AttackHit animates/applies damage; the following SetHpMp confirms
	// authoritative HP to the target and all observers.
	w.syncPlayerVitals(target)
	w.updatePartyMember(target)
	if lethal {
		// SetHpMp only updates the bar. The 7.48 CNFMobKill handler zeros human
		// HP and calls TMHuman::Die(), showing the death pose/screen without
		// removing the character from the scene. Preserve MobKilled ordering.
		w.publishPlayerDeath(target, m.ID)
		log.Printf("[#%d] died to mob id=%d %q (dmg=%d)", target.Session.ID, m.ID, m.Def.Name, damage)
	}
}
