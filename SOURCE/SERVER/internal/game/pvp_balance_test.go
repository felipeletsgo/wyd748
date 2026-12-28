package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

// The rates come from the TMSRVIN 7.59 formula, in tenths of a percent.
func TestPvPEvasionRateFollowsTheNativeFormula(t *testing.T) {
	affect := func(kinds ...byte) (out [16]model.Affect) {
		for i, kind := range kinds {
			out[i] = model.Affect{Type: kind, Value: 1, ExpiresAt: time.Now().Add(time.Hour)}
		}
		return out
	}
	for _, tc := range []struct {
		name                    string
		attackerDex, dex        uint32
		accuracy, evasion       uint32
		class                   byte
		learned, mastery        uint32
		attackAffects, defended [16]model.Affect
		basic                   bool
		want                    int
	}{
		{name: "no DEX", want: 1},
		{name: "first 1,000 DEX", dex: 1000, want: 500},
		{name: "next 2,000 DEX give half", dex: 1400, want: 600},
		{name: "maximum", dex: 4000, want: 650},
		{name: "attacker DEX lowers it", dex: 1000, attackerDex: 500, want: 400},
		{name: "a basic attack lowers it", dex: 1000, basic: true, want: 400},
		{name: "item evasion has a limit", evasion: 300, want: 100},
		{name: "item accuracy", dex: 1000, accuracy: 40, want: 460},
		{name: "Concentration", dex: 1000, class: 1, learned: 1 << 23, want: 400},
		{name: "Assault", dex: 1000, mastery: 250, attackAffects: affect(13), want: 450},
		{name: "Assault with Critical Armor", dex: 2700, learned: 1 << 15, mastery: 250, attackAffects: affect(13), want: 225},
		{name: "Critical Armor of another class", dex: 1000, class: 2, learned: 1 << 15, attackAffects: affect(13), want: 500},
		{name: "Dodge", defended: affect(26), evasion: 10, want: 100},
		{name: "Haste and Immunity", defended: affect(2, 19), want: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attacker := &model.Char{Class: tc.class, LearnedSkill: tc.learned, Affects: tc.attackAffects,
				Score: testScore(model.Score{Dex: tc.attackerDex, Accuracy: tc.accuracy, Mastery: [4]uint32{0, 0, tc.mastery, 0}})}
			defender := &model.Char{Affects: tc.defended, Score: testScore(model.Score{Dex: tc.dex, Evasion: tc.evasion})}
			if got := pvpEvasionRate(attacker, defender, tc.basic); got != tc.want {
				t.Fatalf("rate=%d, want %d", got, tc.want)
			}
		})
	}
}

func TestPvPImmunityKeepsTheMinimumEvasion(t *testing.T) {
	immune := &model.Char{Score: testScore(model.Score{})}
	immune.Affects[0] = model.Affect{Type: affectImmunity, ExpiresAt: time.Now().Add(time.Hour)}
	if got := pvpAccuracyPercent(immune, 1); got != 90 {
		t.Fatalf("accuracy=%d, want 90", got)
	}
	if got := pvpAccuracyPercent(&model.Char{}, 1); got != 100 {
		t.Fatalf("accuracy without Immunity=%d, want 100", got)
	}
}

func TestHuntressAirBladePvPUsesTheNativeBonus(t *testing.T) {
	ch := &model.Char{Class: 3, LearnedSkill: huntressAirBladeBit,
		Score: testScore(model.Score{Attack: 4000, Mastery: [4]uint32{0, 0, 0, 200}})}
	hit := physicalHitResult{Damage: 1000, Hit: true}
	proc := func(int) int { return 0 }
	mortal := &model.Char{}
	for _, tc := range []struct {
		attacker, target string
		flank            uint32
	}{
		{"", archEvolution, 700},
		{"", "celestial", 350},
		{"celestial", "", 1125},
		{"celestial", "celestial", 375},
	} {
		evolved := *ch
		evolved.Evolution = tc.attacker
		got := applyHuntressAirBladePvP(hit, &evolved, &model.Char{Evolution: tc.target}, true, proc)
		if got.Flank != tc.flank {
			t.Errorf("Air Blade from %q on %q=%d, want %d", tc.attacker, tc.target, got.Flank, tc.flank)
		}
	}
	if got := applyHuntressAirBladePvP(hit, ch, mortal, true, proc); got.Flank != 1050 || got.Damage != 2050 {
		t.Fatalf("Air Blade=%+v, want a bonus of 1050", got)
	}
	ch.LearnedSkill |= 1 << 23
	hit.Double = true
	if got := applyHuntressAirBladePvP(hit, ch, mortal, true, proc); got.Flank != 1175 || got.Damage != 3350 {
		t.Fatalf("Air Blade with the finisher=%+v, want 1175 twice", got)
	}
	if got := applyHuntressAirBladePvP(hit, ch, mortal, true, func(int) int { return 1 }); got != hit {
		t.Fatalf("failed roll changed the hit: %+v", got)
	}
	if got := applyHuntressAirBladePvP(hit, ch, mortal, false, proc); got != hit {
		t.Fatalf("wrong packet changed the hit: %+v", got)
	}
}

