package game

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

var pvpTestClasses = [...]string{"TransKnight", "Foema", "BeastMaster", "Huntress"}

const pvpTestStartUnix = 1_800_000_000

type pvpCatalogFixture struct {
	catalog model.Catalog
	terrain model.TerrainMap
}

func newPvPCatalogFixture(t *testing.T) pvpCatalogFixture {
	t.Helper()
	return pvpCatalogFixture{reportTestCatalog(t), pvpTestTerrain()}
}

func (f pvpCatalogFixture) duel(casterClass, targetClass int) (*World, *Player, *Player, *fakeClock) {
	caster, _ := networkedTestPlayer(1, "Caster", 2089, 2000)
	target, _ := networkedTestPlayer(2, "Target", 2090, 2000)
	caster.Char.Class, target.Char.Class = byte(casterClass), byte(targetClass)
	clock := newFakeClock(time.Unix(pvpTestStartUnix, 0))
	w := worldWithNetworkedPlayers(caster, target)
	w.clock, w.rng, w.terrain = clock, fixedRNG{}, f.terrain
	w.items, w.skills, w.store = f.catalog.Items, f.catalog.Skills, &craftStore{}
	w.nextMobID = firstMobID
	for _, p := range []*Player{caster, target} {
		p.Char.Evolution = "mortal"
		p.Char.LearnedSkill = (1 << 24) - 1 | 63<<25
		p.Char.Score.Level = maxMortalLevel
		p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = 700, 800, 750, 800
		p.Char.Score.Mastery = [4]uint32{255, 255, 255, 255}
		p.Char.Score.MaxHP, p.Char.Score.CurHP = 1_000_000, 1_000_000
		p.Char.Score.MaxMP, p.Char.Score.CurMP = 50_000, 50_000
		p.Char.Gold = 1_000_000
		p.PKMode = true
		w.recalcPlayer(p.Char)
		settleWrites(w)
		setPlayerCurHP(p.Char, playerMaxHP(p.Char))
		setPlayerCurMP(p.Char, playerMaxMP(p.Char))
	}
	caster.show(target.ID)
	target.show(caster.ID)
	return w, caster, target, clock
}

func pvpTestFrame(t *testing.T, w *World, caster *Player, pkt []byte) {
	t.Helper()
	stamp := uint32(w.now().Sub(time.Unix(pvpTestStartUnix, 0)).Milliseconds()) + 1000
	settleWrites(w)
	binary.LittleEndian.PutUint32(pkt[8:12], stamp)
	wire.FinishPacket(pkt, 1)
	if !wire.Decrypt(pkt) {
		t.Fatal("invalid PvP test frame")
	}
	w.handle(command{s: caster.Session, pkt: pkt})
	settleWrites(w)
	if caster.Session.IsClosed() {
		t.Fatalf("test session closed after %#x: %v", wire.ParseHeader(pkt).Type, caster.Session.CloseCause())
	}
}

func pvpTestCastAt(t *testing.T, w *World, caster, target *Player, id int, x, y uint16) bool {
	t.Helper()
	before := caster.SkillReady[id]
	if id == 73 {
		pvpTestFrame(t, w, caster, wire.IllusionMove(caster.ID, caster.X, caster.Y, x, y, 3))
		settleWrites(w)
	} else {
		pvpTestFrame(t, w, caster, wire.SkillHit(caster.ID, target.ID, caster.X, caster.Y, x, y,
			0, 0, 0, 0, int16(id), 5, 1))
		settleWrites(w)
	}
	return caster.SkillReady[id] != before
}

func pvpTestCast(t *testing.T, w *World, caster, target *Player, id int) bool {
	t.Helper()
	return pvpTestCastAt(t, w, caster, target, id, target.X, target.Y)
}

func pvpTestSwing(t *testing.T, w *World, caster, target *Player) bool {
	t.Helper()
	before := caster.LastAttackAt
	pvpTestFrame(t, w, caster, wire.AttackHit(caster.ID, target.ID, caster.X, caster.Y,
		target.X, target.Y, 0, 0, 0, 0))
	settleWrites(w)
	return caster.LastAttackAt != before
}

func TestPvPCatalogSkillsAcrossClasses(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id <= 102; id++ {
		skill, ok := fixture.catalog.Skills[id]
		if !ok {
			t.Fatalf("missing player catalog entry %d", id)
		}
		for casterClass, casterName := range pvpTestClasses {
			if id < 96 && casterClass != id/24 {
				continue
			}
			for targetClass, targetName := range pvpTestClasses {
				t.Run(fmt.Sprintf("%03d_%s/%s_vs_%s", id, skill.Name, casterName, targetName), func(t *testing.T) {
					w, caster, enemy, clock := fixture.duel(casterClass, targetClass)
					checkPvPCatalogSkill(t, w, caster, enemy, clock, skill)
				})
			}
		}
	}
}

