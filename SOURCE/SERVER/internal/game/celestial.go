package game

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	idealStoneItem            = uint16(model.CelestialIdealStoneItem)
	mysteriousStoneItem       = uint16(4148)
	furyStoneItem             = uint16(3020)
	arcanaCytheraItem         = uint16(3507)
	celestialSoulBit          = uint32(1 << 30)
	celestialSpecialMask      = uint32(0xFF000000)
	cytheraEquipSlot          = 1
	celestialFuryUnlockChance = 60
	celestialArcanaChance     = 30
	celestialFaceType         = byte(3)
	subCelestialFaceType      = byte(4)
	subCelestialFameCost      = model.SubCelestialFameCost
)

var cityBounds = [...]struct{ minX, minY, maxX, maxY uint16 }{
	{2052, 2052, 2171, 2163}, // Armia
	{2432, 1672, 2675, 1767}, // Azran
	{2448, 1966, 2476, 2024}, // Erion
	{3605, 3090, 3690, 3260}, // Niflheim
	{1036, 1700, 1072, 1760}, // Noatum
}

func inNativeCity(x, y uint16) bool {
	for _, city := range cityBounds {
		if x >= city.minX && x <= city.maxX && y >= city.minY && y <= city.maxY {
			return true
		}
	}
	return false
}

func celestialArchTier(level uint32) byte {
	// WYD KR level bands converted from displayed to internal protocol levels:
	// 356-370, 371-380, 381-398, 399, and 400.
	switch {
	case level >= 399:
		return 5
	case level == 398:
		return 4
	case level >= 380:
		return 3
	case level >= 370:
		return 2
	case level >= model.CelestialMinimumArchLevel:
		return 1
	default:
		return 0
	}
}

// grantLevel90Cythera places the second Cythera the Celestial receives when it
// unlocks level 90. It matches the equipped Cythera, so the two can be
// refined to +9 and composed to +10 at Aylin. It fails with a full inventory.
func grantLevel90Cythera(ch *model.Char) bool {
	index := ch.Equip[1].Index
	if index < 3500 || index > 3502 {
		index = celestialCytheraForTier(ch.CelestialArchTier)
	}
	slot := firstFreeVisibleInventorySlot(ch)
	if index == 0 || slot < 0 {
		return false
	}
	cythera, err := materializeItem(model.Item{Index: index})
	if err != nil {
		return false
	}
	ch.Inv[slot] = cythera
	return true
}

func celestialCytheraForTier(tier byte) uint16 {
	switch tier {
	case 1, 2:
		return 3500
	case 3, 4:
		return 3501
	case 5:
		return 3502
	default:
		return 0
	}
}

func newCelestialScore(class byte, previous *model.Score) *model.Score {
	if class > 3 {
		class = 0
	}
	natural := baseClassStats[class]
	score := &model.Score{
		Version: model.ScoreVersion, NativeBaseStats: true,
		// Normal Ideal Stone branch (isHardCore=0) in WYD 7.48.
		Attack: 488, Defense: 954,
		MaxHP: uint32(baseClassHPMP[class][0]),
		MaxMP: uint32(baseClassHPMP[class][1]),
		Str:   uint32(natural[0]), Int: uint32(natural[1]),
		Dex: uint32(natural[2]), Con: uint32(natural[3]),
		MasterPts: 855,
	}
	if previous != nil {
		score.AttackRun = previous.AttackRun
		score.Merchant = previous.Merchant
		score.RegenHP = previous.RegenHP
		score.RegenMP = previous.RegenMP
		score.Range = previous.Range
	}
	score.CurHP, score.CurMP = score.MaxHP, score.MaxMP
	return score
}

// markCelestialFace projects the two face-item bytes used by the 7.48 client
// to distinguish Mortal/Arch/Celestial/Sub. Evolution remains authoritative;
// omitting EFV2 would display the previous evolution despite correct server stats.
func markCelestialFace(face *model.Item, evolution string) {
	if face == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(evolution)) {
	case "celestial":
		face.Eff[3] = celestialFaceType
	case "subcelestial":
		face.Eff[3] = subCelestialFaceType
	default:
		return
	}
	face.Eff[5] = byte(face.Index)
}

func celestialTransformationActive(ch *model.Char, now time.Time) bool {
	if ch == nil {
		return false
	}
	for i := range ch.Affects {
		affect := ch.Affects[i]
		if (affect.Type == 16 || affect.Type == affectFaceTransform) &&
			affect.ExpiresAt.After(now) {
			return true
		}
	}
	return false
}

