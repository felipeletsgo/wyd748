package game

import (
	"log"
	"time"

	"wydgo/internal/model"
)

type summonTemplate struct {
	name                    string
	face                    uint16
	baseDefense, baseAttack int
	baseHP                  int
	minDamage, maxDamage    int
	minDefense, maxDefense  int
	minHP, maxHP            int
}

var summonTemplates = [...]summonTemplate{
	{"Condor", 206, 15, 70, 60, 40, 150, 50, 75, 100, 400},
	{"Boar", 225, 20, 70, 100, 40, 125, 50, 150, 125, 400},
	{"Wolf", 226, 40, 80, 7000, 40, 200, 50, 125, 125, 400},
	{"Bear", 227, 60, 100, 7000, 40, 200, 50, 200, 150, 400},
	{"Tiger", 244, 30, 150, 100, 40, 250, 50, 175, 150, 400},
	{"Gorilla", 245, 45, 100, 200, 40, 225, 50, 250, 175, 400},
	{"Black Dragon", 307, 80, 100, 350, 50, 250, 50, 250, 174, 400},
	{"Succubus", 396, 30, 250, 200, 70, 250, 60, 200, 180, 250},
}

const firstBMSummonSkill = 56

// removePlayerSummons despawns every summon belonging to a departing owner.
// Runtime player IDs are reused, so leaving orphaned summons would transfer
// control to the next player admitted with that ID.
func (w *World) removePlayerSummons(ownerID uint16) {
	w.removePlayerSummonsExcept(ownerID, nil)
}

func (w *World) removePlayerSummonsExcept(ownerID uint16, retained *Mob) {
	if ownerID == 0 {
		return
	}
	var summons []*Mob
	for _, m := range w.summons {
		if m != nil && m != retained && m.SummonerID == ownerID {
			summons = append(summons, m)
		}
	}
	for _, m := range summons {
		w.despawnMob(m)
	}
}

// rebindSummonGameplaySpace closes the small transition window in which a
// player enters/leaves a private instance while an already materialized
// summon still carries the previous public/runtime identity.
func (w *World) rebindSummonGameplaySpace(summon *Mob, space string) {
	if summon == nil || isThornWall(summon) || (!summon.waitingForTile && summon.InstanceID == space) {
		return
	}
	if owner := w.playerByID(summon.SummonerID); owner != nil {
		w.relocateSummon(owner, summon, space)
	}
}

func (w *World) followerArea(owner *Player, space string, x, y uint16) bool {
	if owner == nil || owner.Char == nil {
		return false
	}
	switch space {
	case "":
		return w.guildCityAreaAllowed(owner.Char, x, y)
	case challengeSpace:
		return challengeArena.contains(x, y)
	default:
		return instanceMemberInStageAt(w.itemInstances[space], owner, x, y)
	}
}

func (w *World) followerLanding(owner *Player, m *Mob, space string, radius int) (uint16, uint16, bool) {
	return w.searchLanding(owner.X, owner.Y, radius, func(x, y uint16) bool {
		return (x != owner.X || y != owner.Y) && w.followerArea(owner, space, x, y) &&
			!w.positionOccupiedInGameplaySpace(x, y, space, m, nil, nil)
	})
}

type contractSummonPlan struct {
	owner    *Player
	previous []*Mob
	summon   *Mob
}

