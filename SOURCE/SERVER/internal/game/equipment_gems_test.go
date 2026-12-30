package game

import (
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPvPCatalogEquipmentSwapAppliesRefinementAndAncientBonuses(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	// The class balance can reduce a hit below the absorption under test.
	balance := pvpDamagePercent
	t.Cleanup(func() { pvpDamagePercent = balance })
	for class := range pvpDamagePercent {
		pvpDamagePercent[class] = [pvpDamageKinds]int64{100, 100, 100}
	}
	for _, gear := range []struct {
		name                         string
		class, skillID               int
		attackerItems, targetItems   []uint16
		firstSlot                    byte
		ancientPierce, ancientAbsorb int
		pierceDelta, absorbDelta     int
	}{
		{"Dwarfen Plate", 0, 8, []uint16{1191, 1194, 1197, 1200, 1203}, nil, 1, 0, 0, 280, 280},
		{"Mithril Robe", 1, 24, []uint16{1341, 1344, 1347, 1350, 1353}, nil, 1, 0, 0, 280, 280},
		{"Iron", 2, 48, []uint16{1476, 1479, 1482, 1485, 1488}, nil, 1, 0, 0, 280, 280},
		{"Field Combat", 3, 72, []uint16{1611, 1614, 1617, 1620, 1623}, nil, 1, 0, 0, 280, 280},
		{"Ancient weapons", 0, 8, []uint16{3702}, []uint16{3644}, 6, 100, 40, 40, 80},
	} {
		if gear.targetItems == nil {
			gear.targetItems = gear.attackerItems
		}
		t.Run(gear.name, func(t *testing.T) {
			for _, skillID := range []int{-1, gear.skillID} {
				t.Run(fmt.Sprintf("attack_%d", skillID), func(t *testing.T) {
					w, attacker, target, clock := fixture.duel(gear.class, gear.class)
					attacker.Char.Score.Attack += 4000
					attacker.Char.Score.MagicAttack += 4000
					w.recalcPlayer(attacker.Char)
					unequippedDefense := playerDefense(target.Char)
					equip := func(p *Player, ids []uint16, isAttacker bool) {
						t.Helper()
						for i, id := range ids {
							plain := byte(230 + 4*(i%2)) // Diamond at the same refinement.
							special := plain + 1         // Emerald.
							if !isAttacker {
								if gear.firstSlot == 6 {
									plain = 234 // The Ancient defender uses +11.
								}
								special = plain + 3 // Garnet.
							}
							*playerSlotOf(p, placeInv, byte(i)) = model.Item{Index: id, Eff: [6]byte{43, plain}}
							*playerSlotOf(p, placeInv, byte(i+5)) = model.Item{Index: id, Eff: [6]byte{43, special}}
							pvpSwapCatalogGear(t, w, p, byte(i), gear.firstSlot+byte(i))
						}
					}
					equip(attacker, gear.attackerItems, true)
					equip(target, gear.targetItems, false)
					if gear.firstSlot == 1 && playerDefense(target.Char) <= unequippedDefense {
						t.Fatal("equipping the armor set did not recalculate defense")
					}
					swapSet := func(p *Player, count int) {
						t.Helper()
						for i := range count {
							pvpSwapCatalogGear(t, w, p, byte(i+5), gear.firstSlot+byte(i))
						}
					}
					damage := func(pierce, absorb int) int {
						t.Helper()
						if got := w.equipmentGemBonuses(attacker.Char).forceDamage; got != pierce {
							t.Fatalf("equipped piercing=%d, want %d", got, pierce)
						}
						if got := w.equipmentGemBonuses(target.Char).absorbDamage; got != absorb {
							t.Fatalf("equipped absorption=%d, want %d", got, absorb)
						}
						setPlayerCurHP(target.Char, playerMaxHP(target.Char))
						before := playerCurHP(target.Char)
						if skillID < 0 {
							if !pvpTestSwing(t, w, attacker, target) {
								t.Fatal("physical attack was rejected")
							}
						} else if !pvpTestCast(t, w, attacker, target, skillID) {
							t.Fatalf("skill %d was rejected", skillID)
						}
						if hp := playerCurHP(target.Char); hp == 0 || hp >= before {
							t.Fatalf("expected nonlethal damage, HP %d -> %d", before, hp)
						}
						clock.Advance(time.Minute)
						drainPackets(attacker)
						drainPackets(target)
						return int(before - playerCurHP(target.Char))
					}
					baseline := damage(gear.ancientPierce, gear.ancientAbsorb)
					swapSet(attacker, len(gear.attackerItems))
					if got := damage(gear.ancientPierce+gear.pierceDelta, gear.ancientAbsorb); got != baseline+gear.pierceDelta {
						t.Fatalf("piercing damage=%d, want %d", got, baseline+gear.pierceDelta)
					}
					swapSet(target, len(gear.targetItems))
					if got := damage(gear.ancientPierce+gear.pierceDelta, gear.ancientAbsorb+gear.absorbDelta); got != baseline+gear.pierceDelta-gear.absorbDelta {
						t.Fatalf("combined damage=%d, want %d", got, baseline+gear.pierceDelta-gear.absorbDelta)
					}
					swapSet(attacker, len(gear.attackerItems))
					if got := damage(gear.ancientPierce, gear.ancientAbsorb+gear.absorbDelta); got != baseline-gear.absorbDelta {
						t.Fatalf("absorption damage=%d, want %d", got, baseline-gear.absorbDelta)
					}
					swapSet(target, len(gear.targetItems))
					if got := damage(gear.ancientPierce, gear.ancientAbsorb); got != baseline {
						t.Fatalf("damage after restoring original gear=%d, want %d", got, baseline)
					}
				})
			}
		})
	}
}

func pvpSwapCatalogGear(t *testing.T, w *World, p *Player, inventorySlot, equipSlot byte) {
	t.Helper()
	inventory := playerSlotOf(p, placeInv, inventorySlot)
	equipped := playerSlotOf(p, placeEquip, equipSlot)
	wantEquipped, wantInventory := *inventory, *equipped
	pvpTestFrame(t, w, p, wire.SwapItem(p.ID, placeInv, inventorySlot, placeEquip, equipSlot, 0))
	settleWrites(w)
	if *equipped != wantEquipped || *inventory != wantInventory {
		t.Fatalf("item %d did not swap into equipment slot %d", wantEquipped.Index, equipSlot)
	}
	drainPackets(p)
}

func TestEquipmentGemBonusesFromSpecialRefinement(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{
		100: {Index: 100, Pos: 2},
		101: {Index: 101, Pos: 4},
		102: {Index: 102, Pos: 8},
		103: {Index: 103, Pos: 16},
	}})
	ch := &model.Char{}
	ch.Equip[1] = model.Item{Index: 100, Eff: [6]byte{43, 230}} // Diamond +10
	ch.Equip[2] = model.Item{Index: 101, Eff: [6]byte{43, 235}} // Emerald +11
	ch.Equip[3] = model.Item{Index: 102, Eff: [6]byte{43, 240}} // Coral +12
	ch.Equip[4] = model.Item{Index: 103, Eff: [6]byte{43, 249}} // Garnet +14

	got := w.equipmentGemBonuses(ch)
	if got.dropPercent != 8 || got.expPercent != 2 || got.forceDamage != 80 ||
		got.absorbDamage != 200 {
		t.Fatalf("incorrect gem bonuses: %+v", got)
	}
}

