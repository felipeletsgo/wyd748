package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

func TestCombatUsesInjectedRNG(t *testing.T) {
	attacker := &Player{Char: &model.Char{Name: "rng", Score: testScore(model.Score{})}}
	attacker.Char.Score.Attack = 1_000
	mob := &Mob{Def: &model.NPCDef{Score: &model.Score{
		Version: model.ScoreVersion, Defense: 100, Dex: 0,
	}}}

	wLow := inlineWorld(&World{rng: fixedRNG{value: 0}})
	wHigh := inlineWorld(&World{rng: fixedRNG{value: 10}})
	low := wLow.playerHitsMob(attacker, mob)
	attacker.AttackProgress = 0
	high := wHigh.playerHitsMob(attacker, mob)
	if low == high {
		t.Fatalf("damage ignored injected RNG: low=%d high=%d", low, high)
	}
}

func TestDropsUseInjectedRNG(t *testing.T) {
	def := &model.NPCDef{Score: &model.Score{Version: model.ScoreVersion, Level: 100},
		Carry: make([]model.Item, 64)}
	def.Carry[32] = model.Item{Index: 4011}
	mob := &Mob{Def: def, X: 10, Y: 10}
	newWorld := func(value int) (*World, *Player) {
		w := inlineWorld(&World{rng: fixedRNG{value: value}})
		w.dropRates[32] = 2
		p := &Player{Char: &model.Char{Name: "drop", Score: testScore(model.Score{})}}
		return w, p
	}

	wMiss, miss := newWorld(1)
	if got := wMiss.planMobDrops(miss, mob); len(got) != 0 {
		t.Fatalf("fixed miss RNG produced %d drops", len(got))
	}
	wHit, hit := newWorld(0)
	if got := wHit.planMobDrops(hit, mob); len(got) != 1 || hit.Char.Inv[0].Index != 4011 {
		t.Fatalf("fixed hit RNG did not materialize the drop: %#v", got)
	}
}

func TestMountInitializationUsesInjectedRNG(t *testing.T) {
	w := inlineWorld(&World{rng: fixedRNG{value: 20}})
	mount := model.Item{Index: model.MountBabyBase}
	if !w.initFreshMount(&mount) || mount.MountLongev() != 30 {
		t.Fatalf("mount longevity ignored injected RNG: %d", mount.MountLongev())
	}
}

func TestEquippedMountAcceptsOnlyCanonicalSlot(t *testing.T) {
	ch := &model.Char{}
	ch.Equip[0] = model.Item{Index: model.MountAdultBase}
	if mount, slot := equippedMount(ch); mount != nil || slot != -1 {
		t.Fatalf("mount in invalid slot was accepted: slot=%d mount=%#v", slot, mount)
	}
	ch.Equip[mountSlot] = ch.Equip[0]
	ch.Equip[0] = model.Item{}
	if mount, slot := equippedMount(ch); mount == nil || slot != mountSlot {
		t.Fatalf("canonical mount was not accepted: slot=%d mount=%#v", slot, mount)
	}
}

func TestAffectLifecycleUsesInjectedClock(t *testing.T) {
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	w := inlineWorld(&World{clock: newFakeClock(now)})
	ch := &model.Char{Name: "clock", Score: testScore(model.Score{})}
	rule := model.VolatileRule{AffectType: 30, AffectValue: 1, DurationUnits: 10}
	if got := w.applyVolatileBuff(ch, rule, model.Item{}); got != volatileBuffApplied {
		t.Fatalf("applyVolatileBuff=%d", got)
	}
	if want := now.Add(80 * time.Second); !ch.Affects[0].ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt=%v want %v", ch.Affects[0].ExpiresAt, want)
	}
}

func TestResurrectionUsesInjectedRNG(t *testing.T) {
	newDeadPlayer := func() *Player {
		ch := &model.Char{Name: "dead", Score: testScore(model.Score{
			Level: 399, MaxHP: 1_000, MaxMP: 500,
		})}
		(inlineWorld(&World{})).recalcPlayer(ch)
		setPlayerCurHP(ch, 0)
		setPlayerCurMP(ch, 0)
		return &Player{ID: 1, InWorld: true, Char: ch, Session: &net.Session{ID: 1}}
	}
	skill := model.SkillDef{Index: 99, MaxTarget: 1}

	// W2PP: rev < 40 revives in place with (rand%50+1) * (MaxHp+1)/100 HP.
	inPlace := newDeadPlayer()
	wInPlace := inlineWorld(&World{rng: fixedRNG{value: 0}, playersByID: map[uint16]*Player{1: inPlace}})
	got := wInPlace.applySupportSkill(inPlace, skillCastRequest{TargetID: inPlace.ID}, skill, 0)
	if wantHP := (playerMaxHP(inPlace.Char) + 1) / 100; len(got) != 1 ||
		got[0].recall || playerCurHP(inPlace.Char) != wantHP || playerCurMP(inPlace.Char) != 0 {
		t.Fatalf("in-place Resurrection: results=%v hp=%d mp=%d", got, playerCurHP(inPlace.Char), playerCurMP(inPlace.Char))
	}

	// rev >= 40 never fails: it asks for a recall and leaves the corpse to it.
	recalled := newDeadPlayer()
	wRecall := inlineWorld(&World{rng: fixedRNG{value: 99}, playersByID: map[uint16]*Player{1: recalled}})
	if got := wRecall.applySupportSkill(recalled, skillCastRequest{TargetID: recalled.ID}, skill, 0); len(got) != 1 ||
		!got[0].recall || playerCurHP(recalled.Char) != 0 {
		t.Fatalf("recall Resurrection: results=%v hp=%d", got, playerCurHP(recalled.Char))
	}
}