func celestialInventoryHasItem(ch *model.Char, index uint16) bool {
	if ch == nil || index == 0 {
		return false
	}
	for i := 0; i < model.PlayerCarrySlots; i++ {
		if ch.Inv[i].Index == index {
			return true
		}
	}
	return false
}

func activeCelestialForm(ch *model.Char) model.CelestialForm {
	return model.CelestialForm{
		Evolution: ch.Evolution, Class: ch.Class, Face: ch.Equip[0],
		Score: ch.Score, Exp: ch.Exp, LearnedSkill: ch.LearnedSkill,
		SecondaryLearnedSkill: ch.SecondaryLearnedSkill,
		ShortSkill:            ch.ShortSkill, Affects: itemBuffsRemoved(ch.Affects),
	}
}

// Consumable buffs (potions, food, Sephira...) record their source item and
// belong to the character, not to a Celestial form: they survive Celestial
// creation and form changes, while skill buffs stay with their form.
func itemBuffsRemoved(affects [16]model.Affect) [16]model.Affect {
	for i := range affects {
		if affects[i].SourceItemIndex != 0 {
			affects[i] = model.Affect{}
		}
	}
	return affects
}

func itemBuffsOnly(affects [16]model.Affect) [16]model.Affect {
	for i := range affects {
		if affects[i].SourceItemIndex == 0 {
			affects[i] = model.Affect{}
		}
	}
	return affects
}

func dropExpiredAffects(affects [16]model.Affect, now time.Time) [16]model.Affect {
	for i := range affects {
		if affects[i].Type != 0 && !affects[i].ExpiresAt.After(now) {
			affects[i] = model.Affect{}
		}
	}
	return affects
}

func carryItemBuffs(target *[16]model.Affect, source [16]model.Affect) bool {
	merged := *target
	for i, buff := range source {
		if buff.Type == 0 || buff.SourceItemIndex == 0 {
			continue
		}
		slot := -1
		if buff.Type != affectSoulLimit {
			for j := range merged {
				if merged[j].Type == buff.Type {
					slot = j
					break
				}
			}
		}
		if slot < 0 && i < len(merged)-1 && merged[i].Type == 0 {
			slot = i
		}
		for j := 0; slot < 0 && j < len(merged)-1; j++ { // Prefer to leave slot 15 free for Soul Limit.
			if merged[j].Type == 0 {
				slot = j
			}
		}
		if slot < 0 && merged[len(merged)-1].Type == 0 {
			slot = len(merged) - 1
		}
		if slot < 0 {
			return false
		}
		merged[slot] = buff
	}
	*target = merged
	return true
}

func loadCelestialForm(ch *model.Char, form model.CelestialForm, now ...time.Time) bool {
	itemBuffs := itemBuffsOnly(ch.Affects)
	affects := itemBuffsRemoved(form.Affects)
	if len(now) > 0 && !now[0].IsZero() {
		itemBuffs = dropExpiredAffects(itemBuffs, now[0])
		affects = dropExpiredAffects(affects, now[0])
	}
	if !carryItemBuffs(&affects, itemBuffs) {
		return false
	}
	ch.Evolution, ch.Class, ch.Equip[0] = form.Evolution, form.Class, form.Face
	ch.Score, ch.Exp, ch.LearnedSkill = form.Score, form.Exp, form.LearnedSkill
	ch.SecondaryLearnedSkill = form.SecondaryLearnedSkill
	ch.ShortSkill, ch.Affects = form.ShortSkill, affects
	ch.RuntimeScore = nil
	return true
}

func (w *World) syncCelestialPlayer(p *Player) {
	if p == nil || p.Char == nil || p.Session == nil {
		return
	}
	markCelestialFace(&p.Char.Equip[0], p.Char.Evolution)
	w.recalcPlayer(p.Char)
	filterShortSkills(p.Char)
	// Face controls appearance. Install the skill class before learned skills.
	p.Session.Send(wire.SendItem(p.ID, placeEquip, 0, wire.CharacterFaceItem(*p.Char)))
	w.advanceForm(p)
	p.Session.Send(w.formBar(p))
	p.Session.Send(playerScorePacket(p))
	p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	p.Session.Send(playerAffectsPacket(p))
	equip := clientEquipProjection(p.Char)
	owner := wire.SelfEquip(p.ID, equip[:])
	view := playerAppearancePacket(p)
	same := bytes.Equal(owner, view)
	p.Session.Send(owner)
	w.syncPlayerVitals(p)
	w.sendToPlayerViewProtocol(p, func(observer *Player) []byte {
		if observer == p && same {
			return nil
		}
		return bytes.Clone(view)
	})
	w.updatePartyMember(p)
}