func TestAncientGemBonusesBelowPlusTen(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{
		200: {Index: 200, Pos: 64, Grade: 5},
		201: {Index: 201, Pos: 64, Grade: 6},
		202: {Index: 202, Pos: 64, Grade: 7},
		203: {Index: 203, Pos: 64, Grade: 8},
	}})
	ch := &model.Char{}
	ch.Equip[1] = model.Item{Index: 200, Eff: [6]byte{43, 7}}
	ch.Equip[2] = model.Item{Index: 201, Eff: [6]byte{43, 7}}
	ch.Equip[3] = model.Item{Index: 202, Eff: [6]byte{43, 7}}
	ch.Equip[4] = model.Item{Index: 203, Eff: [6]byte{43, 7}}

	got := w.equipmentGemBonuses(ch)
	if got.dropPercent != 8 || got.expPercent != 2 || got.forceDamage != 40 ||
		got.absorbDamage != 40 {
		t.Fatalf("incorrect Ancient bonuses: %+v", got)
	}
}

func TestEquipmentGemBonusesIncludeNativeNecklaceSlot(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{
		640: {Index: 640, Grade: 6},
	}})
	ch := &model.Char{}
	ch.Equip[9] = model.Item{Index: 640, Eff: [6]byte{43, 234}}
	if got := w.equipmentGemBonuses(ch); got != (equipmentGemBonus{dropPercent: 8, forceDamage: 40}) {
		t.Fatalf("necklace gem bonus=%+v, want diamond drop bonus", got)
	}
}