func checkPvPCatalogSkill(t *testing.T, w *World, caster, enemy *Player, clock *fakeClock, skill model.SkillDef) {
	t.Helper()
	id := skill.Index
	recipient := enemy
	if skill.Aggressive == 0 {
		recipient = caster
	}
	x, y := recipient.X, recipient.Y
	switch id {
	case 25, 27, 29, 31, 42:
		if id == 31 {
			setPlayerCurHP(enemy.Char, 0)
		} else {
			setPlayerCurHP(enemy.Char, playerMaxHP(enemy.Char)/2)
		}
		mana := playerCurMP(caster.Char)
		if pvpTestCast(t, w, caster, enemy, id) || playerCurMP(caster.Char) != mana {
			t.Fatal("support cast accepted a non-member or consumed mana")
		}
		clock.Advance(time.Second)
		party := &Party{Members: []*Player{caster, enemy}}
		caster.Party, enemy.Party = party, party
		recipient, x, y = enemy, enemy.X, enemy.Y
		if id == 25 {
			setAffectAt(enemy.Char, 20, 25, 100, 10, w.now())
			settleWrites(w)
		}
	case 30:
		setPlayerCurHP(caster.Char, playerMaxHP(caster.Char)/2)
	case 56, 57, 58, 59, 60, 61, 62, 63:
		caster.Char.LearnedSkill &^= 255 << 8
		caster.Char.LearnedSkill |= 1 << uint(id-48)
	case 73:
		y += 3
	case 97:
		x = caster.X + 4
		enemy.X, enemy.Char.X = x, x
		w.updatePlayerSpatial(enemy)
		settleWrites(w)
		w.setGroundItemsForTest(
			&GroundItem{ID: 15001, Item: model.Item{Index: 746}, X: caster.X, Y: caster.Y},
		)
		settleWrites(w)
	case 98:
		w.npcs = []model.NPCDef{{Name: "Vinha", Tipo: model.TipoNPC,
			Score: testScore(model.Score{MaxHP: 500, CurHP: 500})}}
		recipient, x, y = caster, caster.X, caster.Y+2
	case 99:
		setPlayerCurHP(caster.Char, 0)
	}
	hp, mana, gold := playerCurHP(recipient.Char), playerCurMP(caster.Char), caster.Char.Gold
	enemyX, enemyY := enemy.X, enemy.Y
	castMastery := pvpSkillMastery(caster.Char, skill)
	castSaveMana := int(effectiveScore(caster.Char).SaveMana)
	castAt := w.now()
	settleWrites(w)
	accepted := pvpTestCastAt(t, w, caster, recipient, id, x, y)
	settleWrites(w)
	wantCast := skill.Passive == 0 && id != bargainSkill && id != 85 && id != 96
	if accepted != wantCast {
		t.Fatalf("cast accepted=%v, want %v", accepted, wantCast)
	}
	if !accepted {
		if playerCurMP(caster.Char) != mana || caster.Char.Gold != gold || playerCurHP(recipient.Char) != hp ||
			!caster.LastAttackAt.IsZero() {
			t.Fatal("rejected combat cast changed combat resources")
		}
		return
	}
	wantMP := mana - uint32(skillManaCost(skill, castMastery, castSaveMana))
	if id == 22 { // Explosion Bash retains 20% MP (50% with Celestial passive 0x100) per TMSRVIN.c:55037.
		wantMP = explosionBashRetainedMP(caster.Char, wantMP)
	}
	if id == 31 && hp == 0 { // Bless Revival also spends one tenth of base maximum MP on success.
		wantMP -= minU32(wantMP, caster.Char.Score.MaxMP/10)
	}
	wantMP = minU32(wantMP, playerMaxMP(caster.Char)) // Self buffs can lower the current MP ceiling.
	if got := playerCurMP(caster.Char); got != wantMP {
		t.Fatalf("accepted skill %d MP=%d, want %d after cast (before=%d cost=%d mastery=%d saveMana=%d)",
			id, got, wantMP, mana, skillManaCost(skill, castMastery, castSaveMana), castMastery, castSaveMana)
	}
	cooldown := skillCooldownDuration(skill)
	if id == 73 { // Illusion uses its dedicated 900 ms movement cooldown.
		cooldown = 900 * time.Millisecond
	}
	wantReady := castAt.Add(cooldown)
	if got := caster.SkillReady[id]; !got.Equal(wantReady) {
		t.Fatalf("accepted skill %d cooldown=%s, want ready at %s", id, got, wantReady)
	}
	if skill.Aggressive != 0 && id != 98 {
		if enemy.LastAttackerID != caster.ID {
			t.Fatal("accepted offensive skill did not reach its target")
		}
		if skill.InstanceType >= 1 && skill.InstanceType <= 5 && playerCurHP(enemy.Char) >= hp {
			t.Fatal("direct damage skill did not reduce HP")
		}
	}
	switch id {
	case 25:
		if hasActiveAffectAt(enemy.Char, 20, w.now()) {
			t.Fatal("Cure did not remove Poison")
		}
	case 27, 29, 31, 99:
		if playerCurHP(recipient.Char) <= hp {
			t.Fatal("accepted heal or resurrection failed to restore HP")
		}
	case 42:
		if enemy.X == enemyX && enemy.Y == enemyY {
			t.Fatal("Party Summon did not move its target")
		}
	case 56, 57, 58, 59, 60, 61, 62, 63:
		if len(w.summons) != 1 {
			t.Fatalf("summons=%d, want one", len(w.summons))
		}
		hp := playerCurHP(enemy.Char)
		caster.CombatTargetID = enemy.ID
		for range 5 {
			w.tickSummonCombat(w.now())
			settleWrites(w)
			clock.Advance(time.Second)
			drainPackets(caster)
			drainPackets(enemy)
		}
		if playerCurHP(enemy.Char) >= hp {
			t.Fatal("summon dealt no PvP damage")
		}
	case 73:
		if caster.X != x || caster.Y != y {
			t.Fatal("Illusion did not reach the authorized destination")
		}
	case 86:
		if caster.Char.Gold >= gold || !hasActiveAffectAt(caster.Char, 31, w.now()) {
			t.Fatal("Coin Armor did not charge gold and apply armor")
		}
	case 98:
		if len(w.sephiraObjects) != 1 {
			t.Fatal("Thorn Wall was not placed")
		}
	}
}

