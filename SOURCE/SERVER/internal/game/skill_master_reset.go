package game

import (
	"log"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	// Merchant 42 uses a neutral client projection to request a priced offer.
	abilityResetMasterMerchant = 42
	abilityResetSapphireCost   = uint32(30)
	abilityResetPremiumItem    = uint16(3336) // Return Of Ability
	abilityResetPerAttribute   = uint32(100)
)

func isAbilityResetMasterNPC(def *model.NPCDef) bool {
	return def != nil && def.Score != nil && def.Score.Merchant == abilityResetMasterMerchant
}

func abilityResetEquipmentEmpty(ch *model.Char) bool {
	if ch == nil {
		return false
	}
	// The face and accessories may remain; helmet through off-hand slots
	// (Equip[1..7]) must be empty for an unambiguous recalculation.
	for slot := 1; slot < 8; slot++ {
		if ch.Equip[slot].Index != 0 {
			return false
		}
	}
	return true
}

func resetDistributedAttributes(ch *model.Char) (uint32, bool) {
	base, ok := naturalStats(ch)
	if !ok || ch == nil || ch.Score == nil {
		return 0, false
	}
	syncStatusPoints(ch)
	stats := [4]*uint32{
		&ch.Score.Str, &ch.Score.Int, &ch.Score.Dex, &ch.Score.Con,
	}
	var recovered uint32
	for index, stat := range stats {
		natural := uint32(base[index])
		if *stat <= natural {
			*stat = natural
			continue
		}
		amount := *stat - natural
		if amount > abilityResetPerAttribute {
			amount = abilityResetPerAttribute
		}
		*stat -= amount
		recovered += amount
	}
	return recovered, true
}

// handleAbilityResetMasterNPC applies MESTREHAB to the authoritative Score.
// Return Of Ability takes priority; otherwise the cost is 30 Sapphires
// supplied individually, in ten-unit packs, or both.
func (w *World) handleAbilityResetMasterNPC(s *net.Session, p *Player, m *Mob, previous *pendingKibitaQuote) bool {
	if m == nil || !isAbilityResetMasterNPC(m.Def) {
		return false
	}
	if s == nil || p == nil || p.Char == nil || !p.InWorld {
		return true
	}
	if w.criticalTradeReserved(p) {
		return true
	}
	if !abilityResetEquipmentEmpty(p.Char) {
		s.Send(wire.MessagePanel(w.msg("_NN_Cant_with_armor")))
		return true
	}
	proposal, rejectMsg := w.proposeAbilityReset(p.Char)
	if rejectMsg != "" {
		s.Send(wire.MessagePanel(w.msg(rejectMsg)))
		return true
	}
	terms := wire.KibitaQuoteData{Action: wire.KibitaActionReset, BenefitParam: proposal.recovered,
		ItemIndex: model.SapphireItem, ItemCount: abilityResetSapphireCost}
	if proposal.usePremium {
		terms.ItemIndex, terms.ItemCount = abilityResetPremiumItem, 1
	}
	if !w.approveKibita(p, m, terms, previous) {
		return true
	}
	if w.criticalWrites != nil {
		if err := w.queueAbilityResetProposal(p, proposal); err != nil {
			log.Printf("[#%d] attribute reset admission: %v", s.ID, err)
			s.Send(wire.MessagePanel(w.msg("_WG_Attribute_Reset_Unavailable_Please_Try_Again")))
		}
		return true
	}

	snapshot := cloneCharacterState(p.Char)
	*p.Char = proposal.char
	if err := w.saveAccount(p.Account); err != nil {
		*p.Char = snapshot
		w.recalcPlayer(p.Char)
		log.Printf("[#%d] save attribute reset at Skill_Master: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nothing_Was_Consumed")))
		return true
	}

	s.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
	s.Send(playerScorePacket(p))
	s.Send(wire.UpdateEtc(p.ID, *p.Char))
	w.syncPlayerVitalsToObservers(p)
	w.updatePartyMember(p)
	s.Send(wire.MessagePanel(w.msg("_NN_Stat_Initialized")))
	log.Printf("[#%d] Skill_Master reset %d point(s) for %q (premium=%t)",
		s.ID, proposal.recovered, p.Char.Name, proposal.usePremium)
	return true
}

type abilityResetProposal struct {
	char       model.Char
	recovered  uint32
	usePremium bool
}

func (w *World) proposeAbilityReset(src *model.Char) (abilityResetProposal, string) {
	if src == nil {
		return abilityResetProposal{}, "_WG_Character_Class_Cannot_Reset"
	}
	ch := cloneCharacterState(src)
	recovered, ok := resetDistributedAttributes(&ch)
	if !ok {
		return abilityResetProposal{}, "_WG_Character_Class_Cannot_Reset"
	}
	if recovered == 0 {
		return abilityResetProposal{}, "_WG_No_Distributed_Points"
	}
	usePremium := countInventoryItem(&ch, abilityResetPremiumItem) != 0
	if !usePremium && !canPaySapphires(&ch, abilityResetSapphireCost) {
		return abilityResetProposal{}, "_WG_Need_Sapphires_Or_Return_Ability"
	}
	consumed := false
	if usePremium {
		consumed = consumeInventoryItem(&ch, abilityResetPremiumItem, 1)
	} else {
		consumed = consumeSapphires(&ch, abilityResetSapphireCost)
	}
	if !consumed {
		return abilityResetProposal{}, "_WG_Reset_Material_Could_Not_Consumed"
	}
	w.recalcPlayer(&ch)
	return abilityResetProposal{
		char:       ch,
		recovered:  recovered,
		usePremium: usePremium,
	}, ""
}

func (w *World) queueAbilityResetProposal(p *Player, proposal abilityResetProposal) error {
	if p == nil || p.Account == nil || p.Char == nil || !abilityResetEquipmentEmpty(p.Char) ||
		!bindCriticalPlayer(p).current(w) || proposal.recovered == 0 || proposal.char.Score == nil {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	proposed := accountStateSnapshot(p.Account)
	proposed.Chars[p.CharSlot] = proposal.char
	ch := &proposed.Chars[p.CharSlot]
	inv, str, intelligence, dex, con := ch.Inv, ch.Score.Str, ch.Score.Int, ch.Score.Dex, ch.Score.Con
	nativeBase := ch.Score.NativeBaseStats
	return w.queueCriticalAccountMutation(p, proposed, "attribute reset", "Save failed. Nothing was consumed.", func() {
		p.Char.Inv = inv
		p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = str, intelligence, dex, con
		p.Char.Score.NativeBaseStats = nativeBase
		w.recalcPlayer(p.Char)
	}, func() {
		p.Session.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
		p.Session.Send(playerScorePacket(p))
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		w.syncPlayerVitalsToObservers(p)
		w.updatePartyMember(p)
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_NN_Stat_Initialized")))
		log.Printf("[#%d] Skill_Master reset %d point(s) for %q (premium=%t)",
			p.Session.ID, proposal.recovered, p.Char.Name, proposal.usePremium)
	})
}

func (w *World) queueAbilityReset(p *Player, usePremium bool) error {
	if p == nil || p.Account == nil || p.Char == nil || !abilityResetEquipmentEmpty(p.Char) ||
		!bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	proposal, rejectMsg := w.proposeAbilityReset(p.Char)
	if rejectMsg != "" || proposal.usePremium != usePremium {
		return errCriticalPersistenceIdentity
	}
	return w.queueAbilityResetProposal(p, proposal)
}
