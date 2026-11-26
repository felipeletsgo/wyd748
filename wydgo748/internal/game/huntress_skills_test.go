package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func huntressSkillChar(learned uint32) *model.Char {
	ch := &model.Char{Class: 3, LearnedSkill: learned, Score: testScore(model.Score{
		Level: 100, Str: 100, Attack: 500, Mastery: [4]uint32{0, 30, 60, 90},
	})}
	ch.RuntimeScore = testScore(*ch.Score)
	return ch
}

// The active 7.48 books define mastery and finisher ownership.
func TestHuntressSkillDamageUses748TreeOrder(t *testing.T) {
	w := &World{}
	knife := model.SkillDef{Index: 94, InstanceType: 1, InstanceValue: 35}
	// Capture mastery is 90, distinct from Trade 60 and Survival 30.
	if got := w.baseSkillDamage(huntressSkillChar(0), knife); got != 593 {
		t.Fatalf("Throwing Knife damage=%d, want 593", got)
	}
	if got := w.baseSkillDamage(huntressSkillChar(1<<(87-72)), knife); got != 593 {
		t.Fatalf("Trade finisher changed Capture damage=%d", got)
	}
	if got := w.baseSkillDamage(huntressSkillChar(1<<(95-72)), knife); got != 711 {
		t.Fatalf("Capture finisher damage=%d, want 711", got)
	}

	// Snick Attack is Capture; Hide in Shadow cannot boost it.
	snick := model.SkillDef{Index: 88, InstanceType: 1, InstanceValue: 12}
	plain := w.baseSkillDamage(huntressSkillChar(0), snick)
	if got := w.baseSkillDamage(huntressSkillChar(1<<(75-72)), snick); got != plain {
		t.Fatalf("Snick Attack with Hide in Shadow=%d, want %d", got, plain)
	}

	// Rapid Hit (7.48 skill 95) is server skill 79 and uses the attack score.
	rapid := model.SkillDef{Index: 95, InstanceType: 1}
	if got := w.baseSkillDamage(huntressSkillChar(0), rapid); got != 500 {
		t.Fatalf("Rapid Hit damage=%d, want attack 500", got)
	}
}

func TestHuntressAffectsFollowOfficialServer(t *testing.T) {
	now := time.Now()
	apply := func(learned uint32, affect model.Affect) *model.Score {
		ch := &model.Char{Class: 3, LearnedSkill: learned, Score: testScore(model.Score{
			Level: 100, Attack: 100, Defense: 100, MaxHP: 1000, MaxMP: 400,
			Mastery: [4]uint32{0, 0, 60, 0},
		})}
		affect.ExpiresAt = now.Add(time.Minute)
		ch.Affects[0] = affect
		(&World{}).applyAffectStats(ch)
		return effectiveScore(ch)
	}

	// Transfer Armor Class: AC - (Level/3 + 10); attack + Level/10 + Value,
	// plus 5 with the Survival finisher (7.48 bit 7).
	transfer := model.Affect{Type: 21, Level: 40}
	if e := apply(0, transfer); e.Attack != 104 || e.Defense != 77 {
		t.Fatalf("Transfer Armor Class=%+v", e)
	}
	if e := apply(1<<(79-72), transfer); e.Attack != 109 {
		t.Fatalf("Meditation with Survival finisher attack=%d, want 109", e.Attack)
	}
	if e := apply(1<<(95-72), transfer); e.Attack != 104 {
		t.Fatalf("Capture finisher changed Meditation attack=%d", e.Attack)
	}

	// Coin Armor: AC + Level/10 + Value, plus 100 with Spirit Change.
	coin := model.Affect{Type: 31, Level: 40, Value: 0}
	if e := apply(0, coin); e.Defense != 104 {
		t.Fatalf("Coin Armor defense=%d, want 104", e.Defense)
	}
	if e := apply(1<<(87-72), coin); e.Defense != 204 {
		t.Fatalf("Coin Armor with Spirit Change defense=%d, want 204", e.Defense)
	}

	// Spirit Change, mortal: MP/4 + (Special[2]+Level)/4 = 140 moves to HP + 750.
	if e := apply(0, model.Affect{Type: 38, Level: 40}); e.MaxHP != 1890 || e.MaxMP != 260 {
		t.Fatalf("Spirit Change HP=%d MP=%d, want 1890/260", e.MaxHP, e.MaxMP)
	}
}