func TestKRAncientWeaponsStackCatalogAndGemBonuses(t *testing.T) {
	w := inlineWorld(&World{items: reportTestCatalog(t).Items})
	p := &Player{Char: &model.Char{}}
	p.Char.Equip[6] = model.Item{Index: 3702, Eff: [6]byte{43, 231}} // Emerald Karicass +10
	if got := w.equipmentGemBonuses(p.Char).forceDamage; got != 140 {
		t.Fatalf("Karicass piercing=%d, want 60 catalog + 40 Ancient + 40 refinement", got)
	}
	p.Char.Equip[6] = model.Item{Index: 3644, Eff: [6]byte{43, 253}} // Garnet Cronus Saver +15
	if got := w.weaponCriticalDamage(p); got != 37 {
		t.Fatalf("Cronus Saver critical damage=%d, want 37", got)
	}
	if got := w.equipmentGemBonuses(p.Char).absorbDamage; got != 280 {
		t.Fatalf("Cronus Saver absorption=%d, want 40 Ancient + 240 refinement", got)
	}
	p.Char.Score = testScore(model.Score{Attack: 1000, Accuracy: 1000})
	target := &Player{Char: &model.Char{Score: testScore(model.Score{})}}
	roll := fixedRNG{value: 0}.Intn
	for _, hit := range []struct {
		critical bool
		attack   int
	}{{false, 1000}, {true, 1670}} {
		got := playerPhysicalFollowupHitPlayerWithRNG(p, target, false, hit.critical, w.weaponCriticalDamage(p), roll)
		want := uint32(hitDamageWithRNG(hit.attack, 0, 0, roll))
		if !got.Hit || got.Damage != want {
			t.Fatalf("critical=%t: hit=%+v, want %d damage", hit.critical, got, want)
		}
	}
}

// The official server clears the BM bit-17 absorption before gems, so the
// W2PP BM passive absorption is not applied.
func TestBeastMasterPassivesAddNoFlatDamageAbsorb(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{100: {Index: 100, Pos: 128}}})
	ch := &model.Char{Class: 2, Score: testScore(model.Score{Mastery: [4]uint32{0, 0, 59, 59}})}
	ch.RuntimeScore = testScore(*ch.Score)
	ch.Equip[7] = model.Item{Index: 100}
	for _, skill := range []int{65, 71} {
		ch.LearnedSkill = 1 << (skill - 48)
		if got := w.playerFlatDamageAbsorb(ch); got != 0 {
			t.Fatalf("skill %d absorb=%d, want 0", skill, got)
		}
	}
}

func TestGemDamageAbsorptionAndRewardHelpers(t *testing.T) {
	if got := addFlatDamage(100, 40); got != 140 {
		t.Fatalf("piercing=%d", got)
	}
	if got := addFlatDamage(0, 40); got != 0 {
		t.Fatalf("zero damage gained piercing: %d", got)
	}
	if got := addFlatDamage(maxScoreValue-10, 40); got != maxScoreValue {
		t.Fatalf("piercing did not cap damage: %d", got)
	}
	if got := absorbFlatDamage(100, 40); got != 60 {
		t.Fatalf("absorption=%d", got)
	}
	if got := absorbFlatDamage(20, 40); got != 1 {
		t.Fatalf("absorption should preserve minimum damage, got %d", got)
	}
	if got := applyPercentReward(10_000, 2); got != 10_200 {
		t.Fatalf("EXP Coral=%d", got)
	}
	if got := applyPercentReward(^uint32(0), 8); got != ^uint32(0) {
		t.Fatalf("reward clamp=%d", got)
	}
}

