package game

import (
	"time"

	"wydgo/internal/model"
)

// Rules in this file change direct damage between players only. Monsters keep
// the common rules in combat_accuracy.go and affects.go.

type pvpDamageKind int

const (
	pvpBasicAttack pvpDamageKind = iota
	pvpPhysicalSkill
	pvpMagicSkill
	pvpDamageKinds
)

// pvpDamagePercent is the project balance of direct player damage by attacker
// class: TransKnight, Foema, BeastMaster, Huntress. The columns are the basic
// attack, the physical skill and the magic skill. The values come from the build
// simulation in DOCS/server/combat-penalty-plan.md, package 10.
var pvpDamagePercent = [4][pvpDamageKinds]int64{
	{78, 29, 68},
	{100, 100, 68},
	{85, 100, 78},
	{102, 35, 100},
}

// pvpManaControlPercent is the share of player damage that Mana Control moves
// to MP, as in TMSRVIN 7.59. The share against monsters stays at
// manaControlPercent. foemaManaPercentPerInt limits the MP that supplies it.
var pvpManaControlPercent uint64 = 80

// pvpExplosionBashPercent replaces the class percentage for Explosion Bash. The
// skill turns all current MP into one hit.
var pvpExplosionBashPercent int64 = 31

func balancePvPSkillDamage(caster *model.Char, skill model.SkillDef, damage uint32) uint32 {
	if skill.Index == 22 && damage > 0 {
		return max(1, extendedValue(int64(damage)*pvpExplosionBashPercent/100))
	}
	if skill.Index == cannonSkill {
		return damage // The cannon has its own PvP rule and no class.
	}
	kind := pvpPhysicalSkill
	if skillUsesMagic(caster, skill) {
		kind = pvpMagicSkill
	}
	return balancePvPDamage(caster, kind, damage)
}

// balancePvPDamage scales a hit that landed. The result is at least 1.
func balancePvPDamage(attacker *model.Char, kind pvpDamageKind, damage uint32) uint32 {
	if damage == 0 || attacker == nil || int(attacker.Class) >= len(pvpDamagePercent) {
		return damage
	}
	return max(1, extendedValue(int64(damage)*pvpDamagePercent[attacker.Class][kind]/100))
}

const (
	pvpMaximumEvasion = 650 // Tenths of a percent, as all rates below.
	pvpMinimumEvasion = 1

	affectHaste    = 2
	affectAssault  = 13
	affectImmunity = 19
	affectDodge    = 26
)

// pvpEvasionRate ports the TMSRVIN 7.59 rate (sub_4DBEB0 and the attack handler)
// for one player that attacks another. Attacker DEX, Concentration and Assault
// lower the evasion. The 7.48 item accuracy also lowers it.
func pvpEvasionRate(attacker, defender *model.Char, basic bool) int {
	now := time.Now() // one instant, so an affect cannot expire between two reads
	bonus := playerEvasionBonusPoints(defender)
	dodge := activePlayerAffectAt(defender, affectDodge, now)
	if a := dodge; a != nil {
		bonus -= a.Level + a.Value*10 // Dodge has its own rate here.
	}
	dex := playerDex(defender)
	rate := clampInt(bonus, 0, 100) + clampInt(dex, 0, 1000)/2 +
		clampInt(dex-1000, 0, 2000)/4 + maxInt(0, dex-3000)/8

	rate -= playerDex(attacker)/5 + playerAccuracyBonusPoints(attacker)
	if basic {
		rate -= 100
	}
	if playerHasConcentration(attacker) {
		rate -= 100
	}
	if hasActiveAffectAt(attacker, affectAssault, now) {
		rate -= int(playerMastery(attacker, 2)) / 5
		if attacker.Class == 0 && serverSkillLearned(attacker, 15) { // Critical Armor
			rate -= 650
		}
	}
	if dodge != nil {
		rate += 100
	}
	if hasActiveAffectAt(defender, affectHaste, now) {
		rate += 50
	}
	if hasActiveAffectAt(defender, affectImmunity, now) {
		rate += 50
	}
	return clampInt(rate, pvpMinimumEvasion, pvpMaximumEvasion)
}

// pvpAccuracyPercent rounds the rate to the percentage used by the hit roll.
// Immunity always evades at least 10%, also when a skill reduces the rate.
func pvpAccuracyPercent(defender *model.Char, rate int) int {
	if hasActiveAffect(defender, affectImmunity) {
		rate = maxInt(rate, 100)
	}
	return 100 - (rate+5)/10
}

// drainManaControlAgain repeats the MP loss of Mana Control for the elemental
// BeastMaster skills with the finisher (TMSRVIN 7.59).
func drainManaControlAgain(caster, target *model.Char, skillIndex int, spent uint32, now time.Time) {
	if spent == 0 || caster.Class != 2 || caster.LearnedSkill&(1<<7) == 0 ||
		activePlayerAffectAt(target, 18, now) == nil {
		return
	}
	switch skillIndex {
	case 48, 50, 52, 55:
		spendPlayerMP(target, minU32(spent, playerCurMP(target)))
	}
}
