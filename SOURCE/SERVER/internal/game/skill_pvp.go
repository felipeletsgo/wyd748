package game

import (
	"slices"
	"sort"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func hasActiveAffect(ch *model.Char, affectType byte) bool {
	return hasActiveAffectAt(ch, affectType, time.Now())
}

func hasActiveAffectAt(ch *model.Char, affectType byte, now time.Time) bool {
	if ch == nil {
		return false
	}
	for i := range ch.Affects {
		if ch.Affects[i].Type == affectType && ch.Affects[i].ExpiresAt.After(now) {
			return true
		}
	}
	return false
}

func (w *World) skillPlayerTargets(caster *Player, req skillCastRequest, skill model.SkillDef) []*Player {
	primary := w.playerByID(req.TargetID)
	if !w.canInitiatePvP(caster, primary) {
		return nil
	}
	castRange := maxInt(attackRange, skill.Range)
	if primary == nil || primary == caster || !primary.InWorld || primary.Char == nil ||
		playerCurHP(primary.Char) == 0 || sameSupportGroup(caster, primary) ||
		!w.playersShareGameplaySpace(caster, primary) ||
		chebyshev(caster.X, caster.Y, primary.X, primary.Y) > castRange ||
		!w.combatLineOfSight(caster.X, caster.Y, primary.X, primary.Y) {
		return nil
	}
	targets := []*Player{primary}
	limit := offensiveSkillTargetLimit(caster.Char, skill)
	if limit == 1 {
		return targets
	}
	area := offensiveSkillAreaRadius(caster.Char, skill)
	if area == 0 {
		secondary := w.playerByID(req.SecondaryTargetID)
		if secondary != nil && secondary != primary && secondary != caster && secondary.InWorld &&
			w.canInitiatePvP(caster, secondary) &&
			secondary.Char != nil && playerCurHP(secondary.Char) > 0 &&
			!sameSupportGroup(caster, secondary) && w.playersShareGameplaySpace(caster, secondary) &&
			chebyshev(caster.X, caster.Y, secondary.X, secondary.Y) <= maxInt(1, skill.Range) &&
			w.combatLineOfSight(caster.X, caster.Y, secondary.X, secondary.Y) {
			targets = append(targets, secondary)
		}
		return targets
	}
	centerX, centerY := primary.X, primary.Y
	if skill.TargetType == 5 {
		centerX, centerY = caster.X, caster.Y
	}
	candidates := w.nearbyWorldPlayers(centerX, centerY, area)
	eligible := candidates[:0]
	for _, candidate := range candidates {
		if candidate == caster || candidate == primary || !candidate.InWorld || candidate.Char == nil ||
			playerCurHP(candidate.Char) == 0 || sameSupportGroup(caster, candidate) {
			continue
		}
		if skill.TargetType == 5 &&
			!skillAreaContains(caster.X, caster.Y, primary.X, primary.Y, candidate.X, candidate.Y, skill, area) {
			continue
		}
		eligible = append(eligible, candidate)
	}
	slices.SortFunc(eligible, func(a, b *Player) int {
		distance := chebyshev(centerX, centerY, a.X, a.Y) - chebyshev(centerX, centerY, b.X, b.Y)
		if distance != 0 {
			return distance
		}
		return int(a.ID) - int(b.ID)
	})
	for _, candidate := range eligible {
		if len(targets) >= limit {
			break
		}
		if !w.canInitiatePvP(caster, candidate) || !w.playersShareGameplaySpace(caster, candidate) {
			continue
		}
		// Area damage propagates from the cone origin or the primary impact.
		if w.combatLineOfSight(centerX, centerY, candidate.X, candidate.Y) {
			targets = append(targets, candidate)
		}
	}
	return targets
}

func playerElementalResists(ch *model.Char) model.ElementalResists {
	if ch == nil {
		return model.ElementalResists{}
	}
	return model.ElementalResists{
		Fire:    effectiveScore(ch).ResistFire,
		Ice:     effectiveScore(ch).ResistIce,
		Sacred:  effectiveScore(ch).ResistHoly,
		Thunder: effectiveScore(ch).ResistThunder,
	}
}

func setOwnedAffect(ch *model.Char, ownerID uint16, affectType byte, value, level, durationUnits int) bool {
	return setOwnedAffectAt(ch, ownerID, affectType, value, level, durationUnits, time.Now())
}

func setOwnedAffectAt(ch *model.Char, ownerID uint16, affectType byte, value, level, durationUnits int, now time.Time) bool {
	if !setAffectAt(ch, affectType, value, level, durationUnits, now) {
		return false
	}
	for i := range ch.Affects {
		if ch.Affects[i].Type == affectType {
			ch.Affects[i].OwnerID = ownerID
			return true
		}
	}
	return false
}

func setOwnedAffectForPlayerAt(ch *model.Char, owner *Player, affectType byte, value, level, durationUnits int, now time.Time) bool {
	if owner == nil || owner.Char == nil || strings.TrimSpace(owner.Char.UID) == "" {
		return false
	}
	if !setOwnedAffectAt(ch, owner.ID, affectType, value, level, durationUnits, now) {
		return false
	}
	for i := range ch.Affects {
		if ch.Affects[i].Type == affectType {
			ch.Affects[i].OwnerCharacterUID = strings.TrimSpace(owner.Char.UID)
			ch.Affects[i].ChallengeID = owner.challengeEncounter
			return true
		}
	}
	return false
}

func removePlayerAffectTypes(ch *model.Char, types ...byte) bool {
	changed := false
	for i := range ch.Affects {
		for _, affectType := range types {
			if ch.Affects[i].Type == affectType {
				ch.Affects[i] = model.Affect{}
				changed = true
				break
			}
		}
	}
	return changed
}

func applyEtherealFlamesPlayer(target, caster *model.Char, intn func(int) int) {
	if target == nil || caster == nil || intn == nil {
		return
	}
	baseSpecial := 0
	if caster.Score != nil {
		baseSpecial = int(caster.Score.Mastery[1])
	}
	chance := (baseSpecial + 1) / 7
	if intn(100) > chance {
		mp := playerCurMP(target)
		burn := ((mp + 1) / 100) * uint32(10+intn(90))
		if burn > mp {
			burn = mp
		}
		setPlayerCurMP(target, mp-burn)
		return
	}
	removePlayerAffectTypes(target, 14, 16, 18, 19, 32)
}

func (w *World) breakHideOnAttack(p *Player) {
	if p == nil || p.Char == nil || w.criticalPlayerReserved(p) || !removePlayerAffectTypes(p.Char, 28) {
		return
	}
	w.recalcPlayer(p.Char)
	w.publishPlayerAffects(p)
	w.sendToPlayerView(p, func() []byte { return playerAppearancePacket(p) })
}

func (w *World) tickPlayerAreaSkill(caster *Player, aura, limit int) {
	w.commitPvPKillMutation(w.planPlayerAreaSkill(caster, aura, limit))
}

func (w *World) planPlayerAreaSkill(caster *Player, aura, limit int) *pvpKillMutation {
	if limit <= 0 || playerCurHP(caster.Char) == 0 || w.criticalPlayerReserved(caster) ||
		!w.terrain.PvPZone(caster.X, caster.Y) {
		return nil
	}
	// TMSRVIN sub_55F990 emits Thunderbolt for affect 22 and Anger of Gnom
	// for affect 23. The PvP pulse uses their damage and the current PK rules.
	skillIndex, radius := 33, 2
	if aura == 54 {
		skillIndex, radius = 52, 1
	}
	skill, ok := w.skills[skillIndex]
	if !ok {
		return nil
	}
	targets := w.nearbyWorldPlayers(caster.X, caster.Y, radius)
	targets = slices.DeleteFunc(targets, func(target *Player) bool {
		return target == caster || playerCurHP(target.Char) == 0 ||
			!w.playersShareGameplaySpace(caster, target) || sameSupportGroup(caster, target) ||
			!w.canInitiatePvP(caster, target) ||
			!w.combatLineOfSight(caster.X, caster.Y, target.X, target.Y)
	})
	if len(targets) == 0 {
		return nil
	}
	sort.Slice(targets, func(i, j int) bool {
		di := chebyshev(caster.X, caster.Y, targets[i].X, targets[i].Y)
		dj := chebyshev(caster.X, caster.Y, targets[j].X, targets[j].Y)
		if di == dj {
			return targets[i].ID < targets[j].ID
		}
		return di < dj
	})
	w.breakHideOnAttack(caster)
	mastery := int(playerMastery(caster.Char, skillIndex%24/8+1))
	return w.planPlayerSkill(caster, targets[:min(limit, len(targets))], skill, mastery, 254)
}

func (w *World) applyEnchantFrostPvP(caster, target *Player, now time.Time) bool {
	if caster.Char.Class != 3 || !hasActiveAffectAt(caster.Char, 27, now) ||
		hasActiveAffectAt(target.Char, 19, now) {
		return false
	}
	weapon := caster.Char.Equip[6]
	def, ok := w.items[weapon.Index]
	if !ok || itemAbility(weapon, def, "EF_WTYPE") != 101 {
		return false
	}
	// TMSRVIN applies skill 36 on half of damaging hits while a bow carries
	// affect 27. Use the 7.48 Blizzard affect values and runtime duration.
	slow, ok := w.skills[36]
	if !ok || slow.AffectType != 1 || w.intn(2) != 0 {
		return false
	}
	return setOwnedAffectForPlayerAt(target.Char, caster, byte(slow.AffectType),
		slow.AffectValue, int(playerMastery(caster.Char, 1)), slow.AffectTime, now)
}

func (w *World) executePlayerSkill(caster *Player, targets []*Player, skill model.SkillDef, mastery int, motion byte) {
	w.commitPvPKillMutation(w.planPlayerSkill(caster, targets, skill, mastery, motion))
}

func (w *World) planPlayerSkill(caster *Player, targets []*Player, skill model.SkillDef, mastery int,
	motion byte) *pvpKillMutation {
	if caster == nil || caster.Char == nil || len(targets) == 0 || w.criticalPlayerReserved(caster) {
		return nil
	}
	// Preflight every target before caster costs, movement or any target effect.
	for _, target := range targets {
		if target == nil || target.Char == nil || w.criticalPlayerReserved(target) {
			return nil
		}
	}
	now := w.now()
	baseDamage := w.baseSkillDamage(caster.Char, skill)
	if skill.Index == 30 {
		baseDamage += holyJudgementSacrifice(caster.Char)
	}
	if skill.Index == 22 {
		curMP := playerCurMP(caster.Char)
		baseDamage = explosionBashBaseDamage(baseDamage, playerInt(caster.Char), int(curMP))
		setPlayerCurMP(caster.Char, explosionBashRetainedMP(caster.Char, curMP))
		if !immobileStructureFace(targets[0].Char.Equip[0].Index, true) {
			if nx, ny, ok := w.findForcedPlayerPosition(caster, targets[0].X, targets[0].Y, 2, now); ok {
				clearPublishedPlayerMove(caster)
				caster.X, caster.Y = nx, ny
				w.syncPublicPosition(caster)
				w.refreshPlayerWarpVisibility(caster)
				w.publishPlayerWarp(caster)
			}
		}
	}
	directDamage := skill.InstanceType >= 1 && skill.InstanceType <= 5
	wireTargets := make([]wire.SkillTarget, 0, len(targets))
	type wideHit struct {
		target *Player
		damage uint32
		lethal bool
	}
	wideHits := make([]wideHit, 0, len(targets)*skillHitCount(skill))
	killedPlayers := make([]*Player, 0, len(targets))
	hitCount := skillHitCount(skill)
	for targetIndex, target := range targets {
		lethal := false
		if !combatRollHits(offensiveSkillPvPAccuracy(caster.Char, target.Char, skill.Index), w.intn) {
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID, Miss: true,
				MaxHP: playerMaxHP(target.Char)})
			continue
		}
		target.LastAttackerID = caster.ID
		if directDamage {
			w.cancelTrade(target, "character was attacked")
		}
		blocked := hasActiveAffectAt(target.Char, 19, now) // Immunity blocks hostile affects.
		if directDamage {
			damageValue := skillFinalDamageWithRNG(baseDamage, playerDefense(target.Char),
				skillDamageMastery(caster.Char), w.intn)
			damageValue = skillPvPDamage(caster.Char, target.Char, skill, damageValue, targetIndex)
			perHit := directPvPDamage(uint32(clampInt(damageValue, 1, int(maxScoreValue))), 0, skill.Index)
			perHit = balancePvPSkillDamage(caster.Char, skill, perHit)
			beforeHP := playerCurHP(target.Char)
			for hit := 0; hit < hitCount && playerCurHP(target.Char) > 0; hit++ {
				riderHit, manaSpent := w.resolvePlayerPvPHit(caster, target, perHit, now)
				drainManaControlAgain(caster.Char, target.Char, skill.Index, manaSpent, now)
				hp := playerCurHP(target.Char)
				lethal = riderHit >= hp
				wideHits = append(wideHits, wideHit{target: target, damage: riderHit, lethal: lethal})
				if lethal {
					killedPlayers = append(killedPlayers, target)
					break
				}
				setPlayerCurHP(target.Char, hp-riderHit)
			}
			// The compact packet starts the effect; the extended 0x39D below
			// carries calculated damage, including overkill beyond remaining HP.
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID})
			if !lethal && playerCurHP(target.Char) < beforeHP {
				w.applyEnchantFrostPvP(caster, target, now)
			}
		} else {
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID})
		}
		if blocked && skill.Index == cancellationSkill {
			// Official TMSRVIN SetAffect (sub_575830): against an immune target,
			// Cancellation removes one Immunity (19) instead of applying 32.
			for i := range target.Char.Affects {
				if target.Char.Affects[i].Type == 19 {
					target.Char.Affects[i] = model.Affect{}
					break
				}
			}
		}
		if !blocked {
			applyHostilePlayerSkillAffects(caster, target, skill, mastery, now)
		}
		if skill.Index == 49 { // Ethereal Flames: W2PP alternates mana burn and dispel.
			applyEtherealFlamesPlayer(target.Char, caster.Char, w.intn)
		}
		if skill.Index == 6 && !lethal && playerCurHP(target.Char) > 0 && !immobileStructureFace(target.Char.Equip[0].Index, false) { // Divine Fury pulls the player.
			if nx, ny, ok := w.findForcedPlayerPosition(target, caster.X, caster.Y, 2, now); ok {
				clearPublishedPlayerMove(target)
				target.X, target.Y = nx, ny
				w.syncPublicPosition(target)
				w.refreshPlayerWarpVisibility(target)
				w.publishPlayerWarp(target)
			}
		}
	}
	primary := targets[0]
	groupHits := skill.Index == 95 && len(wideHits) != 0
	publishAttack := func(hits []wire.SkillTarget) {
		w.sendToPlayerView(primary, func() []byte {
			return playerAttackPacket(caster.Char, wire.SkillHits(caster.ID, caster.X, caster.Y, primary.X, primary.Y,
				caster.Char.Exp, playerCombatMP(caster.Char), int16(skill.Index), motion,
				skillVisualLevel(mastery), offensiveSkillWireMaxTargets(caster.Char, skill), hits))
		})
	}
	publishRapidHits := func(includeLethal bool) {
		hits := make([]wire.SkillTarget, 0, len(wideHits))
		for _, hit := range wideHits {
			if !hit.lethal || includeLethal {
				hits = append(hits, wire.SkillTarget{ID: hit.target.ID, Damage: hit.damage, MaxHP: playerMaxHP(hit.target.Char)})
			}
		}
		if len(hits) != 0 {
			publishAttack(hits)
		}
	}
	if !groupHits {
		publishAttack(wireTargets)
	} else if len(killedPlayers) == 0 {
		publishRapidHits(false)
	}
	sendHit := func(hit wideHit) {
		w.sendToPlayerView(hit.target, func() []byte {
			return playerAttackPacket(caster.Char, wire.SkillHitExtended(caster.ID, hit.target.ID, caster.X, caster.Y, hit.target.X, hit.target.Y,
				hit.damage, playerMaxHP(hit.target.Char), caster.Char.Exp, playerCombatMP(caster.Char), int16(skill.Index), motion, skillVisualLevel(mastery)))
		})
	}
	// Attack packets precede SetHpMp/CNFMobKill. Publishing HP=0 first makes
	// 7.48 treat the target as dead and discard the floating damage number,
	// particularly for overkill.
	publishTarget := func(target *Player) {
		w.syncPlayerVitals(target)
		w.updatePartyMember(target)
		w.publishPlayerAffects(target)
		w.sendToPlayerView(target, func() []byte { return playerAppearancePacket(target) })
	}
	for _, hit := range wideHits {
		if !groupHits && !hit.lethal {
			sendHit(hit)
		}
	}
	for _, target := range targets {
		w.recalcPlayer(target.Char)
		if !slices.Contains(killedPlayers, target) {
			publishTarget(target)
		}
	}
	w.syncPlayerScoreAndVitals(caster)
	w.gameplayLogf("pvp", "[#%d] executed PvP skill=%d %q targets=%d", caster.Session.ID, skill.Index, skill.Name, len(targets))
	if len(killedPlayers) == 0 {
		return nil
	}
	return w.preparePvPKillMutation(caster, caster.ID, func(committed bool) {
		if groupHits {
			publishRapidHits(committed)
		} else if committed {
			for _, hit := range wideHits {
				if hit.lethal {
					sendHit(hit)
				}
			}
		}
		for _, target := range killedPlayers {
			publishTarget(target)
		}
	}, killedPlayers...)
}

