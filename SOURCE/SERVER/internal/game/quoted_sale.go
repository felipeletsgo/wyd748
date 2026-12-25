package game

import (
	"encoding/binary"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const bargainSkill = 84

type saleExpectation struct {
	price uint32
	item  model.Item
}

func (q saleExpectation) matches(item model.Item, price uint64) bool {
	return uint64(q.price) == price && item.WireEqual(q.item)
}

func validQuotedSaleSource(pkt []byte) bool {
	return len(pkt) == 32 && binary.LittleEndian.Uint16(pkt[12:14]) == 1 &&
		binary.LittleEndian.Uint16(pkt[16:18]) == placeInv &&
		binary.LittleEndian.Uint16(pkt[18:20]) < model.PlayerCarrySlots
}

func (w *World) onQuotedSellItem(s *net.Session, pkt []byte) {
	if !validQuotedSaleSource(pkt) {
		return
	}
	quote := saleExpectation{
		price: binary.LittleEndian.Uint32(pkt[20:24]),
		item:  model.Item{Index: binary.LittleEndian.Uint16(pkt[24:26]), Eff: [6]byte(pkt[26:32])},
	}
	legacy := make([]byte, 20)
	copy(legacy[:12], pkt[:12])
	binary.LittleEndian.PutUint16(legacy[:2], uint16(len(legacy)))
	binary.LittleEndian.PutUint16(legacy[4:6], wire.OpSellItem)
	copy(legacy[12:18], pkt[14:20])
	w.onSellItem(s, legacy, quote)
}

// Bargain uses the ordinary untaxed sale price and the skill's catalog cost.
// Commit the item, gold and mana together before starting the cooldown.
func (w *World) commitBargainSale(p *Player, slot int, price uint64) error {
	skill, ok := w.skills[bargainSkill]
	if !ok {
		return nil
	}
	mana := uint32(skillManaCost(skill, int(playerMastery(p.Char, 2)), int(effectiveScore(p.Char).SaveMana)))
	proposed, err := criticalShopProposal(p)
	if err != nil {
		return err
	}
	ch := &proposed.Chars[p.CharSlot]
	if !spendPlayerMP(ch, mana) {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Bargain_Not_Enough_Mana")))
		return nil
	}
	ch.Inv[slot], ch.Gold = model.Item{}, goldAfterCredit(ch.Gold, uint32(price))
	apply := func() {
		p.Char.Inv[slot], p.Char.Gold = ch.Inv[slot], ch.Gold
		setPlayerCurMP(p.Char, playerCurMP(ch))
		p.setSkillReady(bargainSkill, w.now().Add(skillCooldownDuration(skill)))
	}
	publish := func() {
		p.Session.Send(wire.SendItem(p.ID, placeInv, byte(slot), p.Char.Inv[slot]))
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		w.syncPlayerVitals(p)
	}
	if w.criticalWrites != nil {
		reject := w.rejectDetachedProposal("Bargain sale", "Save failed. The inventory was not changed.", w.resendInventory, p)
		return w.queueCriticalSlotWrite(p, proposed, "Bargain sale", apply, publish, reject)
	}
	oldItem, oldGold, oldMP := p.Char.Inv[slot], p.Char.Gold, playerCurMP(p.Char)
	p.Char.Inv[slot], p.Char.Gold = ch.Inv[slot], ch.Gold
	setPlayerCurMP(p.Char, playerCurMP(ch))
	if err := w.saveAccount(p.Account); err != nil {
		p.Char.Inv[slot], p.Char.Gold = oldItem, oldGold
		setPlayerCurMP(p.Char, oldMP)
		return err
	}
	p.setSkillReady(bargainSkill, w.now().Add(skillCooldownDuration(skill)))
	publish()
	return nil
}
