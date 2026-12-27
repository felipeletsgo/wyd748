package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// TMSRVIN 7.59 doubles the defense against a physical hit of a player, rolls
// 130, 140 or 150% for a critical, and divides the direct damage by 4.
func TestPhysicalPvPDamageFollowsTheNativeCalculation(t *testing.T) {
	_, attacker, target := pvpZoneWorld(t, 2090, 2091)
	attacker.Char.Class, target.Char.Class = 3, 2
	effectiveScore(attacker.Char).Attack = 4000
	effectiveScore(target.Char).Defense = 2000
	for _, tc := range []struct {
		name             string
		double, critical bool
		low, high        uint32
	}{
		{"normal", false, false, 495, 550},
		{"critical", false, true, 792, 1100},
		{"double", true, false, 990, 1100},
		{"double critical", true, true, 1584, 2200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hit := func(damageRoll, criticalRoll int) uint32 {
				rolls := pvpScriptedRolls{0}
				if tc.critical {
					rolls = append(rolls, criticalRoll)
				}
				rolls = append(rolls, damageRoll)
				result := playerPhysicalFollowupHitPlayerWithRNG(attacker, target, tc.double, tc.critical, 0, rolls.Intn)
				if !result.Hit {
					t.Fatal("the hit missed")
				}
				return directPvPDamage(result.Damage, 0, -1)
			}
			if low, high := hit(0, 0), hit(11, 2); low != tc.low || high != tc.high {
				t.Fatalf("damage=%d to %d, want %d to %d", low, high, tc.low, tc.high)
			}
		})
	}
}