// planContractSummon validates and prepares replacement without changing World.
// Item consumption can then be persisted with entity creation already prepared.
func (w *World) planContractSummon(owner *Player, t *model.VolatileSummon) (*contractSummonPlan, bool) {
	if owner == nil || owner.Char == nil || w.criticalPlayerReserved(owner) || t == nil || t.Face == 0 || t.HP == 0 {
		return nil, false
	}
	x, y, ok := w.followerLanding(owner, nil, w.playerRuntimeInstanceID(owner.ID), summonFollowDistance)
	if !ok {
		return nil, false
	}
	attackRun := uint32(clampInt(int(t.MoveSpeed), 1, 15))
	kind := guardNone
	switch {
	case t.Tank:
		kind = guardAsder
	case t.Healer:
		kind = guardSophia
	}
	level := playerLevel(owner.Char)
	hp, defense, mp := t.HP, t.Defense, uint32(100)
	if kind != guardNone {
		// Character levels are zero-based in the score and one-based in the HUD.
		hp += 20 * (level + 1)
		defense += 2 * (level + 1)
		mp = 65535
	}
	gear := func(index uint16) model.Item {
		item := model.Item{Index: index}
		if index != 0 && t.Refinement != 0 {
			item.Eff = [6]byte{43, t.Refinement}
		}
		return item
	}
	def := &model.NPCDef{
		Name: t.Name + "^", Tipo: model.TipoMonstro,
		Equip: model.Equip{Rosto: model.Item{Index: t.Face}, Arma: gear(t.Weapon), Escudo: gear(t.Shield),
			Elmo: gear(t.Armor[0]), Armadura: gear(t.Armor[1]), Calca: gear(t.Armor[2]),
			Luva: gear(t.Armor[3]), Bota: gear(t.Armor[4])},
		Score: &model.Score{Version: model.ScoreVersion, Level: level,
			Attack: t.Attack, Defense: defense, MaxHP: hp, MaxMP: mp, AttackRun: attackRun,
			CurHP: hp, CurMP: mp},
	}
	mobID := w.allocMobID()
	if mobID == 0 {
		return nil, false
	}
	m := &Mob{ID: mobID, Def: def, X: x, Y: y, HP: hp, GenerIndex: -1,
		InstanceID: w.playerRuntimeInstanceID(owner.ID),
		SummonerID: owner.ID, SummonKind: summonKindContract, SummonRange: t.AttackRange, guardKind: kind}
	plan := &contractSummonPlan{owner: owner, summon: m}
	for _, existing := range w.summons {
		if existing != nil && existing.SummonerID == owner.ID &&
			existing.SummonKind == summonKindContract {
			plan.previous = append(plan.previous, existing)
		}
	}
	return plan, true
}

func (w *World) commitContractSummon(plan *contractSummonPlan) {
	if plan == nil || plan.owner == nil || plan.summon == nil {
		return
	}
	m := plan.summon
	timersChanged := m.guardKind != guardNone
	for _, existing := range plan.previous {
		if existing == nil || w.mobsByID[existing.ID] != existing {
			continue
		}
		if existing.guardKind != guardNone {
			plan.owner.guardTimers[existing.guardKind-1] = time.Time{}
			existing.ExpiresAt = time.Time{} // Publish the replacement snapshot once.
			timersChanged = true
		}
		w.despawnMob(existing)
	}
	if m.guardKind != guardNone {
		m.ExpiresAt = w.now().Add(time.Hour)
		plan.owner.guardTimers[m.guardKind-1] = m.ExpiresAt
	}
	w.appendMobInstance(m)
	w.publishMobSpawn(m)
	if timersChanged {
		w.sendGuardTimers(plan.owner)
	}
}

func (w *World) castSummon(owner *Player, skill model.SkillDef, mastery int) bool {
	idx := skill.Index - firstBMSummonSkill
	if owner == nil || owner.Char == nil || owner.Char.Class != 2 || w.criticalPlayerReserved(owner) ||
		idx < 0 || idx >= len(summonTemplates) || skill.InstanceValue != idx+1 ||
		owner.Char.LearnedSkill&(uint32(1)<<(8+idx)) == 0 {
		return false
	}
	// MODERNIZACAO_COMPATIVEL: any learned BM summon skill creates one of
	// each learned type. Mastery changes attributes, not the creature count.
	mastery = max(0, mastery)
	space := w.playerRuntimeInstanceID(owner.ID)
	var existing [len(summonTemplates)]*Mob
	var duplicates []*Mob
	for _, m := range w.summons {
		if m == nil || m.SummonerID != owner.ID || m.Dead || m.HP == 0 ||
			m.SummonKind != summonKindBM || m.Def == nil || m.Def.Score == nil {
			continue
		}
		for i, template := range summonTemplates {
			if m.Def.Equip.Rosto.Index != template.face {
				continue
			}
			if previous := existing[i]; previous == nil {
				existing[i] = m
			} else if m.ID < previous.ID {
				duplicates = append(duplicates, previous)
				existing[i] = m
			} else {
				duplicates = append(duplicates, m)
			}
			break
		}
	}
	for _, m := range duplicates {
		w.despawnMob(m)
	}
	spawned, refreshed := 0, false
	for i, template := range summonTemplates {
		if owner.Char.LearnedSkill&(uint32(1)<<(8+i)) == 0 {
			continue
		}
		if m := existing[i]; m != nil {
			refreshed = w.refreshBMSummon(m, bmSummonScore(owner.Char, template, mastery)) || refreshed
			m.TargetID = 0
			if !m.waitingForTile && m.InstanceID == space && chebyshev(m.X, m.Y, owner.X, owner.Y) <= summonFollowDistance &&
				(m.X != owner.X || m.Y != owner.Y) && w.followerArea(owner, space, m.X, m.Y) && !w.positionOccupiedInGameplaySpace(m.X, m.Y, space, m, nil, nil) {
				continue
			}
			w.relocateSummon(owner, m, space)
			continue
		}
		x, y, ok := w.followerLanding(owner, nil, space, summonFollowDistance)
		if !ok {
			continue
		}
		mobID := w.allocMobID()
		if mobID == 0 {
			log.Printf("[#%d] summon %q interrupted: mob ID range exhausted", owner.Session.ID, template.name)
			// Keep the MP charge when part of the group already exists.
			return spawned > 0 || refreshed
		}
		score := bmSummonScore(owner.Char, template, mastery)
		def := &model.NPCDef{
			Name: template.name + "^", Tipo: model.TipoMonstro,
			Equip: model.Equip{Rosto: model.Item{Index: template.face}},
			Score: &score,
		}
		attackRange := max(mobAttackRange, itemAbility(def.Equip.Rosto, w.items[template.face], "EF_RANGE"))
		m := &Mob{ID: mobID, Def: def, X: x, Y: y, HP: def.Score.MaxHP,
			InstanceID: space,
			GenerIndex: -1, LeaderID: 0, SummonerID: owner.ID, SummonKind: summonKindBM, SummonRange: attackRange}
		w.appendMobInstance(m)
		w.publishMobSpawn(m)
		spawned++
	}
	w.gameplayLogf("skill", "[#%d] summoned learned BM types count=%d refreshed=%t", owner.Session.ID, spawned, refreshed)
	return spawned > 0 || refreshed
}

