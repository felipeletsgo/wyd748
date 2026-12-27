package game

import (
	"crypto/rand"
	"encoding/binary"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// Lesson v2 uses the 27 price words only for skill masters.
// Bit 31 marks a valid lesson. Bit 30 waives level and mastery.
// Bits 16..29 hold whole millions of gold. Bits 0..15 hold skill points.
func (w *World) lessonTerms(ch *model.Char, book uint16) uint32 {
	if ch == nil || book < 5000 || book > 5095 {
		return 0
	}
	skill, ok := w.skills[int(book)-5000]
	if !ok || skill.SkillPoint < 0 || skill.SkillPoint > 65535 {
		return 0
	}
	terms := uint32(1<<31) | uint32(skill.SkillPoint)
	if isCelestialEvolution(ch) {
		terms |= 1 << 30
	}
	if (book-5000)%8 == 7 {
		cost := ultimateSkillGold(ch)
		if cost%1000000 != 0 || cost > 2000000000 {
			return 0
		}
		terms |= (cost / 1000000) << 16
	}
	return terms
}

type lessonIdentity struct {
	character      *model.Char
	uid, evolution string
	class          int
}

func lessonOwner(ch *model.Char) lessonIdentity {
	return lessonIdentity{ch, ch.UID, ch.Evolution, int(ch.Class)}
}

type merchantQuote struct {
	lesson     *lessonIdentity
	merchant   uint16
	generation uint32
	prices     [27]uint32
	items      [27][8]byte
}

func (w *World) offerShop(p *Player, m *Mob, items []model.Item, tax, kind uint32) {
	list := wire.ShopList(items, tax, kind)
	if p.shopGeneration == 0 {
		p.Session.Send(list)
		return
	}
	p.shopQuote, list = w.buildShopQuote(p, m, items, kind, list)
	p.Session.Send(list)
}

func (w *World) buildShopQuote(p *Player, m *Mob, items []model.Item, kind uint32, list []byte) (*merchantQuote, []byte) {
	q := &merchantQuote{merchant: m.ID, generation: p.shopGeneration}
	packet := wire.Build(wire.OpMerchantListV1, wire.SceneField, 352)
	copy(packet[12:], list[12:])
	binary.LittleEndian.PutUint16(packet[236:], m.ID)
	binary.LittleEndian.PutUint16(packet[238:], 1)
	binary.LittleEndian.PutUint32(packet[240:], q.generation)
	if kind == wire.ShopSkill && p.Char != nil {
		owner := lessonOwner(p.Char)
		q.lesson = &owner
		binary.LittleEndian.PutUint16(packet[238:], 2)
	}
	for i, it := range items {
		if i >= len(q.items) {
			break
		}
		copy(q.items[i][:], list[16+i*8:24+i*8])
		if q.lesson != nil {
			q.prices[i] = w.lessonTerms(p.Char, it.Index)
			binary.LittleEndian.PutUint32(packet[244+i*4:], q.prices[i])
			continue
		}
		if w.isHonorShop(m) {
			q.prices[i] = w.npcRoles.HonorShop.Prices[it.Index]
			binary.LittleEndian.PutUint32(packet[244+i*4:], q.prices[i])
			continue
		}
		if _, ok := w.items[it.Index]; ok && it.Index != 0 && kind != wire.ShopPremium && m.Def.Score.Merchant != skillMasterMerchant {
			price, _, _, _ := w.cityPriceForNPC(m, w.merchantPurchasePrice(p.Char, it))
			q.prices[i] = uint32(min(price, uint64(0xffffffff)))
			binary.LittleEndian.PutUint32(packet[244+i*4:], q.prices[i])
		}
	}
	return q, packet
}

func (q *merchantQuote) accepts(pkt []byte, index int, it model.Item, price uint64) bool {
	if q == nil || len(pkt) != 40 || index < 0 || index >= len(q.items) || q.generation == 0 ||
		binary.LittleEndian.Uint16(pkt[12:]) != q.merchant || binary.LittleEndian.Uint32(pkt[24:]) != q.generation ||
		binary.LittleEndian.Uint32(pkt[36:]) != q.prices[index] || min(price, 0xffffffff) != uint64(q.prices[index]) {
		return false
	}
	var current [8]byte
	wire.PutItem(current[:], 0, it)
	return current == q.items[index] && current == [8]byte(pkt[28:36])
}

type sealSelection struct {
	request [16]byte
	owner   *model.Char
	slot    byte
	uid     string
	token   uint64
}

func (w *World) selectSeal(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil {
		return
	}
	p.sealSelection = sealSelection{}
	if len(pkt) != 28 || p.Char == nil || p.Account == nil || !p.InWorld || pkt[12] != 1 ||
		pkt[13] >= model.PlayerCarrySlots || pkt[14] != 0 || pkt[15] != 0 || binary.LittleEndian.Uint32(pkt[16:]) == 0 {
		return
	}
	slot := pkt[13]
	it := p.Char.Inv[slot]
	var visible [8]byte
	wire.PutItem(visible[:], 0, it)
	id, ok := model.CelestialSealID(it)
	capsule, _ := w.capsuleByID(p.Account, id)
	if !ok || capsule == nil || it.UID == "" || visible != [8]byte(pkt[20:28]) ||
		capsule.ItemUID != it.UID || !accountOwnsCapsuleSeal(p.Account, capsule) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Spirits_Seal_Empty_Or_Invalid")))
		return
	}
	if characterHasCapsuleAssets(&capsule.Character, -1) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Spirits_Seal_Recovery_Required")))
		return
	}
	reply := wire.Build(wire.OpSealSelectionV1, wire.SceneField, 36)
	copy(reply[12:28], pkt[12:28])
	if _, err := rand.Read(reply[28:]); err != nil {
		return
	}
	token := binary.LittleEndian.Uint64(reply[28:])
	if token == 0 {
		return
	}
	p.sealSelection = sealSelection{request: [16]byte(pkt[12:28]), owner: p.Char, slot: slot, uid: it.UID, token: token}
	s.Send(reply)
}

