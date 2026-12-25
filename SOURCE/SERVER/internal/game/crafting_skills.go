package game

import (
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// Skill crafting uses the artisan cooldown without requiring an NPC.
// Opening a local skill window does not prove that the skill was learned.
func skillCraftAllowed(p *Player, skillIndex int) bool {
	if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || p.Char.Score == nil {
		return false
	}
	local := skillIndex - int(p.Char.Class)*24
	return p.Char.Class == 3 && local >= 0 && local < 24 &&
		p.Char.LearnedSkill&(uint32(1)<<local) != 0 && playerCurHP(p.Char) != 0 &&
		!p.PersistencePoisoned && p.GhostShop == nil
}

func (w *World) beginSkillCraft(s *net.Session, skillIndex int) (*Player, bool) {
	p := w.players[s]
	if !skillCraftAllowed(p, skillIndex) || w.criticalTradeReserved(p) {
		return p, false
	}
	now := w.now()
	if !p.LastCraft.IsZero() && now.Sub(p.LastCraft) < 800*time.Millisecond {
		s.Send(wire.MessagePanel(w.msg("_WG_Wait_Second_Before_Trying_Again")))
		return p, false
	}
	p.LastCraft = now
	return p, true
}

func (w *World) beginSkillCombine(s *net.Session, pkt []byte) (*Player, combineRequest, bool) {
	p, ok := w.beginSkillCraft(s, 84)
	if !ok {
		return p, combineRequest{}, false
	}
	req, err := parseCombineRequest(pkt, p.Char)
	if err != nil {
		w.sendCombineResult(p, 0)
		return p, combineRequest{}, false
	}
	return p, req, true
}

func alquimiaRecipe(req combineRequest) (int, bool) {
	for _, item := range req.Items {
		if item.Index == blockedCombineItem {
			return 0, false
		}
		if !validCraftAmount(item) {
			return 0, false
		}
	}
	idx := func(i int) uint16 { return req.Items[i].Index }
	switch {
	case idx(0) == 413 && idx(1) == 2441 && idx(2) == 2442:
		return 0, true
	case idx(0) == 413 && idx(1) == 2443 && idx(2) == 2442:
		return 1, true
	case idx(0) == 4127 && idx(1) == 4127 && idx(2) == 4127:
		return 2, true
	case idx(0) == 4127 && idx(1) == 4127 && idx(2) == 697:
		return 3, true
	case idx(0) == 412 && idx(1) == 2441 && idx(2) == 2444:
		return 4, true
	case idx(0) == 412 && idx(1) == 2444 && idx(2) == 2443:
		return 5, true
	case idx(0) == 612 && itemSanc(req.Items[0]) >= 9 && idx(1) == 2441 && idx(2) == 2442:
		return 6, true
	case idx(0) == 612 && idx(1) == 613 && idx(2) == 614 && idx(3) == 615:
		return 7, true
	case idx(0) == 614 && itemSanc(req.Items[0]) >= 9 && idx(1) == 2443 && idx(2) == 2444:
		return 8, true
	case idx(0) == 615 && itemSanc(req.Items[0]) >= 9 && idx(1) == 697 && idx(2) == 697 && idx(3) == 697:
		return 9, true
	default:
		return 0, false
	}
}

func alchemyResult(p *Player, req combineRequest) (model.Item, int, bool) {
	combine, valid := alquimiaRecipe(req)
	if !valid {
		return model.Item{}, 0, false
	}
	result := model.Item{Index: uint16(3200 + combine)}
	if itemStackAmount(req.Items[0]) == 1 {
		result.UID = req.Items[0].UID // An exhausted first ingredient becomes the result.
	}
	if p.Char.SecondaryLearnedSkill&0x10 != 0 {
		result.Eff[0], result.Eff[1] = effectAmount, 5
	}
	return result, (int(playerMastery(p.Char, 2)) - 20) / 5, true
}

// placeAlchemyResult replaces an exhausted first ingredient. A remaining stack
// keeps its slot and identity, and the result is a new item.
func (w *World) placeAlchemyResult(ch *model.Char, main int, result model.Item, changed map[int]struct{}) bool {
	if ch.Inv[main].Index == 0 {
		ch.Inv[main], changed[main] = result, struct{}{}
		return true
	}
	return w.putCraftResult(&Player{Char: ch}, main, result, changed)
}

func (w *World) onCombineAlquimia(s *net.Session, pkt []byte) {
	p, req, ok := w.beginSkillCombine(s, pkt)
	if !ok {
		return
	}
	result, chance, valid := alchemyResult(p, req)
	if !valid || p.Char.Class != 3 || p.Char.Score == nil {
		w.sendCombineResult(p, 0)
		return
	}
	if !craftHasRoom(p.Char, req, 0, combineSlots-1) {
		w.sendCombineNoRoom(p)
		return
	}
	if w.criticalWrites != nil {
		w.admitInventoryComposition(p, req, result, w.rollPercent(chance), "Alquimia")
		return
	}

	w.cancelTrade(p, "skill Alquimia")
	oldInv, oldEquip, oldGold := p.Char.Inv, p.Char.Equip, p.Char.Gold
	changed := make(map[int]struct{}, combineSlots)
	firstPos := int(req.Pos[0])
	consumeCombineItems(p.Char, req, 0, combineSlots-1, changed)

	roll := w.rollPercent(chance)
	code := uint32(2)
	if roll.Success {
		if !w.placeAlchemyResult(p.Char, firstPos, result, changed) {
			p.Char.Inv, p.Char.Equip, p.Char.Gold = oldInv, oldEquip, oldGold
			w.sendCombineResult(p, 0)
			return
		}
		code = 1
	}
	w.commitCombineRoll(p, oldInv, oldEquip, oldGold, changed, nil, code, roll)
}