func bmSummonScore(ch *model.Char, template summonTemplate, mastery int) model.Score {
	base := playerInt(ch) + playerCon(ch)
	attack := template.baseAttack + base*template.minDamage/60 + mastery*template.maxDamage/60
	defense := template.baseDefense + base*template.minDefense/100 + mastery*template.maxDefense/100
	hp := uint32(clampInt(template.baseHP+base*template.minHP/70+mastery*template.maxHP/70, 1, int(maxScoreValue)))
	return model.Score{
		Version:   model.ScoreVersion,
		Level:     playerLevel(ch),
		Defense:   uint32(clampInt(defense, 0, int(maxScoreValue))),
		Attack:    uint32(clampInt(attack, 0, int(maxScoreValue))),
		MaxHP:     hp,
		CurHP:     hp,
		MaxMP:     100,
		CurMP:     100,
		Int:       uint32(playerInt(ch)),
		Con:       uint32(playerCon(ch)),
		AttackRun: 0x64,
	}
}

// refreshBMSummon gives a living summon the present attributes of its owner.
// It keeps the share of lost HP: a recast must not heal.
func (w *World) refreshBMSummon(m *Mob, score model.Score) bool {
	previous := m.Def.Score
	if previous.Attack == score.Attack && previous.Defense == score.Defense && previous.MaxHP == score.MaxHP &&
		previous.Level == score.Level && previous.Int == score.Int && previous.Con == score.Con {
		return false
	}
	if previous.MaxHP > 0 && previous.MaxHP != score.MaxHP {
		m.HP = uint32(max(1, uint64(min(m.HP, previous.MaxHP))*uint64(score.MaxHP)/uint64(previous.MaxHP)))
	}
	def := *m.Def
	def.Score = &score
	m.Def = &def
	if !m.waitingForTile {
		w.sendPhysicalMobVitals(m)
	}
	return true
}

type summonCombatTarget struct {
	id     uint16
	x, y   uint16
	mob    *Mob
	user   *Player
	paused bool
}

const summonCommandRange = 30

