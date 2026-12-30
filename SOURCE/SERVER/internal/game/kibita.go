package game

import (
	"crypto/rand"
	"log"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// The official TMSRVIN case 0x4A tests the stored level against 0x172
// (370, displayed 371 under the current zero-based level contract).
const kibitaSoulSkillLevel = 370

func mortalSoulCharacter(ch *model.Char) bool {
	return ch != nil && (ch.Evolution == "" || strings.EqualFold(ch.Evolution, "mortal"))
}

type pendingKibitaQuote struct {
	data      wire.KibitaQuoteData
	npc       *Mob
	character *model.Char
	uid       string
	cape      model.Item
	inventory [model.MaxCarry]model.Item
	expires   time.Time
}

func (w *World) approveKibita(p *Player, m *Mob, data wire.KibitaQuoteData, prev *pendingKibitaQuote) bool {
	data.NPCID = m.ID
	if prev != nil {
		data.Token = prev.data.Token
		valid := prev.data == data && prev.npc == m && prev.character == p.Char && prev.uid == p.Char.UID &&
			prev.inventory == p.Char.Inv && prev.cape == p.Char.Equip[model.CapeSlot] && w.now().Before(prev.expires)
		if !valid {
			p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Request_Expired_Talk_Again")))
		}
		return valid
	}
	if _, err := rand.Read(data.Token[:]); err != nil {
		return false
	}
	p.kibitaQuote = &pendingKibitaQuote{data, m, p.Char, p.Char.UID, p.Char.Equip[model.CapeSlot], p.Char.Inv, w.now().Add(30 * time.Second)}
	p.Session.Send(wire.KibitaQuote(wire.SceneField, data))
	return false
}

func (w *World) onKibitaConfirm(s *net.Session, b []byte) {
	p := w.players[s]
	if p == nil || p.kibitaQuote == nil || !p.InWorld || p.Char == nil {
		return
	}
	q := p.kibitaQuote
	r, err := wire.ParseKibitaConfirm(b)
	if err != nil || r.Action != q.data.Action || r.NPCID != q.data.NPCID || r.Token != q.data.Token {
		return
	}
	p.kibitaQuote = nil
	m, err := w.resolveNPCInteraction(p, r.NPCID)
	if err != nil || m != q.npc || m.Def == nil || w.criticalTradeReserved(p) {
		return
	}
	switch r.Action {
	case wire.KibitaActionReset:
		w.handleAbilityResetMasterNPC(s, p, m, q)
	case wire.KibitaActionSefirot:
		w.offerSefirot(s, p, m, q)
	default:
		w.kibitaDecision(s, p, m, w.questForNPC(m.Def), q)
	}
}

func (w *World) kibitaDecision(s *net.Session, p *Player, m *Mob, quest *model.QuestDef, prev *pendingKibitaQuote) bool {
	if quest == nil || !quest.Rewards.Citizenship || m == nil || m.Def == nil ||
		model.NormalizeQuestNPC(generName(m.Def.InteractionName())) != "kibita" {
		return false
	}
	if p == nil || p.Char == nil || p.Account == nil || !p.InWorld || w.shuttingDown ||
		p.PersistencePoisoned || s.IsClosed() || w.criticalPlayerReserved(p) || playerCurHP(p.Char) == 0 {
		return true
	}
	if prev == nil {
		p.kibitaQuote = nil
	}
	if p.Char.Citizenship == 0 {
		if w.approveKibita(p, m, wire.KibitaQuoteData{Action: wire.KibitaActionCitizenship, GoldCost: uint32(quest.Requires.Gold), BenefitParam: uint32(w.channel)}, prev) {
			w.executeQuest(s, p, m, quest)
		}
		return true
	}
	if p.Char.Citizenship != w.channel {
		s.Send(wire.MessagePanel(w.msg("_WG_Speak_Kibita_Citizenship_Channel")))
		return true
	}
	if !mortalSoulCharacter(p.Char) {
		s.Send(wire.MessagePanel(w.msg("_WG_Soul_Exchange_Only_Available_Mortal_Characters")))
		return true
	}
	if p.Char.LearnedSkill&celestialSoulBit != 0 || playerLevel(p.Char) < kibitaSoulSkillLevel || p.Char.Class > 3 {
		s.Send(wire.MessagePanel(w.msg("_WG_Learning_Soul_Requires_Mortal_Level_Without")))
		return true
	}
	item := [...]uint16{5334, 5336, 5335, 5337}[p.Char.Class]
	if countInventoryItem(p.Char, item) < 1 {
		s.Send(wire.MessagePanel(w.msg("_WG_Bring_One_Secret_Stone_Class_Learn")))
		return true
	}
	if !w.approveKibita(p, m, wire.KibitaQuoteData{Action: wire.KibitaActionPermSoul, ItemIndex: item, ItemCount: 1, BenefitParam: uint32(w.channel)}, prev) {
		return true
	}
	cape, ok := model.KingdomCapeAtTier(model.CapeTierHero,
		model.KingdomFromCape(p.Char.Equip[model.CapeSlot].Index))
	if !ok {
		return true
	}
	capeItem := model.Item{Index: cape, UID: p.Char.Equip[model.CapeSlot].UID}
	if capeItem.UID == "" {
		var err error
		if capeItem, err = materializeItem(capeItem); err != nil {
			return true
		}
	}
	images := criticalPreimages(p)
	previous := cloneCharacterState(p.Char)
	rollback := func() { *p.Char = previous }
	p.Char.Equip[model.CapeSlot] = capeItem
	p.Char.LearnedSkill |= celestialSoulBit
	if !consumeInventoryItem(p.Char, item, 1) {
		rollback()
		return true
	}
	publish := func() {
		w.recalcPlayer(p.Char)
		if !s.IsClosed() {
			s.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
			s.Send(wire.UpdateEtc(p.ID, *p.Char))
			s.Send(wire.SendItem(p.ID, placeEquip, model.CapeSlot, p.Char.Equip[model.CapeSlot]))
			s.Send(wire.MessagePanel(w.msg("_WG_Soul_Learned_Can_Now_Use_Soul")))
		}
		w.publishPlayerAffects(p)
		w.syncPlayerVitals(p)
		w.refreshAppearance(p)
	}
	failed := func() {
		if !s.IsClosed() {
			s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Soul_Exchange_Was_Not")))
		}
	}
	if err := w.queueCriticalLiveMutation("kibita-soul", images, publish,
		criticalLiveMutationOptions{sidecar: true, reject: failed}); err != nil {
		log.Printf("[#%d] Kibita Soul admission rejected: %v", s.ID, err)
		failed()
	}
	return true
}
