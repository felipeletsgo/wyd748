package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

var bossIndirectSources = []string{"summon", "poison", "lightning storm", "elemental stream"}

func TestBossShieldsAndThresholdsApplyToIndirectDamage(t *testing.T) {
	for _, source := range bossIndirectSources {
		t.Run(source, func(t *testing.T) {
			for _, absorbed := range []int{100, 50} {
				name := "partial"
				if absorbed == 100 {
					name = "full"
				}
				t.Run(name, func(t *testing.T) {
					w, mob, boss, clock := newBossTestWorld(t, testBossProfile(t), 1000)
					owner := addZonePlayer(w, 1, 2099, 2100, 1000)
					owner.Char.UID = "indirect-damage-owner"
					claimPlayers(w)
					w.indexPlayerCharacter(owner)
					owner.show(mob.ID)
					w.rng = fixedRNG{value: 0}
					w.gameplay = model.DefaultGameplayConfig()
					mob.HP = 610
					hit, rawDamage := bossIndirectHit(t, w, owner, mob, source)
					mob.Affects[0] = model.Affect{
						Type: bossShieldAffect, Value: absorbed, ExpiresAt: clock.Now().Add(time.Minute),
					}
					hit()
					wantHP := uint32(610) - rawDamage*uint32(100-absorbed)/100
					_, crossed := boss.crossedThresholds[60]
					if mob.HP != wantHP || boss.InCombat != (absorbed < 100) || crossed != (absorbed < 100) {
						t.Fatalf("boss HP=%d want=%d, combat=%v, crossed=%v",
							mob.HP, wantHP, boss.InCombat, crossed)
					}
				})
			}
		})
	}
}

func TestIndirectBossDeathSettlesOnceForOwner(t *testing.T) {
	for _, source := range bossIndirectSources {
		t.Run(source, func(t *testing.T) {
			w, mob, _, clock := newBossTestWorld(t, testBossProfile(t), 1000)
			owner := addZonePlayer(w, 1, 2099, 2100, 1000)
			owner.Char.UID = "indirect-kill-owner"
			claimPlayers(w)
			w.indexPlayerCharacter(owner)
			w.rng, w.gameplay = fixedRNG{value: 0}, model.DefaultGameplayConfig()
			mob.HP, mob.Def.Gold = 20, 11
			mob.Affects[0] = model.Affect{
				Type: bossShieldAffect, Value: 50, ExpiresAt: clock.Now().Add(time.Minute),
			}
			hit, _ := bossIndirectHit(t, w, owner, mob, source)

			hit()
			hit()

			if !mob.Dead || w.mobByID(mob.ID) != nil || w.bossFor(mob.ID) != nil ||
				owner.Char.Gold == 0 || w.store.(*craftStore).saves != 1 {
				t.Fatalf("expected one settled kill for the owner: HP=%d gold=%d writes=%d",
					mob.HP, owner.Char.Gold, w.store.(*craftStore).saves)
			}
		})
	}
}

func TestIndirectDamageCreditsCrystalOwner(t *testing.T) {
	for _, source := range bossIndirectSources {
		t.Run(source, func(t *testing.T) {
			w, mob, _, _ := newBossTestWorld(t, testBossProfile(t), 1000)
			w.UnregisterBoss(mob.ID)
			owner := addZonePlayer(w, 1, 2099, 2100, 1000)
			owner.Char.UID = "indirect-crystal-owner"
			claimPlayers(w)
			w.indexPlayerCharacter(owner)
			w.rng = fixedRNG{value: 0}
			mob.crystalRole = crystalLarge
			w.corruptedCrystal = &corruptedCrystal{
				live: map[uint16]*Mob{mob.ID: mob}, attackers: make(map[*Player]*model.Char),
			}
			hit, _ := bossIndirectHit(t, w, owner, mob, source)

			hit()

			if len(w.corruptedCrystal.attackers) != 1 || w.corruptedCrystal.attackers[owner] != owner.Char {
				t.Fatal("crystal damage did not retain the owner's character identity")
			}
		})
	}
}

func bossIndirectHit(t *testing.T, w *World, owner *Player, mob *Mob, source string) (func(), uint32) {
	t.Helper()
	now := w.now()
	settleWrites(w)
	switch source {
	case "summon":
		summon := criticalSummonFixture(w, owner)
		settleWrites(w)
		owner.CombatTargetID = mob.ID
		owner.show(summon.ID)
		return func() { w.tickSummonCombat(now); settleWrites(w) }, mobPhysicalHitMobAt(summon, mob, w.intn, now)
	case "poison":
		mob.Affects[1] = model.Affect{
			Type: 20, Value: 100, OwnerID: owner.ID, OwnerCharacterUID: owner.Char.UID,
			ExpiresAt: now.Add(time.Minute), NextTick: now,
		}
		w.activeMobs[mob.ID] = mob
		return func() { w.tickMobAffects(now, 0, 1); settleWrites(w) }, 100
	case "lightning storm":
		owner.Char.Class = 1
		owner.Char.Score.MagicAttack = 300
		applyScore(owner.Char)
		w.skills = map[int]model.SkillDef{33: {Index: 33, InstanceType: 2, InstanceValue: 100}}
		return func() { w.tickAreaDamageAffect(owner, &model.Affect{Type: 22}, 37); settleWrites(w) },
			w.lightningStormTickDamage(owner, mob, now)
	case "elemental stream":
		return func() { w.tickAreaDamageAffect(owner, &model.Affect{Type: 23, Value: 100}, 54); settleWrites(w) }, 100
	default:
		t.Fatalf("unknown damage source %q", source)
		return nil, 0
	}
}