func (w *World) summonTargetAt(owner *Player, id uint16, now time.Time) summonCombatTarget {
	if owner == nil || owner.Char == nil || w.criticalPlayerReserved(owner) || id == 0 || id == owner.ID {
		return summonCombatTarget{}
	}
	if id >= 1000 {
		m := w.mobByID(id)
		if m == nil || m.HP == 0 || !w.playerCanInteractWithMobAt(owner, m, now) ||
			chebyshev(owner.X, owner.Y, m.X, m.Y) > summonCommandRange {
			return summonCombatTarget{}
		}
		return summonCombatTarget{id: id, x: m.X, y: m.Y, mob: m}
	}
	p := w.playerByID(id)
	if !w.canInitiatePvP(owner, p) || !validMobTargetAt(p, now) || p == owner ||
		!w.playersShareGameplaySpace(owner, p) ||
		p.Party != nil && p.Party == owner.Party ||
		chebyshev(owner.X, owner.Y, p.X, p.Y) > summonCommandRange {
		return summonCombatTarget{}
	}
	return summonCombatTarget{id: id, x: p.X, y: p.Y, user: p}
}

func (w *World) ownerSummonTargetAt(owner *Player, now time.Time) summonCombatTarget {
	target, primary := w.preflightOwnerSummonTarget(owner, now)
	if target.paused || primary {
		return target
	}
	owner.CombatTargetID = 0
	if target.id == 0 {
		owner.LastAttackerID = 0
	}
	return target
}

func (w *World) preflightOwnerSummonTarget(owner *Player, now time.Time) (summonCombatTarget, bool) {
	if owner == nil || w.criticalPlayerReserved(owner) {
		return summonCombatTarget{paused: true}, false
	}
	if w.criticalPlayerReserved(w.playerByID(owner.CombatTargetID)) {
		return summonCombatTarget{paused: true}, false
	}
	if target := w.summonTargetAt(owner, owner.CombatTargetID, now); target.id != 0 {
		if target.mob != nil && w.criticalKillParticipantsReserved(owner, target.mob) {
			return summonCombatTarget{paused: true}, false
		}
		return target, true
	}
	// A held target is not an invalid command. Preflight the fallback before
	// clearing either command, so a paused tick makes no owner-state changes.
	if w.criticalPlayerReserved(w.playerByID(owner.LastAttackerID)) {
		return summonCombatTarget{paused: true}, false
	}
	target := w.summonTargetAt(owner, owner.LastAttackerID, now)
	if target.mob != nil && w.criticalKillParticipantsReserved(owner, target.mob) {
		return summonCombatTarget{paused: true}, false
	}
	return target, false
}

// Idle summons stay close to their owner: they walk back beyond
// summonFollowDistance and, beyond summonLeashDistance (a fast mount, a
// blocked path), they are placed next to the owner instead of wandering
// through the city. Combat is not restricted.
const (
	summonFollowDistance = 2
	summonLeashDistance  = 8
)

// relocateOwnerSummons places the owner's summons next to the owner after a
// teleport. Walking back made them wander lost through the city.
func (w *World) relocateOwnerSummons(owner *Player) {
	if owner == nil || !owner.InWorld {
		return
	}
	w.publishOwnerFollowers([]*Player{owner})
}

func (w *World) publishOwnerFollowers(players []*Player) { w.publishPlannedFollowers(players, nil) }

func (w *World) publishPlannedFollowers(players []*Player, planned followerDestinations) {
	var placed []*Mob
	for _, owner := range players {
		space := w.playerRuntimeInstanceID(owner.ID)
		for _, summon := range w.summons {
			if summon == nil || summon.Dead || summon.SummonerID != owner.ID ||
				summon.SummonKind == summonKindThornWall {
				continue
			}
			if tile, ok := planned[summon]; ok && tile.space == space {
				x, y := tile.xy()
				w.installFollower(summon, space, x, y)
			} else if !w.placeFollower(owner, summon, space) {
				continue
			}
			w.showMob(owner, summon)
			placed = append(placed, summon)
		}
	}
	for _, summon := range placed {
		w.publishRegisteredMobSpawn(summon)
	}
}

func (w *World) relocateSummon(owner *Player, summon *Mob, space string) {
	if w.placeFollower(owner, summon, space) {
		w.publishRegisteredMobSpawn(summon)
	}
}