type pvpBonusEquipment struct {
	slot int
	item model.Item
	def  model.ItemDef
}

func pvpBonusGear(index uint16, slot, pos, grade int, sanc byte) pvpBonusEquipment {
	item := model.Item{Index: index}
	if sanc != 0 {
		item.Eff = [6]byte{43, sanc}
	}
	return pvpBonusEquipment{
		slot: slot,
		item: item,
		def:  model.ItemDef{Index: index, Pos: pos, Grade: grade},
	}
}

func runPvPBonusDamage(t *testing.T, fixture pvpCatalogFixture, attackerClass, targetClass, skillID int,
	attackerGear, targetGear []pvpBonusEquipment) uint32 {
	t.Helper()
	w, attacker, target, _ := fixture.duel(attackerClass, targetClass)
	// The duel fixture already recalculates scores. Attach gear afterward to isolate
	// the dynamically derived piercing and absorption from unrelated item stats.
	for _, gear := range append(append([]pvpBonusEquipment(nil), attackerGear...), targetGear...) {
		w.items[gear.item.Index] = gear.def
	}
	for _, gear := range attackerGear {
		attacker.Char.Equip[gear.slot] = gear.item
	}
	for _, gear := range targetGear {
		target.Char.Equip[gear.slot] = gear.item
	}
	// Keep every catalog skill nonlethal so HP loss reports the full PvP damage.
	target.Char.Score.MaxHP, target.Char.Score.CurHP = model.MaxScoreValue, model.MaxScoreValue
	target.Char.RuntimeScore.MaxHP, target.Char.RuntimeScore.CurHP = model.MaxScoreValue, model.MaxScoreValue
	before := playerCurHP(target.Char)
	if skillID < 0 {
		if !pvpTestSwing(t, w, attacker, target) {
			t.Fatal("physical PvP attack was rejected")
		}
	} else if !pvpTestCast(t, w, attacker, target, skillID) {
		t.Fatalf("PvP skill %d was rejected", skillID)
	}
	return before - playerCurHP(target.Char)
}

