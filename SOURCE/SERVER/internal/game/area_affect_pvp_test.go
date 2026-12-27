package game

import (
	"encoding/binary"
	"maps"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestAreaAffectsUsePvPSkillAndRespectTargetRules(t *testing.T) {
	catalog := reportTestCatalog(t)
	terrain := pvpTestTerrain()
	for _, test := range []struct {
		name               string
		class, aura, pulse int
		radius             uint16
		damage             uint32
	}{
		{"LightningStorm", 1, 37, 33, 2, 43},
		{"ElementalStream", 2, 54, 52, 1, 82},
	} {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(test.name+"/"+targetName, func(t *testing.T) {
				caster, _ := networkedTestPlayer(1, "Caster", 2099, 2000)
				target, _ := networkedTestPlayer(2, "Enemy", 2099-test.radius, 2000)
				ally, _ := networkedTestPlayer(3, "Ally", 2099, 2001)
				safe, _ := networkedTestPlayer(4, "Safe", 2100, 2000)
				far, _ := networkedTestPlayer(5, "Far", 2099-test.radius-1, 2000)
				private, _ := networkedTestPlayer(6, "Private", 2099, 1999)
				guildMate, _ := networkedTestPlayer(7, "GuildMate", 2098, 2001)
				guildAlly, _ := networkedTestPlayer(8, "GuildAlly", 2098, 1999)
				target.Char.Class = byte(targetClass)
				players := []*Player{caster, target, ally, safe, far, private, guildMate, guildAlly}
				w := worldWithNetworkedPlayers(players...)
				clock := newFakeClock(time.Unix(1800000000, 0))
				w.clock, w.rng, w.terrain = clock, fixedRNG{}, terrain
				w.items, w.skills = catalog.Items, catalog.Skills
				caster.Char.Class, caster.Char.LearnedSkill = byte(test.class), 1<<uint(test.aura%24)
				caster.Char.Score.Int = 1000
				caster.Char.Score.Mastery = [4]uint32{200, 200, 200, 200}
				party := &Party{Members: []*Player{caster, ally}}
				caster.Party, ally.Party = party, party
				caster.Char.GuildID, guildMate.Char.GuildID, guildAlly.Char.GuildID = 1, 1, 2
				w.guilds.Guilds = []model.Guild{{ID: 1, Ally: 2}, {ID: 2}}
				instance := privateTestInstance("private-aura-target", private.ID)
				w.itemInstances = map[string]*ItemInstance{instance.RuntimeID: instance}
				for _, p := range players {
					p.Char.Score.MaxHP = 100000
					w.recalcPlayer(p.Char)
					setPlayerCurHP(p.Char, playerMaxHP(p.Char))
					setPlayerCurMP(p.Char, playerMaxMP(p.Char))
					p.PKMode = true
					p.show(caster.ID)
					caster.show(p.ID)
				}
				pkt := wire.SkillHit(caster.ID, caster.ID, caster.X, caster.Y, caster.X, caster.Y,
					0, 0, 0, 0, int16(test.aura), 5, 1)
				binary.LittleEndian.PutUint32(pkt[8:12], 1000)
				wire.FinishPacket(pkt, 1)
				if !wire.Decrypt(pkt) {
					t.Fatal("invalid aura cast")
				}
				w.handle(command{s: caster.Session, pkt: pkt})
				if activePlayerAffectAt(caster.Char, byte(w.skills[test.aura].TickType), clock.Now()) == nil {
					t.Fatal("aura was not applied")
				}
				caster.Char.Score.MagicAttack = 0
				caster.Char.RuntimeScore.Int = 300
				caster.Char.RuntimeScore.MagicAmp = 0
				caster.Char.RuntimeScore.Mastery = [4]uint32{}
				target.Char.RuntimeScore.Defense = 20
				target.Char.RuntimeScore.ResistThunder = 40
				target.Char.RuntimeScore.ResistFire = 40
				// At level 10, Thunderbolt and Anger of Gnom start at 225
				// and 418 damage. Subtract half of the 20 defense and apply the
				// 90% roll. Resistance 40 and the physical type both remove 10%.
				// The division by 4 and the class balance between players are last.
				expected := balancePvPDamage(caster.Char, pvpMagicSkill, test.damage)
				hp := playerCurHP(target.Char)
				mana, cooldown, attackAt := playerCurMP(caster.Char), caster.SkillReady[test.aura], caster.LastAttackAt
				for _, p := range players {
					drainPackets(p)
				}
				clock.Advance(8*time.Second - time.Millisecond)
				w.tickPlayerAffects(clock.Now())
				if playerCurHP(target.Char) != hp {
					t.Fatal("aura dealt damage before the pulse deadline")
				}
				clock.Advance(time.Millisecond)
				w.tickPlayerAffects(clock.Now())
				w.tickPlayerAffects(clock.Now())
				if damage := hp - playerCurHP(target.Char); damage != expected || target.LastAttackerID != caster.ID {
					t.Fatalf("PvP aura dealt %d, want %d from the caster", damage, expected)
				}
				for _, p := range players {
					if p != target && playerCurHP(p.Char) != playerMaxHP(p.Char) {
						t.Fatalf("pulse damaged ineligible player %s", p.Char.Name)
					}
				}
				for _, viewer := range []*Player{caster, target} {
					packet := requireSummonPacket(t, viewer, wire.OpAttackOne, wire.SceneField)
					if len(packet) == 60 && binary.LittleEndian.Uint32(packet[56:60]) == 0 {
						packet = requireSummonPacket(t, viewer, wire.OpAttackOne, wire.SceneField)
					}
					if len(packet) != 60 ||
						binary.LittleEndian.Uint16(packet[12:14]) != caster.ID ||
						binary.LittleEndian.Uint16(packet[24:26]) != uint16(test.pulse) ||
						binary.LittleEndian.Uint16(packet[44:46]) != target.ID ||
						binary.LittleEndian.Uint32(packet[56:60]) != expected || packet[28] != 254 {
						t.Fatalf("invalid aura pulse for %s: %x", viewer.Char.Name, packet)
					}
				}
				if playerCurMP(caster.Char) != mana || caster.SkillReady[test.aura] != cooldown ||
					!caster.SkillReady[test.pulse].IsZero() || caster.LastAttackAt != attackAt {
					t.Fatal("aura pulse changed mana or attack/cast cooldowns")
				}
				caster.PKMode = false
				clock.Advance(8 * time.Second)
				w.tickPlayerAffects(clock.Now())
				if playerCurHP(target.Char) != hp-expected {
					t.Fatal("aura continued to deal PvP damage after disabling PK")
				}
			})
		}
	}
}