func (w *World) placeFollower(owner *Player, summon *Mob, space string) bool {
	x, y, ok := w.followerLanding(owner, summon, space, summonFollowDistance)
	if !ok {
		if !summon.waitingForTile {
			for _, viewer := range w.players {
				w.hideMob(viewer, summon, 0)
			}
			if key, found := w.mobCell[summon.ID]; found {
				delete(w.mobCells[key], summon.ID)
				if len(w.mobCells[key]) == 0 {
					delete(w.mobCells, key)
				}
				delete(w.mobCell, summon.ID)
			}
		}
		summon.waitingForTile = true
		summon.TargetID = 0
		return false
	}
	return w.installFollower(summon, space, x, y)
}
func (w *World) installFollower(summon *Mob, space string, x, y uint16) bool {
	oldX, oldY := summon.X, summon.Y
	oldSpace := summon.InstanceID
	summon.X, summon.Y = x, y
	summon.InstanceID = space
	summon.TargetID = 0
	if summon.waitingForTile {
		summon.waitingForTile = false
		w.registerMobSpatial(summon)
	} else {
		w.moveMobSpatial(summon, oldX, oldY)
	}
	// The client routes a walking packet through terrain. Replace a visible
	// actor at the destination when this change moves it without a path.
	moved := oldX != summon.X || oldY != summon.Y || oldSpace != space
	for _, viewer := range w.nearbyWorldPlayers(oldX, oldY, viewHalfX) {
		if !w.mobVisibleToPlayer(viewer, summon) || !inView(viewer.X, viewer.Y, summon.X, summon.Y) {
			w.hideMob(viewer, summon, 0)
		} else if moved {
			w.hideMob(viewer, summon, 3)
		}
	}
	return true
}

// followSummonOwner keeps an idle summon close to its owner. It does not
// apply in combat: a fighting summon chases its target freely.
func (w *World) followSummonOwner(owner *Player, summon *Mob, now time.Time) {
	distance := chebyshev(summon.X, summon.Y, owner.X, owner.Y)
	if distance > summonLeashDistance {
		w.relocateSummon(owner, summon, w.playerRuntimeInstanceID(owner.ID))
		return
	}
	if distance > summonFollowDistance {
		w.moveSummonToward(summon, owner.X, owner.Y, summonFollowDistance, now)
	}
}

func (w *World) moveSummonToward(summon *Mob, x, y uint16, stopDistance int, now time.Time) {
	if now.Before(summon.NextMove) {
		return
	}
	w.moveMobToward(summon, x, y, stopDistance, now)
}