func TestDirectPvPDamageReduction(t *testing.T) {
	for _, tc := range []struct {
		name             string
		damage, airBlade uint32
		skill            int
		want             uint32
	}{
		{"basic attack", 1000, 0, -1, 250},
		{"skill", 1000, 0, 33, 250},
		{"cannon", 1000, 0, cannonSkill, 500},
		{"Air Blade is not reduced", 1200, 200, -1, 450},
		{"double keeps one full bonus", 2400, 200, -1, 750},
		{"a landed hit deals damage", 3, 0, -1, 1},
		{"no damage", 0, 0, -1, 0},
	} {
		if got := directPvPDamage(tc.damage, tc.airBlade, tc.skill); got != tc.want {
			t.Errorf("%s: damage=%d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestPlayerDamageReductionCoversSummonsAndNotMonsters(t *testing.T) {
	for _, skill := range []bool{false, true} {
		damage := func(summoned bool) uint32 {
			w, _, attacker, target := bmSummonPvPWorld(t, 2000)
			if !summoned {
				target.SummonerID, target.SummonKind = 0, 0
			}
			target.HP, target.Def.Score.MaxHP = 1_000_000, 1_000_000
			w.rng = fixedRNG{}
			attacker.Char.Class, attacker.Char.LearnedSkill = 0, 1
			attacker.Char.Score.Attack, attacker.Char.Score.Accuracy = 4000, 1000
			attacker.Char.Score.MaxMP, attacker.Char.Score.CurMP = 10_000, 10_000
			applyScore(attacker.Char)
			w.skills = map[int]model.SkillDef{0: {Index: 0, InstanceType: 2, InstanceValue: 4000,
				ManaSpent: 10, Delay: 1, Range: 6, MaxTarget: 1, Aggressive: 1}}
			if skill {
				w.onSkillAttack(attacker, skillCastRequest{Skill: 0, TargetID: target.ID, Motion: 5})
			} else {
				w.onAttack(attacker.Session, physicalAttackPacket(1000, target.ID, target.X, target.Y))
			}
			return 1_000_000 - target.HP
		}
		monster, summon := damage(false), damage(true)
		if monster < 1000 || summon != monster/4 {
			t.Fatalf("skill=%v: monster damage=%d, summon damage=%d, want one quarter", skill, monster, summon)
		}
	}
}

// The client shows total minus bonus. The bonus must not exceed the total when
// Mana Control moves most of the hit to MP.
func TestAirBladeNumberStaysWithinTheReducedPvPTotal(t *testing.T) {
	w, attacker, target := pvpZoneWorld(t, 2090, 2091)
	attacker.Char.Class, attacker.Char.LearnedSkill = 3, huntressAirBladeBit
	attacker.Char.Score.Str = 1000
	target.Char.Score.MaxHP, target.Char.Score.CurHP = 10_000, 10_000
	target.Char.Score.MaxMP, target.Char.Score.CurMP = 10_000, 10_000
	applyScore(attacker.Char)
	applyScore(target.Char)
	target.Char.Affects[0] = model.Affect{Type: 18, ExpiresAt: w.now().Add(time.Minute)}
	w.onAttack(attacker.Session, physicalAttackTwoPacket(1000, target.ID, target.X, target.Y, 0))
	for _, packet := range readPvPTestPackets(t, attacker) {
		if wire.ParseHeader(packet).Type != wire.OpAttackTwo || len(packet) != 68 {
			continue
		}
		total, bonus := binary.LittleEndian.Uint32(packet[60:]), binary.LittleEndian.Uint32(packet[64:])
		if total == 0 || bonus == 0 || bonus > total {
			t.Fatalf("total=%d, bonus=%d", total, bonus)
		}
		return
	}
	t.Fatal("the Air Blade hit was not published")
}

func TestSkillPvPDamageFollowsTheNativeRules(t *testing.T) {
	const celestialTarget, archTarget = "celestial", archEvolution
	for _, tc := range []struct {
		name        string
		skill, kind int
		level       uint32
		evolution   string
		resist      uint32
		index       int
		finisher    bool
		want        int
	}{
		{"physical", 95, 1, 354, "", 100, 0, false, 900},
		{"physical above level 354", 95, 1, 355, "", 0, 0, false, 750},
		{"physical on a low Arch", 95, 1, 354, archTarget, 0, 0, false, 900},
		{"physical on an Arch", 95, 1, 355, archTarget, 0, 0, false, 740},
		{"physical on a Celestial", 95, 1, 1, celestialTarget, 0, 0, false, 580},
		{"no resistance", 33, 5, 300, "", 0, 0, false, 1000},
		{"half resistance", 33, 5, 300, "", 50, 0, false, 880},
		{"full resistance", 33, 5, 300, "", 100, 3, false, 750},
		{"fire on the third target", 35, 2, 300, "", 0, 2, false, 800},
		{"sacred on the third target", 28, 4, 300, "", 0, 2, false, 600},
		{"ice has no loss for each target", 34, 3, 300, "", 0, 2, false, 1000},
		{"cannon", cannonSkill, 2, 400, "", 100, 2, false, 1000},
		{"Voice of Sylph with the finisher", voiceOfSylphSkill, 1, 300, "", 0, 0, true, 1800},
		{"Voice of Sylph without the finisher", voiceOfSylphSkill, 1, 300, "", 0, 0, false, 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, attacker, target := pvpZoneWorld(t, 2090, 2091)
			target.Char.Evolution = tc.evolution
			target.Char.Score.Level = tc.level
			target.Char.Score.MaxHP, target.Char.Score.CurHP = 5000, 5000
			applyScore(target.Char)
			score := effectiveScore(target.Char)
			score.ResistFire, score.ResistIce, score.ResistHoly, score.ResistThunder = tc.resist, tc.resist, tc.resist, tc.resist
			if tc.finisher {
				attacker.Char.LearnedSkill = 1 << 7
			}
			skill := model.SkillDef{Index: tc.skill, InstanceType: tc.kind}
			if got := skillPvPDamage(attacker.Char, target.Char, skill, 1000, tc.index); got != tc.want {
				t.Fatalf("damage=%d, want %d", got, tc.want)
			}
		})
	}
}