func TestPvPRejectsSignatureSkillsFromOtherClassesWithoutCosts(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	signatureSkills := [...]int{8, 24, 48, 72}
	for casterClass, casterName := range pvpTestClasses {
		for skillClass, skillID := range signatureSkills {
			if casterClass == skillClass {
				continue
			}
			t.Run(fmt.Sprintf("%s_cannot_cast_%s", casterName, pvpTestClasses[skillClass]), func(t *testing.T) {
				w, caster, target, _ := fixture.duel(casterClass, (casterClass+1)%len(pvpTestClasses))
				beforeHP, beforeMP, beforeGold := playerCurHP(target.Char), playerCurMP(caster.Char), caster.Char.Gold
				beforeAttack, beforeReady := caster.LastAttackAt, caster.SkillReady[skillID]
				if pvpTestCast(t, w, caster, target, skillID) {
					t.Fatalf("%s cast %s skill %d", casterName, pvpTestClasses[skillClass], skillID)
				}
				if playerCurMP(caster.Char) != beforeMP || caster.Char.Gold != beforeGold ||
					!caster.SkillReady[skillID].Equal(beforeReady) {
					t.Fatalf("foreign-class skill %d spent skill resources or started its cooldown", skillID)
				}
				if caster.LastAttackAt.Equal(beforeAttack) || playerCurHP(target.Char) >= beforeHP ||
					target.LastAttackerID != caster.ID {
					t.Fatalf("foreign-class skill %d failed to resolve as a normal PvP attack", skillID)
				}
			})
		}
	}
}

func TestPvPMixedCombatAcrossClassPairs(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	skills := [4]int{23, 34, 52, 94}
	for leftClass, leftName := range pvpTestClasses {
		for rightClass, rightName := range pvpTestClasses {
			t.Run(leftName+"_vs_"+rightName, func(t *testing.T) {
				for seed := 1; seed <= 4; seed++ {
					w, left, right, clock := fixture.duel(leftClass, rightClass)
					w.rng = rand.New(rand.NewSource(int64(seed + 10*leftClass + 100*rightClass)))
					players := [2]*Player{left, right}
					var swings, casts [2]int
					for range 20 {
						for i, p := range players {
							opponent := players[1-i]
							if pvpTestSwing(t, w, p, opponent) {
								swings[i]++
							}
						}
						clock.Advance(600 * time.Millisecond)
						for i, p := range players {
							opponent := players[1-i]
							if pvpTestSwing(t, w, p, opponent) {
								t.Fatalf("%s admitted a second swing at 600ms", pvpTestClasses[p.Char.Class])
							}
							id := skills[p.Char.Class]
							if !w.now().Before(p.SkillReady[id]) {
								if !pvpTestCast(t, w, p, opponent, id) {
									t.Fatalf("skill %d was blocked by the physical clock", id)
								}
								casts[i]++
							}
						}
						clock.Advance(300 * time.Millisecond)
						w.tickPlayerAffects(w.now())
						settleWrites(w)
						for _, p := range players {
							if playerCurHP(p.Char) == 0 {
								t.Fatal("duel fixture died")
							}
							setPlayerCurHP(p.Char, playerMaxHP(p.Char))
							drainPackets(p)
						}
					}
					if swings != [2]int{20, 20} || casts[0] == 0 || casts[1] == 0 {
						t.Fatalf("seed=%d physical=%v skill=%v", seed, swings, casts)
					}
				}
			})
		}
	}
}