// Issue a different token only for the same session, character and restored seal.
func (w *World) retrySealName(p *Player, selection sealSelection) {
	if selection.token == 0 || p.Session == nil || p.Session.IsClosed() ||
		w.players[p.Session] != p || !p.InWorld || p.Char == nil || p.sealSelection.token != 0 ||
		p.Char.UID != selection.owner.UID || p.Char.Inv[selection.slot].UID != selection.uid {
		return
	}
	var request [28]byte
	copy(request[12:], selection.request[:])
	w.selectSeal(p.Session, request[:])
}

func (p *Player) consumeSealSelection(pkt []byte) bool {
	q := p.sealSelection
	p.sealSelection = sealSelection{}
	if len(pkt) != 60 || q.token == 0 || q.owner != p.Char || p.Char == nil || q.slot >= model.PlayerCarrySlots {
		return false
	}
	return binary.LittleEndian.Uint64(pkt[52:]) == q.token && binary.LittleEndian.Uint32(pkt[12:]) == placeInv &&
		binary.LittleEndian.Uint32(pkt[16:]) == uint32(q.slot) && p.Char.Inv[q.slot].UID == q.uid
}

// Invalidate the exact lesson generation before another interaction takes ownership.
func (p *Player) retireLesson() {
	q := p.shopQuote
	if q == nil || q.lesson == nil {
		return
	}
	p.shopQuote, p.shopGeneration = nil, 0
	if p.Session == nil || p.Session.IsClosed() || !p.InWorld {
		return
	}
	end := wire.Build(wire.OpMerchantRequestV1, wire.SceneField, 20)
	binary.LittleEndian.PutUint16(end[12:], q.merchant)
	binary.LittleEndian.PutUint16(end[14:], 2)
	binary.LittleEndian.PutUint32(end[16:], q.generation)
	p.Session.Send(end)
}