func TestPvPBalanceTable(t *testing.T) {
	for class, row := range pvpDamagePercent {
		for kind, percent := range row {
			if percent < 25 || percent > 150 {
				t.Errorf("class %d kind %d: %d%% is outside 25 to 150", class, kind, percent)
			}
		}
	}
	if pvpManaControlPercent > manaControlPercent {
		t.Error("Mana Control must not absorb more from players than from monsters")
	}
	// The bash adds all current MP, so it stays below the common magic value.
	if pvpExplosionBashPercent < 15 || pvpExplosionBashPercent > pvpDamagePercent[0][pvpMagicSkill] || pvpExplosionBashPercent > 100 {
		t.Errorf("Explosion Bash percentage=%d", pvpExplosionBashPercent)
	}
	knight, huntress := &model.Char{Class: 0}, &model.Char{Class: 3}
	for _, tc := range []struct {
		name    string
		ch      *model.Char
		skill   model.SkillDef
		percent int64
	}{
		{"TransKnight physical", knight, model.SkillDef{Index: 10, InstanceType: 1}, pvpDamagePercent[0][pvpPhysicalSkill]},
		{"TransKnight magic", knight, model.SkillDef{Index: 19, InstanceType: 3}, pvpDamagePercent[0][pvpMagicSkill]},
		{"Explosion Bash", knight, model.SkillDef{Index: 22, InstanceType: 2}, pvpExplosionBashPercent},
		{"BeastMaster type 1", &model.Char{Class: 2}, model.SkillDef{Index: 52, InstanceType: 1}, pvpDamagePercent[2][pvpMagicSkill]},
		{"Huntress", huntress, model.SkillDef{Index: 94, InstanceType: 1}, pvpDamagePercent[3][pvpPhysicalSkill]},
		{"cannon", huntress, model.SkillDef{Index: cannonSkill, InstanceType: 2}, 100},
	} {
		if got, want := balancePvPSkillDamage(tc.ch, tc.skill, 1000), uint32(tc.percent*10); got != want {
			t.Errorf("%s: damage=%d, want %d", tc.name, got, want)
		}
	}
	if balancePvPDamage(knight, pvpBasicAttack, 0) != 0 || balancePvPDamage(knight, pvpBasicAttack, 1) != 1 {
		t.Error("a miss must stay at 0 and a hit must stay at least 1")
	}
}

func TestElementalBeastMasterDrainsManaControlTwice(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name          string
		class         byte
		learned       uint32
		skill         int
		active        bool
		mp, spent, to uint32
	}{
		{"with the finisher", 2, 1 << 7, 52, true, 1000, 300, 700},
		{"never below zero", 2, 1 << 7, 48, true, 100, 300, 0},
		{"without the finisher", 2, 0, 52, true, 1000, 300, 1000},
		{"another skill", 2, 1 << 7, 49, true, 1000, 300, 1000},
		{"another class", 1, 1 << 7, 52, true, 1000, 300, 1000},
		{"without Mana Control", 2, 1 << 7, 52, false, 1000, 300, 1000},
	} {
		target := &model.Char{Score: testScore(model.Score{MaxMP: 1000, CurMP: tc.mp})}
		if tc.active {
			target.Affects[0] = model.Affect{Type: 18, ExpiresAt: now.Add(time.Minute)}
		}
		drainManaControlAgain(&model.Char{Class: tc.class, LearnedSkill: tc.learned}, target, tc.skill, tc.spent, now)
		if got := playerCurMP(target); got != tc.to {
			t.Errorf("%s: MP=%d, want %d", tc.name, got, tc.to)
		}
	}
}

// The mount dies in the same hit. The new maximum MP then removes MP that Mana
// Control did not spend. Only the absorbed share counts for the second drain.
func TestManaControlDrainIgnoresTheMountDeath(t *testing.T) {
	w, caster, target, _ := newPvPCatalogFixture(t).duel(2, 1)
	w.mounts = model.MountCatalog{Types: map[int]model.MountStats{0: {MaxHP: 1000, RiderDamagePct: 50}}}
	caster.Char.LearnedSkill = 1<<7 | 1<<(52-48)
	target.Char.Equip[mountSlot] = model.Item{Index: 2360}
	mount := &target.Char.Equip[mountSlot]
	mount.SetMountHP(1)
	target.Char.Affects[0] = model.Affect{Type: 18, ExpiresAt: w.now().Add(time.Minute)}
	w.recalcPlayer(target.Char)
	const extra = 7000
	maximum := playerMaxMP(target.Char)
	target.Char.Score.CurMP = maximum + extra
	if target.Char.RuntimeScore != nil {
		target.Char.RuntimeScore.CurMP = maximum + extra
	}
	hp := playerCurHP(target.Char)
	if !pvpTestCast(t, w, caster, target, 52) {
		t.Fatal("the skill was rejected")
	}
	rider := hp - playerCurHP(target.Char)
	if target.Char.Equip[mountSlot].MountHP() != 0 || rider == 0 {
		t.Fatalf("the hit did not kill the mount: mount=%d rider=%d", target.Char.Equip[mountSlot].MountHP(), rider)
	}
	// The rider takes 20%. Mana Control pays 80%, two times.
	spent := maximum - playerCurMP(target.Char)
	if want := rider * 8; spent+10 < want || spent > want+10 {
		t.Fatalf("MP spent=%d, want about %d", spent, want)
	}
}