func TestAreaAurasSkipPvPPulseWhenSkillDefinitionIsMissing(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, aura := range []struct {
		name                string
		class, skill, pulse int
	}{
		{"LightningStorm", 1, 37, 33},
		{"ElementalStream", 2, 54, 52},
	} {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(aura.name+"/"+targetName, func(t *testing.T) {
				w, caster, target, clock := fixture.duel(aura.class, targetClass)
				if !pvpTestCast(t, w, caster, caster, aura.skill) {
					t.Fatal("area aura was rejected")
				}
				w.skills = maps.Clone(w.skills)
				delete(w.skills, aura.pulse)
				for _, player := range []*Player{caster, target} {
					drainPackets(player)
				}
				hp, mana := playerCurHP(target.Char), playerCurMP(caster.Char)
				clock.Advance(8 * time.Second)
				w.tickPlayerAffects(clock.Now())
				if playerCurHP(target.Char) != hp || target.LastAttackerID != 0 || playerCurMP(caster.Char) != mana {
					t.Fatalf("missing pulse skill changed target HP/attacker or caster MP: %d/%d/%d",
						playerCurHP(target.Char), target.LastAttackerID, playerCurMP(caster.Char))
				}
			})
		}
	}
}

// An aura hit on a combat summon follows the division of the other direct hits.
func TestAreaAuraDividesDamageOnCombatSummons(t *testing.T) {
	skills := reportTestCatalog(t).Skills
	for name, skill := range map[string]int{"catalog": 37, "fallback": 37, "stream": 54} {
		damage := map[bool]uint32{}
		for _, summon := range []bool{false, true} {
			w, _, attacker, target := bmSummonPvPWorld(t, 2096)
			w.rng = fixedRNG{}
			if name == "catalog" {
				w.skills = skills
			}
			target.X, target.Y, target.HP = attacker.X, attacker.Y+1, 1_000_000
			target.Def.Score.MaxHP = target.HP
			if !summon {
				target.SummonerID, target.SummonKind = 0, 0
				delete(w.summons, target.ID)
			}
			w.registerMobSpatial(target)
			affect := &model.Affect{Type: 22, Level: 4000, ExpiresAt: w.now().Add(time.Minute)}
			w.tickAreaDamageAffectAt(attacker, affect, skill, w.now())
			damage[summon] = 1_000_000 - target.HP
		}
		if damage[false] < 100 || damage[true] != directPvPDamage(damage[false], 0, skill) {
			t.Errorf("%s: monster=%d summon=%d", name, damage[false], damage[true])
		}
	}
}