func TestEnchantFrostPvPFromCatalog(t *testing.T) {
	catalog, terrain := reportTestCatalog(t), pvpTestTerrain()
	for _, test := range []struct {
		name           string
		bow, enchanted bool
		immune         bool
		hitSkill       int16
		roll           int
		wantSlow       bool
	}{
		{"physical", true, true, false, -1, 0, true},
		{"offensive-skill", true, true, false, 94, 0, true},
		{"proc-lost", true, true, false, -1, 1, false},
		{"miss", true, true, false, -1, 99, false},
		{"immune", true, true, true, -1, 0, false},
		{"no-buff", true, false, false, -1, 0, false},
		{"no-bow", false, true, false, -1, 0, false},
	} {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(test.name+"/"+targetName, func(t *testing.T) {
				caster, _ := networkedTestPlayer(1, "Huntress", 2090, 2000)
				target, _ := networkedTestPlayer(2, "Enemy", 2091, 2000)
				target.Char.Class = byte(targetClass)
				w := worldWithNetworkedPlayers(caster, target)
				clock := newFakeClock(time.Unix(1800000000, 0))
				w.clock, w.terrain, w.rng = clock, terrain, fixedRNG{value: test.roll}
				w.items, w.skills = catalog.Items, catalog.Skills
				caster.PKMode, target.PKMode = true, true
				caster.show(target.ID)
				target.show(caster.ID)
				caster.Char.Class, caster.Char.LearnedSkill = 3, (1<<(74-72))|(1<<(94-72))
				caster.Char.Score.Mastery[1] = 100
				if test.bow {
					caster.Char.Equip[6] = model.Item{Index: 816} // Small Bow
				}
				target.Char.Score.Dex, target.Char.Score.MaxHP = 1000, 100000
				for _, p := range []*Player{caster, target} {
					w.recalcPlayer(p.Char)
					setPlayerCurMP(p.Char, playerMaxMP(p.Char))
					setPlayerCurHP(p.Char, playerMaxHP(p.Char))
				}
				if test.roll == 99 {
					target.Char.RuntimeScore.Dex = 4000
				}
				send := func(pkt []byte, tick uint32) {
					binary.LittleEndian.PutUint32(pkt[8:12], tick)
					wire.FinishPacket(pkt, 1)
					if !wire.Decrypt(pkt) {
						t.Fatal("invalid combat packet")
					}
					w.handle(command{s: caster.Session, pkt: pkt})
				}
				if test.enchanted {
					send(wire.SkillHit(caster.ID, caster.ID, caster.X, caster.Y, caster.X, caster.Y,
						0, 0, 0, 0, enchantFrostSkill, 5, 1), 1000)
					if !hasActiveAffectAt(caster.Char, 27, clock.Now()) {
						t.Fatal("Enchant Frost did not cast")
					}
				}
				if test.immune {
					setAffectAt(target.Char, 19, 15, 100, 150, clock.Now())
				}
				clock.Advance(time.Second)
				hp, movement, attack := playerCurHP(target.Char), movementStepInterval(target), attackIntervalFor(target.Char)
				if test.hitSkill < 0 {
					send(wire.AttackHit(caster.ID, target.ID, caster.X, caster.Y, target.X, target.Y, 0, 0, 0, 0), 2000)
				} else {
					send(wire.SkillHit(caster.ID, target.ID, caster.X, caster.Y, target.X, target.Y,
						0, 0, 0, 0, test.hitSkill, 5, 1), 2000)
				}
				if (playerCurHP(target.Char) < hp) != (test.roll != 99) {
					t.Fatalf("unexpected combat hit result at accuracy %d", playerVersusPlayerAccuracy(caster.Char, target.Char))
				}
				slow := activePlayerAffectAt(target.Char, 1, clock.Now())
				if (slow != nil) != test.wantSlow {
					t.Fatalf("slow = %+v, want application %v", slow, test.wantSlow)
				}
				if test.wantSlow && (slow.Value != w.skills[36].AffectValue ||
					slow.ExpiresAt.Sub(clock.Now()) != 8*time.Second || slow.OwnerCharacterUID != caster.Char.UID ||
					movementStepInterval(target) <= movement || attackIntervalFor(target.Char) != attack) {
					t.Fatalf("PvP slow did not use the Blizzard affect: %+v", slow)
				}
				clock.Advance(8 * time.Second)
				w.tickPlayerAffects(clock.Now())
				if hasActiveAffectAt(target.Char, 1, clock.Now()) || movementStepInterval(target) != movement {
					t.Fatal("expired slow retained its movement penalty")
				}
			})
		}
	}
}