func applyHostilePlayerSkillAffects(caster, target *Player, skill model.SkillDef, mastery int, now time.Time) {
	if skill.AffectType == 20 || skill.TickType == 20 {
		if i := pendingPoisonSlot(target.Char.Affects[:], now); i >= 0 {
			defer holdPoison(target.Char.Affects[:], i, target.Char.Affects[i], &target.pendingPoison)
		}
	}
	poisonMist := skill.Index == 40
	if poisonMist {
		skill.AffectTime = 4 // Poison Mist has four eight-second ticks.
	}
	apply := func(affectType, value int) {
		if affectType <= 0 {
			return
		}
		if setOwnedAffectForPlayerAt(target.Char, caster, byte(affectType), value, mastery, skill.AffectTime, now) &&
			poisonMist && affectType == 20 {
			activePlayerAffectAt(target.Char, 20, now).FinalTickAtExpiry = true
		}
	}
	apply(skill.AffectType, skill.AffectValue)
	apply(skill.TickType, skill.TickValue)
}

// skillPvPDamage applies the TMSRVIN 7.59 rules for a skill on another player
// after the common defense roll. The defense counts once.
//   - Physical skills (type 1) lose 10%, or 25% above level 354. The loss is 26%
//     on an Arch and 42% on a Celestial.
//   - Elemental skills lose one quarter of the resistance as a percentage.
//   - Fire (2) loses 10% and sacred (4) loses 20% for each further target.
//
// The cannon has none of these reductions. directPvPDamage runs after this.
func skillPvPDamage(caster, target *model.Char, skill model.SkillDef, damage, targetIndex int) int {
	if skill.Index == voiceOfSylphSkill && caster.LearnedSkill&(1<<7) != 0 {
		damage = int(min(int64(damage)+int64(playerCurHP(target))*20/100, int64(maxScoreValue)))
	}
	if skill.Index == cannonSkill {
		return damage
	}
	percent := 100
	switch skill.InstanceType {
	case 1:
		percent -= 10
		switch level := effectiveScore(target).Level; {
		case isCelestialEvolution(target):
			percent -= 32
		case level > 354 && isArch(target):
			percent -= 16
		case level > 354:
			percent -= 15
		}
	case 2, 3, 4, 5:
		percent -= resistanceForInstance(skill.InstanceType, playerElementalResists(target)) / 4
	}
	damage = int(int64(damage) * int64(percent) / 100)
	switch skill.InstanceType {
	case 2:
		damage = int(int64(damage) * int64(max(0, 10-targetIndex)) / 10)
	case 4:
		damage = int(int64(damage) * int64(max(0, 10-2*targetIndex)) / 10)
	}
	return damage
}

const voiceOfSylphSkill = 50
