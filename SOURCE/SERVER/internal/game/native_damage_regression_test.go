package game

import (
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func nativeDamageZeroRNG(int) int { return 0 }

func TestDoubleHitRepeatsFullPhysicalDamage(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Hunter", 100, 100)
	p.Char.RuntimeScore.Attack = 1000
	m := &Mob{Def: testNPCDef(model.Score{})}
	now := time.Unix(100, 0)
	roll := fixedRNG{value: 1}.Intn // 100% variance
	for _, speed := range []int{100, 201} {
		p.Char.RuntimeAttackSpeedPercent = speed
		first := playerPhysicalHitMobAt(p, m, 0, roll, now)
		next := playerPhysicalFollowupHitMobAt(p, m, first.Double, first.Critical, 0, roll, now)
		want := uint32(1000)
		if speed == 201 {
			want = 2000
		}
		if first.Double != (speed == 201) || first.Damage != want || next.Damage != want {
			t.Fatalf("speed %d: primary=%+v secondary=%+v, want %d each", speed, first, next, want)
		}
	}
}

func TestEffectiveMobElementalDefenseAppliesClassMultiplier(t *testing.T) {
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	regular := &Mob{Def: &model.NPCDef{ClassInfo: 0, Score: &model.Score{Defense: 100}}}
	classOne := &Mob{Def: &model.NPCDef{ClassInfo: 1, Score: &model.Score{Defense: 100}}}
	classOneWithDebuff := &Mob{
		Def:     &model.NPCDef{ClassInfo: 1, Score: &model.Score{Defense: 100}},
		Affects: [16]model.Affect{{Type: 12, Value: 20, ExpiresAt: now.Add(time.Minute)}},
	}

	if got := effectiveMobElementalDefenseAt(regular, now); got != 100 {
		t.Fatalf("regular elemental defense=%d, want 100", got)
	}
	if got := effectiveMobElementalDefenseAt(classOne, now); got != 150 {
		t.Fatalf("class-1 elemental defense=%d, want 150", got)
	}
	if got := effectiveMobElementalDefenseAt(classOneWithDebuff, now); got != 120 {
		t.Fatalf("debuffed class-1 elemental defense=%d, want 120", got)
	}
}

func TestCarbInvasorPhysicalDamageAgainst700Defense(t *testing.T) {
	for _, name := range []string{"Carb_Invasor@", "Carb_Invasor_"} {
		t.Run(name, func(t *testing.T) {
			defs, err := data.LoadNPCs("../../data/npcs/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			m := &Mob{ID: 1000, Def: &defs[0], X: 100, Y: 100, HP: defs[0].Score.MaxHP}
			p, _ := networkedTestPlayer(1, "Target", 101, 100)
			p.Char.RuntimeScore.Defense = 700
			w := worldWithNetworkedPlayers(p)
			w.registerMobSpatial(m)
			p.show(m.ID)
			for roll := 0; roll < 12; roll++ {
				w.rng = fixedRNG{value: roll}
				before := playerCurHP(p.Char)
				w.mobAttackPlayer(m, p, w.now())
				if lost := before - playerCurHP(p.Char); lost != 1 {
					t.Fatalf("roll %d: lost %d HP, want 1", roll, lost)
				}
			}
		})
	}
}

func TestMobPhysicalAttackReductionExpires(t *testing.T) {
	now := time.Unix(100, 0)
	m := &Mob{Def: testNPCDef(model.Score{Attack: 300, Level: 240, Str: 5, Dex: 80})}
	m.Affects[0] = model.Affect{Type: 10, Value: 100, ExpiresAt: now.Add(time.Second)}
	ch := &model.Char{Score: testScore(model.Score{Defense: 200})}
	if got := mobHitsPlayerAt(m, ch, nativeDamageZeroRNG, now); got != 99 {
		t.Fatalf("reduced attack damage = %d, want 99", got)
	}
	if got := mobHitsPlayerAt(m, ch, nativeDamageZeroRNG, now.Add(time.Second)); got != 198 {
		t.Fatalf("restored attack damage = %d, want 198", got)
	}
}

func TestMobPhysicalHitMobUsesNativeDamagePath(t *testing.T) {
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	attacker := &Mob{Def: testNPCDef(model.Score{Attack: 100, Level: 240, Str: 5, Dex: 80})}
	target := &Mob{Def: &model.NPCDef{Score: &model.Score{Defense: 20}}}

	got := mobPhysicalHitMobAt(attacker, target, nativeDamageZeroRNG, now)
	want := uint32(hitDamageWithRNG(100, 20, 0, nativeDamageZeroRNG))
	if got != want {
		t.Fatalf("monster physical damage=%d, want BASE_GetDamage result %d", got, want)
	}
	if got == 90 {
		t.Fatalf("monster physical damage still uses raw attack-defense/2 arithmetic: %d", got)
	}
}

func TestPlayerElementalSkillAppliesClassOneDefenseMultiplier(t *testing.T) {
	regular := skillPvPFinalDamageForTargetWithRNG(1_000, 100, 0, 0, nativeDamageZeroRNG)
	classOne := skillPvPFinalDamageForTargetWithRNG(1_000, 100, 0, 1, nativeDamageZeroRNG)
	if regular != 810 {
		t.Fatalf("regular PvP elemental damage=%d, want 810", regular)
	}
	if classOne != 765 {
		t.Fatalf("class-1 PvP elemental damage=%d, want 765", classOne)
	}
}