func sendOwnerEquipSlot(p *Player, slot byte) {
	if p == nil || p.Char == nil || p.Session == nil || int(slot) >= len(p.Char.Equip) {
		return
	}
	p.Session.Send(wire.SendItem(p.ID, placeEquip, slot, p.Char.Equip[slot]))
}

// craftIdealStoneAtKing implements the first WYD 7.48 KingDom branch.
// The king, not Odin, consumes four inventory Secret Stones, equipped Eternal,
// and equipped Sephirot. Arch uses an Ideal to ascend; Celestial uses another
// to create its alternate SubCelestial form.
func (w *World) craftIdealStoneAtKing(s *net.Session, p *Player) bool {
	if p == nil || p.Char == nil ||
		!advancedEvolution(p.Char, archEvolution, "celestial", "subcelestial") ||
		p.Char.Equip[10].Index != 1742 {
		return false
	}
	if _, ok := archClassFromSefirot(p.Char.Equip[sefirotSlot]); !ok {
		return false
	}
	for stone := uint16(5334); stone <= 5337; stone++ {
		if !celestialInventoryHasItem(p.Char, stone) {
			return false
		}
	}
	if w.criticalWrites != nil {
		w.admitIdealStoneCraft(p)
		return true
	}

	snapshot := cloneCharacterState(p.Char)
	for stone := uint16(5334); stone <= 5337; stone++ {
		if !consumeInventoryItem(p.Char, stone, 1) {
			*p.Char = snapshot
			return true
		}
	}
	consumeOne(&p.Char.Equip[10])
	consumeOne(&p.Char.Equip[sefirotSlot])

	ideal, err := materializeItem(model.Item{Index: idealStoneItem})
	if err != nil {
		*p.Char = snapshot
		s.Send(wire.MessagePanel(w.msg("_WG_Ideal_Stone_Could_Not_Created")))
		return true
	}
	target := addToInv(p.Char, ideal)
	if target < 0 {
		*p.Char = snapshot
		s.Send(wire.MessagePanel(w.msg("_WG_Inventory_Full_Nothing_Was_Consumed")))
		return true
	}
	if err := w.saveAccount(p.Account); err != nil {
		*p.Char = snapshot
		log.Printf("[#%d] save Ideal Stone composition: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nothing_Was_Consumed")))
		return true
	}
	w.resendInventory(p)
	s.Send(wire.SendItem(p.ID, placeEquip, 10, p.Char.Equip[10]))
	s.Send(wire.SendItem(p.ID, placeEquip, sefirotSlot, p.Char.Equip[sefirotSlot]))
	s.Send(wire.MessagePanel(w.msg("_WG_Ideal_Stone_Was_Created_Successfully")))
	log.Printf("[#%d] Ideal Stone created inv[%d]", s.ID, target)
	return true
}