func TestPvPSetRefinementAndAncientPiercingAbsorptionAffectRealDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	emerald10 := pvpBonusGear(60001, 1, 2, 0, 231)
	emerald11 := pvpBonusGear(60002, 2, 4, 0, 235)
	garnet10 := pvpBonusGear(60003, 3, 8, 0, 233)
	garnet11 := pvpBonusGear(60004, 4, 16, 0, 237)
	ancientEmerald := pvpBonusGear(60005, 1, 2, 6, 0)
	ancientGarnet := pvpBonusGear(60006, 1, 2, 8, 0)
	ancientEmerald10 := pvpBonusGear(60007, 1, 2, 6, 231)
	ancientGarnet11 := pvpBonusGear(60008, 1, 2, 8, 237)
	karicass10 := pvpBonusEquipment{slot: 6, item: model.Item{Index: 3702, Eff: [6]byte{43, 231}}, def: fixture.catalog.Items[3702]}
	cronusSaver15 := pvpBonusEquipment{slot: 6, item: model.Item{Index: 3644, Eff: [6]byte{43, 253}}, def: fixture.catalog.Items[3644]}
	bonusCases := []struct {
		name         string
		attackerGear []pvpBonusEquipment
		targetGear   []pvpBonusEquipment
		wantDelta    int64
		physicalOnly bool // Catalog weapons also change a skill's base damage.
	}{
		{name: "set Emerald +10 piercing", attackerGear: []pvpBonusEquipment{emerald10}, wantDelta: 40},
		{name: "set Emerald +11 piercing", attackerGear: []pvpBonusEquipment{emerald11}, wantDelta: 80},
		{name: "set Emerald +10 and +11 stack piercing", attackerGear: []pvpBonusEquipment{emerald10, emerald11}, wantDelta: 120},
		{name: "set Garnet +10 absorption", targetGear: []pvpBonusEquipment{garnet10}, wantDelta: -40},
		{name: "set Garnet +11 absorption", targetGear: []pvpBonusEquipment{garnet11}, wantDelta: -80},
		{name: "set Garnet +10 and +11 stack absorption", targetGear: []pvpBonusEquipment{garnet10, garnet11}, wantDelta: -120},
		{name: "Ancient Emerald piercing", attackerGear: []pvpBonusEquipment{ancientEmerald}, wantDelta: 40},
		{name: "Ancient Garnet absorption", targetGear: []pvpBonusEquipment{ancientGarnet}, wantDelta: -40},
		{name: "Ancient Emerald plus +10 piercing", attackerGear: []pvpBonusEquipment{ancientEmerald10}, wantDelta: 80},
		{name: "Ancient Garnet plus +11 absorption", targetGear: []pvpBonusEquipment{ancientGarnet11}, wantDelta: -120},
		{name: "catalog Ancient Karicass +10 piercing stack", attackerGear: []pvpBonusEquipment{karicass10}, wantDelta: 140, physicalOnly: true},
		{name: "catalog Ancient Cronus Saver +15 absorption stack", targetGear: []pvpBonusEquipment{cronusSaver15}, wantDelta: -280, physicalOnly: true},
		{name: "set Emerald +10 versus Garnet +11", attackerGear: []pvpBonusEquipment{emerald10}, targetGear: []pvpBonusEquipment{garnet11}, wantDelta: -40},
		{name: "set Emerald +11 versus Garnet +10", attackerGear: []pvpBonusEquipment{emerald11}, targetGear: []pvpBonusEquipment{garnet10}, wantDelta: 40},
		{name: "stacked set Emerald and Garnet +10/+11", attackerGear: []pvpBonusEquipment{emerald10, emerald11}, targetGear: []pvpBonusEquipment{garnet10, garnet11}},
		{name: "Ancient Emerald +10 versus Ancient Garnet +11", attackerGear: []pvpBonusEquipment{ancientEmerald10}, targetGear: []pvpBonusEquipment{ancientGarnet11}, wantDelta: -40},
		{name: "catalog Ancient Karicass +10 versus Cronus Saver +15", attackerGear: []pvpBonusEquipment{karicass10}, targetGear: []pvpBonusEquipment{cronusSaver15}, wantDelta: -140, physicalOnly: true},
	}
	signatureSkills := [...]int{8, 24, 48, 72}
	for _, bonusCase := range bonusCases {
		for attackerClass, attackerName := range pvpTestClasses {
			for targetClass, targetName := range pvpTestClasses {
				for _, attack := range []struct {
					name    string
					skillID int
				}{{name: "physical", skillID: -1}, {name: "class skill", skillID: signatureSkills[attackerClass]}} {
					if bonusCase.physicalOnly && attack.skillID >= 0 {
						continue
					}
					t.Run(fmt.Sprintf("%s/%s/%s_vs_%s", bonusCase.name, attack.name, attackerName, targetName), func(t *testing.T) {
						baseline := runPvPBonusDamage(t, fixture, attackerClass, targetClass, attack.skillID, nil, nil)
						withBonus := runPvPBonusDamage(t, fixture, attackerClass, targetClass, attack.skillID,
							bonusCase.attackerGear, bonusCase.targetGear)
						wantDelta := bonusCase.wantDelta
						if attack.skillID >= 0 {
							wantDelta *= int64(skillHitCount(fixture.catalog.Skills[attack.skillID]))
						}
						if gotDelta := int64(withBonus) - int64(baseline); gotDelta != wantDelta {
							t.Fatalf("damage without/with bonus=%d/%d, delta=%d want %d",
								baseline, withBonus, gotDelta, wantDelta)
						}
					})
				}
			}
		}
	}
}