func (w *World) tickSummonCombat(now time.Time) {
	for _, summon := range w.summons {
		if summon == nil || summon.Dead || summon.HP == 0 || summon.SummonerID == 0 {
			continue
		}
		owner := w.playerByID(summon.SummonerID)
		if summon.guardKind != guardNone && !summon.ExpiresAt.After(now) {
			w.publishMobRemoval(summon)
			summon.Dead = true
			w.removeMobInstance(summon)
			continue
		}
		if owner == nil || owner.Char == nil || !owner.InWorld || w.criticalPlayerReserved(owner) {
			continue
		}
		if isThornWall(summon) {
			continue
		}
		space := w.playerRuntimeInstanceID(owner.ID)
		mount := summon.SummonKind == summonKindMount || summon.Def != nil && isCriaPetFace(summon.Def.Equip.Rosto.Index)
		if !mount && summon.guardKind == guardNone && (summon.waitingForTile || summon.InstanceID != space) {
			// Rebinding publishes the follower. Check the combat fence first.
			if target, _ := w.preflightOwnerSummonTarget(owner, now); target.paused {
				continue
			}
		}
		w.rebindSummonGameplaySpace(summon, space)
		if summon.waitingForTile {
			continue
		}
		if summon.guardKind != guardNone {
			w.tickContractGuard(owner, summon, now)
			continue
		}
		// Baby mount pets are passive: follow the owner and never attack.
		if mount {
			w.followSummonOwner(owner, summon, now)
			continue
		}
		target := w.ownerSummonTargetAt(owner, now)
		if target.paused {
			continue
		}
		if target.id == 0 {
			summon.TargetID = 0
			// Without a combat command, follow the BM without initiating aggro.
			w.followSummonOwner(owner, summon, now)
			continue
		}
		summon.TargetID = target.id
		attackRange := summon.SummonRange
		if attackRange <= 0 {
			attackRange = mobAttackRange
		}
		distanceBetween := chebyshev
		if summon.SummonKind == summonKindBM {
			distanceBetween = nativeSummonDistance
		}
		distance := distanceBetween(summon.X, summon.Y, target.x, target.y)
		if distance > attackRange {
			if !now.Before(summon.NextMove) {
				w.moveMobTowardWithin(summon, target.x, target.y, attackRange, distanceBetween, now)
			}
			continue
		}
		if !w.combatLineOfSight(summon.X, summon.Y, target.x, target.y) {
			w.moveSummonToward(summon, target.x, target.y, 1, now)
			continue
		}
		if now.Before(summon.NextMove) {
			continue
		}
		// MODERNIZACAO_COMPATIVEL: validate both cells for every PvP target.
		if (target.user != nil || isCombatSummon(target.mob)) &&
			(!w.terrain.PvPZone(summon.X, summon.Y) || !w.terrain.PvPZone(target.x, target.y)) {
			continue
		}
		if now.Before(summon.NextAttack) {
			continue
		}
		summon.NextAttack = now.Add(mobAttackInterval)
		visual := w.summonAttackVisual(summon, distance)
		spell, castsSpell := w.skills[int(visual.skill)]
		castsSpell = castsSpell && visual.skill >= 0 && visual.skill < 96
		if target.mob != nil {
			chance := combatAccuracyPercent(int(target.mob.Def.Score.Dex),
				int(summon.Def.Score.Accuracy), int(target.mob.Def.Score.Evasion), false)
			if !combatRollHits(chance, w.intn) {
				w.sendToMobView(summon, func() []byte {
					return visual.packet(summon, target, 0, target.mob.Def.Score.MaxHP, true)
				})
				continue
			}
			var damage uint32
			if castsSpell {
				damage = historicalMonsterSkillDamage(summon, effectiveMobDefenseAt(target.mob, now),
					model.ElementalResists{}, spell, w.intn, now)
			} else {
				damage = mobPhysicalHitMobAt(summon, target.mob, w.intn, now)
			}
			if isCombatSummon(target.mob) {
				damage = summonPvPDamage(damage)
			}
			var reactions combatReactions
			damage, applied := w.applyMobEncounterDamage(&reactions, target.mob, owner.ID, damage)
			w.sendToMobView(summon, func() []byte {
				return visual.packet(summon, target, damage, target.mob.Def.Score.MaxHP, false)
			})
			reactions.publish()
			if target.mob.HP == 0 {
				w.killMobStateAt(owner, target.mob, damage, applied, now)
			} else if castsSpell && damage > 0 && activeMobAffectAt(target.mob, 19, now) == nil {
				w.applySkillMobEffects(owner, target.mob, spell, bmSummonSpellMastery(summon, spell))
			}
			continue
		}
		var hit physicalHitResult
		if castsSpell {
			hit.Hit = combatRollHits(mobVersusPlayerAccuracy(summon.Def, target.user.Char), w.intn)
			if hit.Hit {
				hit.Damage = historicalMonsterSkillDamage(summon, playerDefense(target.user.Char),
					playerElementalResists(target.user.Char), spell, w.intn, now)
			}
		} else {
			hit = mobPhysicalHitPlayerAt(summon, target.user.Char, w.intn, now)
		}
		if !hit.Hit {
			w.sendToPlayerView(target.user, func() []byte {
				return visual.packet(summon, target, 0, playerMaxHP(target.user.Char), true)
			})
			continue
		}
		damage := summonPvPDamage(hit.Damage)
		damage = uint32(w.absorbMountDamage(target.user, int(damage)))
		damage = absorbManaControlShareAt(target.user.Char, damage, pvpManaControlPercent, now)
		w.cancelTrade(target.user, "character was attacked")
		currentHP := playerCurHP(target.user.Char)
		target.user.LastAttackerID = owner.ID
		if damage >= currentHP {
			mutation := w.preparePvPKillMutation(owner, summon.ID, func(committed bool) {
				if committed {
					w.sendToPlayerView(target.user, func() []byte {
						return visual.packet(summon, target, damage, playerMaxHP(target.user.Char), false)
					})
					w.syncPlayerVitals(target.user)
					w.updatePartyMember(target.user)
				}
			}, target.user)
			w.commitPvPKillMutation(mutation)
			continue
		}
		setPlayerCurHP(target.user.Char, currentHP-damage)
		w.sendToPlayerView(target.user, func() []byte {
			return visual.packet(summon, target, damage, playerMaxHP(target.user.Char), false)
		})
		if castsSpell && damage > 0 {
			w.applyBMSummonPlayerSpell(owner, summon, target.user, spell, now)
		}
		w.syncPlayerVitals(target.user)
		w.updatePartyMember(target.user)
	}
}

// summonPvPDamage applies the native AI attack factor between players and
// summons: 30% (TMSRVIN sub_4DECC0, W2PP GetAttack, Clan 4).
func summonPvPDamage(damage uint32) uint32 {
	return uint32(uint64(damage) * 3 / 10)
}