func (w *World) useCelestialIdeal(s *net.Session, p *Player, item *model.Item, slot byte) {
	if w.criticalTradeReserved(p) {
		return
	}
	if w.criticalWrites != nil {
		w.admitCelestialConsumable(p, slot, "celestial_ideal")
		return
	}
	if p == nil || p.Char == nil || item == nil || item.Index != idealStoneItem {
		return
	}
	if celestialTransformationActive(p.Char, w.now()) {
		s.Send(wire.MessagePanel(w.msg("_WG_Ideal_Stone_Cannot_Used_While_Transformed")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	ch := p.Char
	switch strings.ToLower(strings.TrimSpace(ch.Evolution)) {
	case archEvolution:
		w.createCelestial(s, p, item, slot)
	case "celestial":
		w.createSubCelestial(s, p, item, slot)
	default:
		s.Send(wire.MessagePanel(w.msg("_WG_There_No_Celestial_Quest_Available_Character")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
	}
}

func (w *World) createCelestial(s *net.Session, p *Player, item *model.Item, slot byte) {
	if w.criticalTradeReserved(p) {
		return
	}
	if w.criticalWrites != nil {
		w.admitCelestialConsumable(p, slot, "celestial_ideal")
		return
	}
	ch := p.Char
	if ch.Score == nil || ch.Score.Level < model.CelestialMinimumArchLevel {
		s.Send(wire.MessagePanel(w.msg("_WG_Arch_Must_Level_Or_Higher")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if ch.ArchMortalLevel < model.CelestialMinimumMortalLevel {
		s.Send(wire.MessagePanel(w.msg("_WG_Respective_Mortal_Must_Level")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if ch.Equip[cytheraEquipSlot].Index != 0 {
		s.Send(wire.MessagePanel(w.msg("_WG_Remove_Helmet_Before_Celestial")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	tier := celestialArchTier(ch.Score.Level)
	cytheraIndex := celestialCytheraForTier(tier)
	if tier == 0 || cytheraIndex == 0 {
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	cythera, err := materializeItem(model.Item{Index: cytheraIndex})
	if err != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Cythera_Could_Not_Created")))
		return
	}
	snapshot := cloneCharacterState(ch)
	ch.CelestialArchTier = tier
	ch.CelestialLevel40Unlocked = false
	ch.CelestialLevel90Unlocked = false
	ch.CelestialCytheraTier = 0
	ch.CelestialArcana = false
	ch.AlternateCelestial = nil
	ch.Evolution = "celestial"
	markCelestialFace(&ch.Equip[0], ch.Evolution)
	ch.Exp = 0
	ch.Score = newCelestialScore(ch.Class, snapshot.Score)
	ch.Score.Defense = celestialBaseDefense(snapshot.ArchCrystals)
	ch.RuntimeScore = nil
	ch.LearnedSkill = celestialSoulBit
	ch.SecondaryLearnedSkill = 0
	ch.ShortSkill = emptyShortSkills()
	ch.Affects = itemBuffsOnly(ch.Affects) // potion buffs survive the conversion
	ch.Equip[cytheraEquipSlot] = cythera
	kingdom := model.KingdomFromCape(snapshot.Equip[model.CapeSlot].Index)
	cape, _ := model.KingdomCapeAtTier(model.CapeTierMaster, kingdom)
	if snapshot.Equip[model.CapeSlot].UID != "" {
		// Native code clears the previous cape before granting Master. Preserve
		// server economic identity, but do not carry Arch refinement or effects.
		ch.Equip[model.CapeSlot] = model.Item{
			Index: cape,
			UID:   snapshot.Equip[model.CapeSlot].UID,
		}
	} else {
		ch.Equip[model.CapeSlot], err = materializeItem(model.Item{Index: cape})
		if err != nil {
			*ch = snapshot
			return
		}
	}
	consumeOne(item)
	syncProgression(ch)
	w.recalcPlayer(ch)
	setPlayerCurHP(ch, playerMaxHP(ch))
	setPlayerCurMP(ch, playerMaxMP(ch))
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		*ch = snapshot
		log.Printf("[#%d] save Celestial creation: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Ideal_Stone_Was_Not")))
		return
	}
	s.Send(wire.MessagePanel(w.msg("_WG_Character_Now_Celestial_Re_Enter_From")))
	announcement := fmt.Sprintf("The character %s has become Celestial!", ch.Name)
	w.broadcastPanel(w.tr(announcement))
	log.Printf("[#%d] Celestial created archTier=%d cythera=%d", s.ID, tier, cytheraIndex)
	w.returnToCharacterSelectionAfterCommittedChange(p, "Celestial creation")
}

func (w *World) createSubCelestial(s *net.Session, p *Player, item *model.Item, slot byte) {
	if w.criticalTradeReserved(p) {
		return
	}
	if w.criticalWrites != nil {
		w.admitCelestialConsumable(p, slot, "celestial_ideal")
		return
	}
	ch := p.Char
	if ch.AlternateCelestial != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_SubCelestial_Has_Already_Been_Created")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if ch.Score == nil || ch.Score.Level < model.SubCelestialMinimumLevel {
		s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Must_Level_Or_Higher")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if counterBalance(p, fameCounter) < subCelestialFameCost {
		s.Send(wire.MessagePanel(w.msg("_WG_Fame_Required_Create_SubCelestial")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	subClass, ok := archClassFromSefirot(ch.Equip[sefirotSlot])
	if !ok {
		s.Send(wire.MessagePanel(w.msg("_WG_Equip_SubCelestial_Class_Sefirot")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	mystery := model.Item{Index: mysteriousStoneItem}
	setItemAmount(&mystery, 10)
	mystery, err := materializeItem(mystery)
	if err != nil {
		return
	}
	snapshot := cloneCharacterState(ch)
	oldCounters := copyCounters(p)
	subFace := ch.Equip[0]
	bodyBase := int(subFace.Index) - int(ch.Class)
	if bodyBase < 0 {
		s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Face_Invalid")))
		return
	}
	subFace.UID = ""
	subFace.Index = uint16(bodyBase + subClass)
	markCelestialFace(&subFace, "subcelestial")
	subFace, err = materializeItem(subFace)
	if err != nil {
		return
	}
	ch.AlternateCelestial = &model.CelestialForm{
		Evolution: "subcelestial", Class: byte(subClass), Face: subFace,
		Score:        newCelestialScore(byte(subClass), ch.Score),
		LearnedSkill: ch.LearnedSkill & celestialSpecialMask,
		ShortSkill:   emptyShortSkills(),
	}
	ch.AlternateCelestial.Score.Defense = celestialBaseDefense(ch.ArchCrystals)
	consumeOne(item)
	ch.Equip[sefirotSlot] = model.Item{}
	target := addToInv(ch, mystery)
	if target < 0 {
		*ch = snapshot
		p.SpecialCoins = oldCounters
		s.Send(wire.MessagePanel(w.msg("_NN_CarryFull")))
		return
	}
	if !spendCounters(p, map[string]uint32{fameCounter: subCelestialFameCost}) {
		*ch = snapshot
		p.SpecialCoins = oldCounters
		s.Send(wire.MessagePanel(w.msg("_WG_Fame_Required_Create_SubCelestial")))
		return
	}
	syncProgression(ch)
	w.recalcPlayer(ch)
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		*ch = snapshot
		p.SpecialCoins = oldCounters
		log.Printf("[#%d] save SubCelestial creation: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nothing_Was_Consumed")))
		return
	}
	s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
	s.Send(wire.SendItem(p.ID, placeInv, byte(target), ch.Inv[target]))
	s.Send(wire.SendItem(p.ID, placeEquip, sefirotSlot, ch.Equip[sefirotSlot]))
	w.syncCelestialPlayer(p)
	s.Send(wire.MessagePanel(w.msg("_WG_SubCelestial_Has_Been_Created_Use_Mysterious")))
	log.Printf("[#%d] SubCelestial created class=%d", s.ID, subClass)
}

func (w *World) useMysteriousStone(s *net.Session, p *Player, item *model.Item, slot byte) {
	if w.criticalTradeReserved(p) {
		return
	}
	if w.criticalWrites != nil {
		w.admitCelestialConsumable(p, slot, "celestial_switch")
		return
	}
	if p == nil || p.Char == nil || item == nil || item.Index != mysteriousStoneItem {
		return
	}
	ch := p.Char
	if ch.AlternateCelestial == nil || !isCelestialEvolution(ch) {
		s.Send(wire.MessagePanel(w.msg("_WG_Character_Has_No_Alternate_Celestial_Form")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if !inNativeCity(p.X, p.Y) {
		s.Send(wire.MessagePanel(w.msg("_WG_Mysterious_Stone_Can_Only_Used_Inside")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	snapshot := cloneCharacterState(ch)
	current := activeCelestialForm(ch)
	next := *ch.AlternateCelestial
	if !loadCelestialForm(ch, next, w.now()) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_No_Effect_Space")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	ch.AlternateCelestial = &current
	consumeOne(item)
	syncProgression(ch)
	w.recalcPlayer(ch)
	filterShortSkills(ch)
	if playerCurHP(ch) == 0 {
		setPlayerCurHP(ch, playerMaxHP(ch))
	}
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		*ch = snapshot
		log.Printf("[#%d] save Celestial switch: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Form_Was_Not_Changed")))
		return
	}
	s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
	w.syncCelestialPlayer(p)
	s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Form_Changed")))
	log.Printf("[#%d] active form=%s class=%d level=%d", s.ID, ch.Evolution, ch.Class, ch.Score.Level)
}

func (w *World) useFuryStone(s *net.Session, p *Player, item *model.Item, slot byte) {
	if w.criticalTradeReserved(p) {
		return
	}
	if w.criticalWrites != nil {
		w.admitCelestialConsumable(p, slot, "celestial_fury")
		return
	}
	if p == nil || p.Char == nil || item == nil {
		return
	}
	if item.Index != furyStoneItem || !isCelestialEvolution(p.Char) {
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	ch := p.Char
	if counterBalance(p, fameCounter) < celestialFuryFame {
		s.Send(wire.MessagePanel(w.msg("_WG_Fame_Required")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	if ch.Score.Level < maxCelestialLevel {
		if ch.Score.Level < 89 || ch.CelestialLevel90Unlocked {
			s.Send(wire.MessagePanel(w.msg("_WG_Unlock_Only_Available_Celestial_Level")))
			s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
			return
		}
		snapshot, oldCounters := cloneCharacterState(ch), copyCounters(p)
		unlocked := w.intn(100) < celestialFuryUnlockChance
		ch.CelestialLevel90Unlocked = unlocked
		spendCounters(p, map[string]uint32{fameCounter: celestialFuryFame})
		consumeOne(item)
		if unlocked && !grantLevel90Cythera(ch) {
			*ch, p.SpecialCoins = snapshot, oldCounters
			s.Send(wire.MessagePanel(w.msg("_WG_Free_One_Inventory_Slot_Second_Cythera")))
			s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
			return
		}
		if err := w.saveAccountAndCharStateResult(p); err != nil {
			*ch, p.SpecialCoins = snapshot, oldCounters
			s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nothing_Was_Consumed")))
			return
		}
		w.resendInventory(p)
		if unlocked {
			s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Level_Has_Been_Unlocked")))
		} else {
			s.Send(wire.MessagePanel(w.msg("_WG_Fury_Unlock_Failed")))
		}
		return
	}
	if ch.CelestialArcana || !arcanaBaseCythera(ch.Equip[cytheraEquipSlot].Index) {
		s.Send(wire.MessagePanel(w.msg("_WG_Equip_Arcana_Base_Cythera")))
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}
	for stone := uint16(5334); stone <= 5337; stone++ {
		if !celestialInventoryHasItem(ch, stone) {
			s.Send(wire.MessagePanel(w.msg("_WG_Four_Secret_Stones_Required")))
			s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
			return
		}
	}
	snapshot, oldCounters := cloneCharacterState(ch), copyCounters(p)
	for stone := uint16(5334); stone <= 5337; stone++ {
		consumeInventoryItem(ch, stone, 1)
	}
	spendCounters(p, map[string]uint32{fameCounter: celestialFuryFame})
	consumeOne(item)
	success := w.intn(100) < celestialArcanaChance
	if success {
		ch.Equip[1].Index = arcanaCytheraItem
		ch.CelestialArcana = true
	}
	w.recalcPlayer(ch)
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		*ch, p.SpecialCoins = snapshot, oldCounters
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nothing_Was_Consumed")))
		return
	}
	p.Session.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
	if success {
		sendOwnerEquipSlot(p, cytheraEquipSlot)
		w.syncCelestialPlayer(p)
		s.Send(wire.MessagePanel(w.msg("_WG_Arcana_Cythera_Was_Created")))
	} else {
		s.Send(wire.MessagePanel(w.msg("_NN_CombineFailed")))
	}
}

func arcanaBaseCythera(index uint16) bool {
	return index >= 3500 && index <= 3502
}

func celestialCytheraMilestone(level uint32) (tier byte, ac, hp byte) {
	switch {
	case level >= 198:
		return 4, 50, 70
	case level >= 180:
		return 3, 45, 60
	case level >= 150:
		return 2, 35, 50
	case level >= 120:
		return 1, 30, 40
	default:
		return 0, 0, 0
	}
}

func updateCelestialCythera(ch *model.Char) bool {
	if !isCelestialEvolution(ch) || ch.Score == nil ||
		ch.Equip[1].Index < 3500 || ch.Equip[1].Index > 3507 {
		return false
	}
	tier, ac, hp := celestialCytheraMilestone(ch.Score.Level)
	if tier == 0 || tier <= ch.CelestialCytheraTier {
		return false
	}
	item := &ch.Equip[1]
	var sancValue byte
	for i := 0; i < 3; i++ {
		effect := item.Eff[i*2]
		if effect == 43 || effect >= 116 && effect <= 125 {
			sancValue = item.Eff[i*2+1]
			break
		}
	}
	// 7.54 PutAddOnItem clears old pairs. Preserve only the raw refinement
	// value, normalized to EF_SANC=43; discard tint and other effects.
	// An unrefined Cythera does not receive an artificial +3.
	if sancValue == 0 {
		item.Eff = [6]byte{3, ac, 4, hp}
	} else {
		item.Eff = [6]byte{43, sancValue, 3, ac, 4, hp}
	}
	ch.CelestialCytheraTier = tier
	ch.RuntimeScore = nil
	return true
}