func TestPvPZeroDamageDoesNotCreateHitFromPiercing(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	piercing := pvpBonusGear(60009, 1, 2, 0, 235)
	absorption := pvpBonusGear(60010, 1, 2, 8, 253)
	for attackerClass, attackerName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_vs_%s", attackerName, targetName), func(t *testing.T) {
				w, attacker, target, _ := fixture.duel(attackerClass, targetClass)
				for _, gear := range []pvpBonusEquipment{piercing, absorption} {
					w.items[gear.item.Index] = gear.def
				}
				attacker.Char.Equip[piercing.slot] = piercing.item
				target.Char.Equip[absorption.slot] = absorption.item
				hp, mp := playerCurHP(target.Char), playerCurMP(target.Char)
				if got := w.resolvePlayerPvPDamage(attacker, target, 0, w.now()); got != 0 ||
					playerCurHP(target.Char) != hp || playerCurMP(target.Char) != mp {
					t.Fatalf("zero PvP damage became %d or changed target HP/MP (%d/%d)", got,
						playerCurHP(target.Char), playerCurMP(target.Char))
				}
			})
		}
	}
}

func TestPvPPiercingCapsAndAncientAbsorptionKeepsMinimumDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	piercing := pvpBonusGear(60011, 1, 2, 0, 235)
	absorption := pvpBonusGear(60012, 1, 2, 8, 253)
	for attackerClass, attackerName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_vs_%s", attackerName, targetName), func(t *testing.T) {
				w, attacker, target, _ := fixture.duel(attackerClass, targetClass)
				w.items[piercing.item.Index] = piercing.def
				attacker.Char.Equip[piercing.slot] = piercing.item
				if got := w.resolvePlayerPvPDamage(attacker, target, model.MaxScoreValue-10, w.now()); got != model.MaxScoreValue {
					t.Fatalf("piercing overflowed or failed to cap damage: %d", got)
				}

				w, attacker, target, _ = fixture.duel(attackerClass, targetClass)
				w.items[absorption.item.Index] = absorption.def
				target.Char.Equip[absorption.slot] = absorption.item
				if got := w.resolvePlayerPvPDamage(attacker, target, 100, w.now()); got != 1 {
					t.Fatalf("Ancient absorption did not preserve minimum damage: %d", got)
				}
			})
		}
	}
}

func TestPvPRefinementBonusesFollowEquippedCatalogItems(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	piercing := pvpBonusGear(60013, 1, 2, 0, 235)
	absorption := pvpBonusGear(60014, 2, 8, 0, 237)
	for attackerClass, attackerName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_vs_%s", attackerName, targetName), func(t *testing.T) {
				w, attacker, target, _ := fixture.duel(attackerClass, targetClass)
				const baseDamage = uint32(100)
				resolve := func() uint32 {
					t.Helper()
					return w.resolvePlayerPvPDamage(attacker, target, baseDamage, w.now())
				}
				if got := resolve(); got != baseDamage {
					t.Fatalf("unmodified PvP damage=%d, want %d", got, baseDamage)
				}

				w.items[piercing.item.Index] = piercing.def
				attacker.Char.Equip[piercing.slot] = piercing.item
				if got := resolve(); got != 180 {
					t.Fatalf("equipped Emerald +11 damage=%d, want 180", got)
				}

				attacker.Char.Equip[piercing.slot] = model.Item{}
				if got := resolve(); got != baseDamage {
					t.Fatalf("unequipped Emerald +11 damage=%d, want %d", got, baseDamage)
				}

				w.items[absorption.item.Index] = absorption.def
				target.Char.Equip[absorption.slot] = absorption.item
				if got := resolve(); got != 20 {
					t.Fatalf("equipped Garnet +11 damage=%d, want 20", got)
				}

				target.Char.Equip[absorption.slot] = model.Item{}
				if got := resolve(); got != baseDamage {
					t.Fatalf("unequipped Garnet +11 damage=%d, want %d", got, baseDamage)
				}

				target.Char.Equip[absorption.slot] = absorption.item
				delete(w.items, absorption.item.Index)
				if got := resolve(); got != baseDamage {
					t.Fatalf("Garnet +11 without catalog definition damage=%d, want %d", got, baseDamage)
				}
			})
		}
	}
}
