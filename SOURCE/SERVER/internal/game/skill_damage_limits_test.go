package game

import (
	"math"
	"math/big"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestAcceptedMagicScoreDoesNotOverflow(t *testing.T) {
	now := time.Unix(1700000000, 0)
	w := &World{
		items: map[uint16]model.ItemDef{4200: premiumTestDef(4200, mountSlot)},
		clock: newFakeClock(now),
	}
	for _, class := range []struct {
		name string
		id   byte
	}{{"foema", 1}, {"beastmaster", 2}} {
		t.Run(class.name, func(t *testing.T) {
			ch := &model.Char{Class: class.id, Score: &model.Score{
				Version: model.ScoreVersion, NativeBaseStats: true,
				MagicAttack: model.MaxScoreValue, MagicAmp: model.MaxScoreValue,
			}}
			if err := ch.Score.Validate(); err != nil {
				t.Fatal(err)
			}
			skill := model.SkillDef{Index: int(class.id) * 24, InstanceType: 2, InstanceValue: 100}
			rng := func(int) int { return 0 }
			cap := int(model.MaxScoreValue)

			check := func(t *testing.T) {
				t.Helper()
				w.recalcPlayer(ch)
				if got := effectiveScore(ch).MagicAttack; got != model.MaxScoreValue {
					t.Errorf("derived magic attack = %d, want %d", got, model.MaxScoreValue)
				}
				base := w.baseSkillDamage(ch, skill)
				defender := &Mob{Def: bossTestNPC("defender", model.MaxScoreValue)}
				defender.Def.ClassInfo = 1
				defender.Def.Score.Defense = math.MaxUint32
				defense := effectiveMobElementalDefenseAt(defender, now)
				if got := skillFinalDamageWithRNG(base, defense, 0, rng); got != cap {
					t.Errorf("PvE damage = %d (base %d), want %d", got, base, cap)
				}
				if got := skillPvPFinalDamageForTargetWithRNG(base, cap, 0, 1, rng); got != cap {
					t.Errorf("PvP damage = %d (base %d), want %d", got, base, cap)
				}
			}
			t.Run("base-cap", check)
			ch.Equip[mountSlot] = model.Item{Index: 4200, ActivatedUnix: now.Unix(), ExpiresUnix: now.Add(time.Hour).Unix()}
			ch.LearnedSkill = 1 << 7
			t.Run("timed-mount-and-finisher", check)
		})
	}
}

func TestSkillBaseRetainsDefenseHeadroom(t *testing.T) {
	w := &World{}
	ch := &model.Char{Class: 1, Score: &model.Score{
		Version: model.ScoreVersion, NativeBaseStats: true, MagicAttack: model.MaxScoreValue,
	}}
	skill := model.SkillDef{Index: 24, InstanceType: 2, InstanceValue: 3}
	base := w.baseSkillDamage(ch, skill)
	const defense = 1_000_000_000
	wantBase := (int64(model.MaxScoreValue) + 3) * 5 / 4
	want := (wantBase - defense*3/2) * 90 / 100
	if got := skillPvPFinalDamageForTargetWithRNG(base, defense, 0, 1, func(int) int { return 0 }); int64(got) != want {
		t.Fatalf("PvP damage = %d (base %d), want %d", got, base, want)
	}
}

func TestScaleCombatValueMatchesWideInteger(t *testing.T) {
	for _, tc := range []struct{ value, multiplier, divisor int64 }{
		{1_000_003, 105, 100},
		{-11, 125, 100},
		{11, -125, 100},
		{2_000_000_001, 8_000_000_100, 100},
		{math.MaxInt64, math.MaxInt64, 100},
		{math.MinInt64, 1, 1},
		{math.MinInt64, -1, 1},
		{math.MinInt64, 2, 1},
	} {
		want := new(big.Int).Mul(big.NewInt(tc.value), big.NewInt(tc.multiplier))
		want.Quo(want, big.NewInt(tc.divisor))
		switch {
		case want.Cmp(big.NewInt(math.MaxInt64)) > 0:
			want.SetInt64(math.MaxInt64)
		case want.Cmp(big.NewInt(math.MinInt64)) < 0:
			want.SetInt64(math.MinInt64)
		}
		if got := scaleCombatValue(tc.value, tc.multiplier, uint64(tc.divisor)); got != want.Int64() {
			t.Errorf("scaleCombatValue(%d, %d, %d) = %d, want %s", tc.value, tc.multiplier, tc.divisor, got, want)
		}
	}
}
