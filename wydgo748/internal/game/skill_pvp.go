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
	sort.Slice(candidates, func(i, j int) bool {
		di := chebyshev(centerX, centerY, candidates[i].X, candidates[i].Y)
		dj := chebyshev(centerX, centerY, candidates[j].X, candidates[j].Y)
		if di != dj {
			return di < dj
		}
		return candidates[i].ID < candidates[j].ID
	})
	for _, candidate := range candidates {
		if len(targets) >= limit {
			break
		}
		if candidate == caster || candidate == primary || !candidate.InWorld || candidate.Char == nil ||
			!w.canInitiatePvP(caster, candidate) ||
			playerCurHP(candidate.Char) == 0 || sameSupportGroup(caster, candidate) ||
			!w.playersShareGameplaySpace(caster, candidate) {
			continue
		}
		losX, losY := primary.X, primary.Y
		if skill.TargetType == 5 {
			losX, losY = caster.X, caster.Y
		}
		if skillAreaContains(caster.X, caster.Y, primary.X, primary.Y, candidate.X, candidate.Y, skill, area) &&
			w.combatLineOfSight(losX, losY, candidate.X, candidate.Y) {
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
	if limit <= 0 || playerCurHP(caster.Char) == 0 || w.criticalPlayerReserved(caster) ||
		!w.terrain.PvPZone(caster.X, caster.Y) {
		return
	}
	// TMSRVIN sub_55F990 emits Thunderbolt for affect 22 and Anger of Gnom
	// for affect 23. The PvP pulse uses their damage and the current PK rules.
	skillIndex, radius := 33, 2
	if aura == 54 {
		skillIndex, radius = 52, 1
	}
	skill, ok := w.skills[skillIndex]
	if !ok {
		return
	}
	guildID, allyID := caster.Char.GuildID, uint16(0)
	if w.guilds != nil {
		if guild := w.guilds.FindByID(guildID); guild != nil {
			allyID = guild.Ally
		}
	}
	targets := w.nearbyWorldPlayers(caster.X, caster.Y, radius)
	targets = slices.DeleteFunc(targets, func(target *Player) bool {
		targetGuildID := target.Char.GuildID
		return target == caster || playerCurHP(target.Char) == 0 ||
			!w.playersShareGameplaySpace(caster, target) || sameSupportGroup(caster, target) ||
			(targetGuildID != 0 && (targetGuildID == guildID || targetGuildID == allyID)) ||
			!w.canInitiatePvP(caster, target) ||
			!w.combatLineOfSight(caster.X, caster.Y, target.X, target.Y)
	})
	if len(targets) == 0 {
		return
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
	w.executePlayerSkill(caster, targets[:min(limit, len(targets))], skill, mastery, 254)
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
	if caster == nil || caster.Char == nil || len(targets) == 0 || w.criticalPlayerReserved(caster) {
		return
	}
	// Preflight every target before caster costs, movement or any target effect.
	for _, target := range targets {
		if target == nil || target.Char == nil || w.criticalPlayerReserved(target) {
			return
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
			nx, ny := w.findFreeGameplayPosition(caster, caster, targets[0].X, targets[0].Y, 2)
			if w.forcedPlayerStepAllowed(caster, nx, ny, now) {
				clearPublishedPlayerMove(caster)
				caster.X, caster.Y = nx, ny
				caster.Char.X, caster.Char.Y = caster.X, caster.Y
				w.refreshPlayerVisibility(caster)
				w.sendToPlayerView(caster, func() []byte { return wire.ActionStop(caster.ID, caster.X, caster.Y) })
			}
		}
	}
	directDamage := skill.InstanceType >= 1 && skill.InstanceType <= 5
	wireTargets := make([]wire.SkillTarget, 0, len(targets))
	type wideHit struct {
		target *Player
		damage uint32
	}
	wideHits := make([]wideHit, 0, len(targets)*skillHitCount(skill))
	killedPlayers := make([]*Player, 0, len(targets))
	hitCount := skillHitCount(skill)
	for _, target := range targets {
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
			damageValue := skillPvPFinalDamageForTargetWithRNG(baseDamage, playerDefense(target.Char),
				skillDamageMastery(caster.Char), target.Char.Class, w.intn)

			damageValue = applySkillResistance(damageValue, skill.InstanceType, playerElementalResists(target.Char), false)
			perHit := uint32(clampInt(damageValue, 1, int(maxScoreValue)))
			beforeHP := playerCurHP(target.Char)
			for hit := 0; hit < hitCount && playerCurHP(target.Char) > 0; hit++ {
				riderHit := w.resolvePlayerPvPDamage(caster, target, perHit, now)
				applied := riderHit
				if applied > playerCurHP(target.Char) {
					applied = playerCurHP(target.Char)
				}
				setPlayerCurHP(target.Char, playerCurHP(target.Char)-applied)
				wideHits = append(wideHits, wideHit{target: target, damage: riderHit})
			}
			// The compact packet starts the effect; the extended 0x39D below
			// carries calculated damage, including overkill beyond remaining HP.
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID})
			if playerCurHP(target.Char) == 0 {
				w.mountRiderDied(target)
				target.DeadAt = now
				w.receiveDeathLetter(target, caster.Char.Name, "player")
				killedPlayers = append(killedPlayers, target)
			} else if playerCurHP(target.Char) < beforeHP {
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
		if skill.Index == 6 && playerCurHP(target.Char) > 0 && !immobileStructureFace(target.Char.Equip[0].Index, false) { // Divine Fury pulls the player.
			nx, ny := w.findFreeGameplayPosition(caster, target, caster.X, caster.Y, 2)
			if w.forcedPlayerStepAllowed(target, nx, ny, now) {
				clearPublishedPlayerMove(target)
				target.X, target.Y = nx, ny
				target.Char.X, target.Char.Y = target.X, target.Y
				w.refreshPlayerVisibility(target)
				w.sendToPlayerView(target, func() []byte { return wire.ActionStop(target.ID, target.X, target.Y) })
			}
		}
	}
	w.applyPvPKills(caster, killedPlayers...)
	primary := targets[0]
	w.sendToPlayerView(primary, func() []byte {
		return playerAttackPacket(caster.Char, wire.SkillHits(caster.ID, caster.X, caster.Y, primary.X, primary.Y,
			caster.Char.Exp, playerCombatMP(caster.Char), int16(skill.Index), motion,
			skillVisualLevel(mastery), offensiveSkillWireMaxTargets(caster.Char, skill), wireTargets))
	})
	for _, hit := range wideHits {
		hit := hit
		w.sendToPlayerView(hit.target, func() []byte {
			return playerAttackPacket(caster.Char, wire.SkillHitExtended(caster.ID, hit.target.ID, caster.X, caster.Y, hit.target.X, hit.target.Y,
				hit.damage, playerMaxHP(hit.target.Char), caster.Char.Exp, playerCombatMP(caster.Char), int16(skill.Index), motion, skillVisualLevel(mastery)))
		})
	}
	// Attack packets precede SetHpMp/CNFMobKill. Publishing HP=0 first makes
	// 7.48 treat the target as dead and discard the floating damage number,
	// particularly for overkill.
	for _, target := range targets {
		dead := playerCurHP(target.Char) == 0
		w.recalcPlayer(target.Char)
		if dead {
			setPlayerCurHP(target.Char, 0)
		}
		w.syncPlayerVitals(target)
		w.updatePartyMember(target)
		w.publishPlayerAffects(target)
		w.sendToPlayerView(target, func() []byte { return playerAppearancePacket(target) })
	}
	w.syncPlayerScoreAndVitals(caster)
	for _, target := range targets {
		if playerCurHP(target.Char) == 0 {
			w.publishPlayerDeath(target, caster.ID)
		}
	}
	w.gameplayLogf("pvp", "[#%d] executed PvP skill=%d %q targets=%d", caster.Session.ID, skill.Index, skill.Name, len(targets))
}

func applyHostilePlayerSkillAffects(caster, target *Player, skill model.SkillDef, mastery int, now time.Time) {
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

// skillPvPFinalDamageWithRNG follows W2PP's PvP block: offensive skills use
// twice the target's AC. W2PP's offensive exception 79 is not part of the
// 7.48 catalog, where this ID applies a buff.
func skillPvPFinalDamageWithRNG(baseDamage, defense, mastery int, intn func(int) int) int {
	return skillPvPFinalDamageForTargetWithRNG(baseDamage, defense, mastery, 0, intn)
}

// Elemental skill resolution doubles player defense and applies the native
// class-1 target factor after that PvP multiplier.
func skillPvPFinalDamageForTargetWithRNG(baseDamage, defense, mastery int, targetClass byte,
	intn func(int) int) int {
	defense *= 2
	if targetClass == 1 {
		defense = defense * 3 / 2
	}
	return skillFinalDamageWithRNG(baseDamage, defense, mastery, intn)
}
