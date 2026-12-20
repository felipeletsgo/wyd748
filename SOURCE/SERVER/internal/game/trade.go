package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	maxTradeItems  = 15
	tradeInviteTTL = 30 * time.Second
	tradeActiveTTL = 5 * time.Minute
)

var nextTradeID atomic.Uint64

// TradeState exists only in RAM. Items remain in inventory until both players
// confirm; CarryPos + Items form an anti-duplication snapshot.
type TradeState struct {
	OpponentID uint16
	Items      [maxTradeItems]model.Item
	CarryPos   [maxTradeItems]int8
	Gold       uint32
	Checked    bool
	ExpiresAt  time.Time
	id         uint64
	revision   uint32
	invitation tradeInviteRecipient
}

func tradeActiveExpired(a, b *TradeState, now time.Time) bool {
	if a != nil && !a.ExpiresAt.IsZero() && !now.Before(a.ExpiresAt) {
		return true
	}
	if b != nil && !b.ExpiresAt.IsZero() && !now.Before(b.ExpiresAt) {
		return true
	}
	return false
}

type tradeInviteRecipient struct {
	session      *net.Session
	character    *model.Char
	characterUID string
}

func (trade *TradeState) acceptsInvitation(p *Player, now time.Time) bool {
	return p != nil && p.Char != nil && trade.OpponentID == p.ID &&
		trade.invitation.session != nil && trade.invitation.session == p.Session &&
		trade.invitation.character == p.Char && trade.invitation.characterUID == p.Char.UID &&
		now.Before(trade.ExpiresAt)
}

type tradeRequest struct {
	OpponentID uint16
	Items      [maxTradeItems]model.Item
	CarryPos   [maxTradeItems]int8
	Gold       uint32
	Checked    bool
}

func emptyTradePositions() [maxTradeItems]int8 {
	var positions [maxTradeItems]int8
	for i := range positions {
		positions[i] = -1
	}
	return positions
}

func parseTradeRequest(pkt []byte, ch *model.Char) (tradeRequest, error) {
	var req tradeRequest
	req.CarryPos = emptyTradePositions()
	if len(pkt) != 156 {
		return req, fmt.Errorf("packet size %d, expected 156", len(pkt))
	}
	req.OpponentID = binary.LittleEndian.Uint16(pkt[154:156])
	if req.OpponentID == 0 {
		return req, fmt.Errorf("missing opponent")
	}
	signedGold := int32(binary.LittleEndian.Uint32(pkt[148:152]))
	if signedGold < 0 || uint32(signedGold) > maxCharacterGold || uint32(signedGold) > ch.Gold {
		return req, fmt.Errorf("invalid gold amount %d", signedGold)
	}
	req.Gold = uint32(signedGold)
	if pkt[152] > 1 {
		return req, fmt.Errorf("invalid confirmation value %d", pkt[152])
	}
	req.Checked = pkt[152] == 1

	used := make(map[int]struct{}, maxTradeItems)
	for i := 0; i < maxTradeItems; i++ {
		rawPos := pkt[132+i]
		packetItem := decodeTradeItem(pkt[12+i*8 : 20+i*8])
		// Legacy invitations may leave CarryPos at zero even when the matching
		// slot has no item. Empty wire content decides this; a leftover position
		// does not turn the slot into an offer.
		if packetItem.Index == 0 && packetItem.Eff == [6]byte{} {
			continue
		}
		if rawPos == 0xFF {
			return req, fmt.Errorf("item without a position in slot %d", i)
		}
		pos := int(rawPos)
		if pos < 0 || pos >= model.PlayerCarrySlots {
			return req, fmt.Errorf("invalid inventory position %d", pos)
		}
		if _, duplicate := used[pos]; duplicate {
			return req, fmt.Errorf("duplicate inventory position %d", pos)
		}
		used[pos] = struct{}{}
		item := ch.Inv[pos]
		if item.Index == 0 || !item.WireEqual(packetItem) {
			return req, fmt.Errorf("item in slot %d differs from inventory", pos)
		}
		req.CarryPos[i] = int8(pos)
		req.Items[i] = item
	}
	return req, nil
}

func decodeTradeItem(b []byte) model.Item {
	var item model.Item
	item.Index = binary.LittleEndian.Uint16(b[:2])
	copy(item.Eff[:], b[2:8])
	return item
}

func tradeOfferEqual(state *TradeState, req tradeRequest) bool {
	return state != nil && state.Items == req.Items && state.CarryPos == req.CarryPos && state.Gold == req.Gold
}

func updateTradeOffer(state, opponent *TradeState, req tradeRequest) error {
	changed := !tradeOfferEqual(state, req)
	if req.Checked && changed {
		return errors.New("offer changed during confirmation")
	}
	wasChecked := state.Checked
	state.Items = req.Items
	state.CarryPos = req.CarryPos
	state.Gold = req.Gold
	if changed || (!req.Checked && wasChecked) {
		state.Checked = false
		opponent.Checked = false
	}
	if !req.Checked {
		state.Checked = false
	}
	return nil
}

func (w *World) tradeRequestValid(p, opponent *Player) bool {
	return p != nil && opponent != nil && p != opponent && p.InWorld && opponent.InWorld &&
		(p.Session == nil || !p.Session.IsClosed()) && (opponent.Session == nil || !opponent.Session.IsClosed()) &&
		p.Char != nil && opponent.Char != nil && playerCurHP(p.Char) > 0 && playerCurHP(opponent.Char) > 0 &&
		w.playersShareGameplaySpace(p, opponent) &&
		inView(p.X, p.Y, opponent.X, opponent.Y)
}

func (w *World) onTrade(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || playerCurHP(p.Char) == 0 ||
		w.shuttingDown || p.PersistencePoisoned || s.IsClosed() || w.criticalTradeReserved(p) {
		return
	}
	w.endShopBrowse(p, p.BrowsingGhostShopID)
	req, err := parseTradeRequest(pkt, p.Char)
	if err != nil {
		log.Printf("[#%d] TRADE packet rejected: %v", s.ID, err)
		w.cancelTrade(p, "invalid packet")
		return
	}
	opponent := w.playerByID(req.OpponentID)
	if w.criticalTradeReserved(opponent) {
		return
	}
	if !w.tradeRequestValid(p, opponent) {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Unavailable_Or_Out_Range")))
		w.cancelTrade(p, "opponent unavailable")
		return
	}

	if p.Trade == nil {
		now := w.now()
		// Acceptance: the other player has a pending invitation to p.
		if offered := opponent.Trade; offered != nil && offered.OpponentID == p.ID {
			if !offered.acceptsInvitation(p, now) {
				w.cancelTrade(opponent, "invitation expired or recipient changed")
				s.Send(wire.CloseTrade(p.ID))
				return
			}
			tradeID := offered.id
			if tradeID == 0 {
				tradeID = nextTradeID.Add(1)
			}
			p.incomingTrade = nil
			p.retireLesson()
			opponent.retireLesson()
			p.ShopNPC, opponent.ShopNPC = 0, 0
			p.Trade = &TradeState{
				OpponentID: opponent.ID,
				CarryPos:   emptyTradePositions(),
				ExpiresAt:  now.Add(tradeActiveTTL),
				id:         tradeID,
			}
			offered.invitation = tradeInviteRecipient{}
			offered.ExpiresAt = p.Trade.ExpiresAt
			offered.id = tradeID
			w.sendTradeState(p, opponent, tradeActive)
			w.sendTradeState(opponent, p, tradeActive)
			log.Printf("[#%d] TRADE accepted: %s(%d) <-> %s(%d)", s.ID,
				p.Char.Name, p.ID, opponent.Char.Name, opponent.ID)
			return
		}
		if opponent.Trade != nil || opponent.incomingTrade != nil || p.incomingTrade != nil {
			s.Send(wire.MessagePanel(w.msg("_NN_Already_Trading")))
			return
		}
		// An initial invitation cannot include items, gold, or confirmation.
		if req.Gold != 0 || req.Checked || req.Items != [maxTradeItems]model.Item{} {
			log.Printf("[#%d] TRADE invitation with embedded offer rejected", s.ID)
			return
		}
		p.Trade = &TradeState{
			OpponentID: opponent.ID,
			CarryPos:   emptyTradePositions(),
			ExpiresAt:  now.Add(tradeInviteTTL),
			id:         nextTradeID.Add(1),
			invitation: tradeInviteRecipient{session: opponent.Session, character: opponent.Char, characterUID: opponent.Char.UID},
		}
		p.retireLesson()
		p.ShopNPC = 0
		opponent.incomingTrade = p.Trade
		w.sendTradeState(p, opponent, tradeInvite)
		w.sendTradeState(p, p, tradeSent)
		log.Printf("[#%d] TRADE invitation: %s(%d) -> %s(%d)", s.ID,
			p.Char.Name, p.ID, opponent.Char.Name, opponent.ID)
		return
	}

	activeOpponent, _ := w.activeTradePair(p)
	if activeOpponent != opponent {
		w.cancelTrade(p, "inconsistent session")
		return
	}
	now := w.now()
	if tradeActiveExpired(p.Trade, opponent.Trade, now) {
		w.cancelTrade(p, "timed out")
		return
	}
	if err := w.validateTradableItems(req.Items); err != nil {
		s.Send(wire.MessagePanel(w.tr(err.Error())))
		w.cancelTrade(p, "item cannot be traded")
		return
	}
	if err := w.validateTradeCapsules(p.Account, req.Items); err != nil {
		s.Send(wire.MessagePanel(w.tr(err.Error())))
		w.cancelTrade(p, "invalid Celestial capsule")
		return
	}

	changed := !tradeOfferEqual(p.Trade, req) || p.Trade.Checked && !req.Checked
	if err := updateTradeOffer(p.Trade, opponent.Trade, req); err != nil {
		w.cancelTrade(p, "offer changed during confirmation")
		return
	}
	if changed {
		p.Trade.revision++
	}
	p.Trade.ExpiresAt = now.Add(tradeActiveTTL)
	opponent.Trade.ExpiresAt = p.Trade.ExpiresAt

	if !req.Checked {
		w.sendTradeState(p, opponent, tradeUpdate)
		return
	}

	p.Trade.Checked = true
	s.Send(wire.CNFTradeCheck(p.ID))
	w.sendTradeState(p, opponent, tradeUpdate)
	if opponent.Trade.Checked {
		w.commitTrade(p, opponent)
	}
}

func (w *World) validateTradableItems(items [maxTradeItems]model.Item) error {
	for _, item := range items {
		if item.Index == 0 {
			continue
		}
		if err := w.validateTradableItem(item); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) validateTradableItem(item model.Item) error {
	if _, ok := w.items[item.Index]; !ok {
		return clientError("An unknown item cannot be traded.")
	}
	if w.itemIsImmovable(item) {
		return clientError("This item cannot be traded.")
	}
	return nil
}

func (w *World) itemIsImmovable(item model.Item) bool {
	return item.Index != 0 && (item.HasNoTradeEffect() || staticAbility(w.items[item.Index], premiumTimedMarker) != 0)
}

func hasNativeHorseBinding(def model.ItemDef) bool {
	// These premium horses already use the catalog marker. Keep all three
	// instance effect pairs available for the expiry date sent to the client.
	return def.Index >= 3980 && def.Index <= 3989 && staticAbility(def, premiumTimedMarker) == 1
}

func (w *World) itemIsAccountBound(item model.Item) bool {
	return item.HasNoTradeEffect() || hasNativeHorseBinding(w.items[item.Index])
}

// validateTradeCapsules ensures that a filled seal offered in trade still
// belongs to the authoritative account aggregate. The client carries only
// STRUCT_ITEM; the server transfers the Celestial snapshot when both accounts
// commit atomically.
func (w *World) validateTradeCapsules(account *model.Account, items [maxTradeItems]model.Item) error {
	seen := make(map[string]struct{})
	for _, item := range items {
		id, filled := model.CelestialSealID(item)
		if !filled {
			continue
		}
		if item.UID == "" {
			return clientError("The Spirit's Seal has no valid identity.")
		}
		if _, duplicate := seen[item.UID]; duplicate {
			return clientError("The same Spirit's Seal was offered more than once.")
		}
		seen[item.UID] = struct{}{}
		capsule, _ := w.capsuleByID(account, id)
		if capsule == nil || capsule.ItemUID != item.UID || !accountOwnsCapsuleSeal(account, capsule) {
			return clientError("The Spirit's Seal data is unavailable.")
		}
		if characterHasCapsuleAssets(&capsule.Character, -1) {
			return clientError("This Spirit's Seal has stored items or gold. Contact support for recovery.")
		}
		for _, inventory := range [][]model.Item{capsule.Character.Equip[:], capsule.Character.Inv[:]} {
			for _, stored := range inventory {
				if w.itemIsAccountBound(stored) {
					return clientError("A Spirit's Seal with account-bound items cannot be traded.")
				}
			}
		}
	}
	return nil
}

func buildTradeInventory(ch *model.Char, outgoing, incoming *TradeState) ([64]model.Item, bool) {
	result := ch.Inv
	for i, pos := range outgoing.CarryPos {
		if pos < 0 {
			if outgoing.Items[i].Index != 0 {
				return result, false
			}
			continue
		}
		slot := int(pos)
		if slot >= model.PlayerCarrySlots || result[slot] != outgoing.Items[i] || result[slot].Index == 0 {
			return result, false
		}
		result[slot] = model.Item{}
	}
	for _, item := range incoming.Items {
		if item.Index == 0 {
			continue
		}
		slot := -1
		for i := 0; i < model.PlayerCarrySlots; i++ {
			if result[i].Index == 0 {
				slot = i
				break
			}
		}
		if slot < 0 {
			return result, false
		}
		result[slot] = item
	}
	return result, true
}

func tradeGold(current uint32, outgoing, incoming uint32) (uint32, bool) {
	if current > maxCharacterGold || outgoing > current {
		return current, false
	}
	remaining := current - outgoing
	if incoming > maxCharacterGold-remaining {
		return current, false
	}
	return remaining + incoming, true
}

func (w *World) commitTrade(a, b *Player) {
	if a == nil || b == nil || a.Trade == nil || b.Trade == nil ||
		a.Trade.invitation.session != nil || b.Trade.invitation.session != nil ||
		!a.Trade.Checked || !b.Trade.Checked || a.Trade.OpponentID != b.ID || b.Trade.OpponentID != a.ID ||
		(a.Trade.id != 0 && b.Trade.id != 0 && a.Trade.id != b.Trade.id) {
		return
	}
	if w.criticalWrites != nil {
		if w.shuttingDown || a.Account == nil || b.Account == nil || a.Session == nil || b.Session == nil ||
			a.Session.IsClosed() || b.Session.IsClosed() || a.PersistencePoisoned || b.PersistencePoisoned ||
			w.criticalTradeReserved(a) || w.criticalTradeReserved(b) || !w.tradeRequestValid(a, b) {
			return
		}
		if tradeActiveExpired(a.Trade, b.Trade, w.now()) {
			w.cancelTrade(a, "timed out")
			return
		}
		for _, p := range []*Player{a, b} {
			if err := w.validateTradableItems(p.Trade.Items); err != nil {
				p.Session.Send(wire.MessagePanel(w.trFor(p, err.Error())))
				w.cancelTrade(a, "item cannot be traded at final validation")
				return
			}
		}
	} else if tradeActiveExpired(a.Trade, b.Trade, w.now()) {
		w.cancelTrade(a, "timed out")
		return
	}
	if err := w.validateTradeCapsules(a.Account, a.Trade.Items); err != nil {
		a.Session.Send(wire.MessagePanel(w.trFor(a, err.Error())))
		b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_Other_Players_Spirits_Seal_Invalid")))
		w.cancelTrade(a, "invalid Celestial capsule at final validation")
		return
	}
	if err := w.validateTradeCapsules(b.Account, b.Trade.Items); err != nil {
		b.Session.Send(wire.MessagePanel(w.trFor(b, err.Error())))
		a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_Other_Players_Spirits_Seal_Invalid")))
		w.cancelTrade(a, "invalid Celestial capsule at final validation")
		return
	}
	aInv, aOK := buildTradeInventory(a.Char, a.Trade, b.Trade)
	bInv, bOK := buildTradeInventory(b.Char, b.Trade, a.Trade)
	aGold, aGoldOK := tradeGold(a.Char.Gold, a.Trade.Gold, b.Trade.Gold)
	bGold, bGoldOK := tradeGold(b.Char.Gold, b.Trade.Gold, a.Trade.Gold)
	if !aOK || !bOK || !aGoldOK || !bGoldOK {
		a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_No_Space_Invalid_Gold_Or_Offer")))
		b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_No_Space_Invalid_Gold_Or_Offer")))
		w.cancelTrade(a, "final validation failed")
		return
	}
	if aGold == a.Char.Gold && bGold == b.Char.Gold &&
		a.Trade.Items == ([maxTradeItems]model.Item{}) && b.Trade.Items == ([maxTradeItems]model.Item{}) {
		if w.criticalWrites != nil && (!bindCriticalPlayer(a).current(w) || !bindCriticalPlayer(b).current(w)) {
			w.cancelTrade(a, "participant identity changed")
			return
		}
		w.finishTrade(a, b)
		return
	}
	if w.criticalWrites != nil {
		if err := w.queueTrade(a, b, aInv, bInv, aGold, bGold); err != nil {
			log.Printf("TRADE submit accounts %q/%q: %v", a.Account.Name, b.Account.Name, err)
			a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_Trade_Could_Not_Saved_No_Items")))
			b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_Trade_Could_Not_Saved_No_Items")))
			w.cancelTrade(a, "persistence admission rejected")
		}
		return
	}

	oldAInv, oldBInv := a.Char.Inv, b.Char.Inv
	oldAGold, oldBGold := a.Char.Gold, b.Char.Gold
	oldACapsules := append([]model.CelestialCapsule(nil), a.Account.CelestialCapsules...)
	oldBCapsules := append([]model.CelestialCapsule(nil), b.Account.CelestialCapsules...)
	a.Char.Inv, b.Char.Inv = aInv, bInv
	a.Char.Gold, b.Char.Gold = aGold, bGold
	if err := w.transferTradeCapsules(a, b, a.Trade.Items); err != nil {
		a.Char.Inv, b.Char.Inv = oldAInv, oldBInv
		a.Char.Gold, b.Char.Gold = oldAGold, oldBGold
		a.Account.CelestialCapsules = oldACapsules
		b.Account.CelestialCapsules = oldBCapsules
		log.Printf("TRADE transfer capsules %q/%q: %v", a.Account.Name, b.Account.Name, err)
		a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_Spirits_Seal_Could_Not_Transferred")))
		b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_Spirits_Seal_Could_Not_Transferred")))
		w.cancelTrade(a, "Celestial capsule transfer failed")
		return
	}
	if err := w.transferTradeCapsules(b, a, b.Trade.Items); err != nil {
		a.Char.Inv, b.Char.Inv = oldAInv, oldBInv
		a.Char.Gold, b.Char.Gold = oldAGold, oldBGold
		a.Account.CelestialCapsules = oldACapsules
		b.Account.CelestialCapsules = oldBCapsules
		log.Printf("TRADE transfer capsules %q/%q: %v", b.Account.Name, a.Account.Name, err)
		a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_Spirits_Seal_Could_Not_Transferred")))
		b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_Spirits_Seal_Could_Not_Transferred")))
		w.cancelTrade(a, "Celestial capsule transfer failed")
		return
	}
	if err := w.saveTradeAccounts(a.Account, b.Account); err != nil {
		a.Char.Inv, b.Char.Inv = oldAInv, oldBInv
		a.Char.Gold, b.Char.Gold = oldAGold, oldBGold
		a.Account.CelestialCapsules = oldACapsules
		b.Account.CelestialCapsules = oldBCapsules
		log.Printf("TRADE save accounts %q/%q: %v", a.Account.Name, b.Account.Name, err)
		a.Session.Send(wire.MessagePanel(w.msgFor(a, "_WG_Save_Failed_Trade_Was_Not_Applied")))
		b.Session.Send(wire.MessagePanel(w.msgFor(b, "_WG_Save_Failed_Trade_Was_Not_Applied")))
		w.cancelTrade(a, "persistence failed")
		return
	}

	w.finishTrade(a, b)
}

func (w *World) finishTrade(a, b *Player) {
	aOfferGold, bOfferGold := a.Trade.Gold, b.Trade.Gold
	w.sendTradeState(a, a, tradeEnd)
	w.sendTradeState(b, b, tradeEnd)
	a.Trade, b.Trade = nil, nil
	for _, p := range []*Player{a, b} {
		if !p.Session.IsClosed() {
			p.Session.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
			p.Session.Send(wire.CloseTrade(p.ID))
		}
	}
	log.Printf("TRADE completed: %s(%d gold) <-> %s(%d gold)",
		a.Char.Name, aOfferGold, b.Char.Name, bOfferGold)
}

// transferTradeCapsules moves snapshots for offered seals to the account that
// receives the items. Capsule IDs are local to each account; on collision,
// the ID is remapped and the received STRUCT_ITEM is updated before saving.
func (w *World) transferTradeCapsules(sender, recipient *Player, offered [maxTradeItems]model.Item) error {
	if sender == nil || recipient == nil || sender.Account == nil || recipient.Account == nil || recipient.Char == nil {
		return errors.New("player unavailable")
	}
	for _, offeredItem := range offered {
		oldID, filled := model.CelestialSealID(offeredItem)
		if !filled {
			continue
		}

		capsule, capsuleIndex := w.capsuleByID(sender.Account, oldID)
		if capsule == nil || capsule.ItemUID != offeredItem.UID {
			return fmt.Errorf("capsule %d does not belong to seal %q", oldID, offeredItem.UID)
		}
		moved := *capsule
		sender.Account.CelestialCapsules = append(sender.Account.CelestialCapsules[:capsuleIndex],
			sender.Account.CelestialCapsules[capsuleIndex+1:]...)

		for _, existing := range recipient.Account.CelestialCapsules {
			if existing.ItemUID == moved.ItemUID || existing.SourceUID == moved.SourceUID {
				return fmt.Errorf("capsule %d conflicts with an existing identity", oldID)
			}
		}
		for i := range recipient.Account.Chars {
			if recipient.Account.Chars[i].UID == moved.SourceUID {
				return fmt.Errorf("sealed character %q is already active in the destination", moved.SourceUID)
			}
		}

		if existing, _ := w.capsuleByID(recipient.Account, moved.ID); existing != nil {
			newID, ok := nextCelestialCapsuleID(recipient.Account)
			if !ok {
				return errors.New("destination account has no free capsule ID")
			}
			moved.ID = newID
		}

		received := false
		for slot := 0; slot < model.PlayerCarrySlots; slot++ {
			item := &recipient.Char.Inv[slot]
			if item.UID != moved.ItemUID {
				continue
			}
			id, ok := model.CelestialSealID(*item)
			if !ok || id != oldID || received {
				return fmt.Errorf("received seal %q is inconsistent", moved.ItemUID)
			}
			item.Eff[0] = model.CelestialSealEffect
			item.Eff[1] = byte(moved.ID >> 8)
			item.Eff[2] = model.CelestialSealEffect
			item.Eff[3] = byte(moved.ID)
			received = true
		}
		if !received {
			return fmt.Errorf("received seal %q not found in Carry", moved.ItemUID)
		}
		recipient.Account.CelestialCapsules = append(recipient.Account.CelestialCapsules, moved)
	}
	return nil
}

type tradeBatchStore interface {
	SaveAccounts(accounts ...*model.Account) error
}

func (w *World) saveTradeAccounts(accounts ...*model.Account) error {
	if err := w.syncPersistenceAllowed("trade accounts"); err != nil {
		return err
	}
	snapshots := accountPersistenceSnapshots(accounts...)
	if batch, ok := w.store.(tradeBatchStore); ok {
		return batch.SaveAccounts(snapshots...)
	}
	if len(snapshots) > 1 {
		return errors.New("store lacks multi-account transactions; trade rejected")
	}
	for _, account := range snapshots {
		if err := w.store.SaveAccount(account); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) onCloseTrade(s *net.Session) {
	if p := w.players[s]; p != nil && !w.criticalTradeReserved(p) {
		w.cancelTrade(p, "canceled by player")
	}
}

func (w *World) cancelTrade(p *Player, reason string) {
	if p == nil || p.Trade == nil || w.criticalTradeReserved(p) {
		return
	}
	w.closeTradeContext(p, reason)
}

// closeTradeContext runs on World after the caller has excluded participant
// writes. Final acknowledged disconnect cleanup may ignore retained disconnect
// intents, which otherwise fence the very trade cancellation it must finish.
func (w *World) closeTradeContext(p *Player, reason string) {
	if p == nil || p.Trade == nil {
		return
	}
	trade := p.Trade
	if invite := trade.invitation.session; invite != nil {
		if peer := w.players[invite]; peer != nil && peer.incomingTrade == trade {
			peer.incomingTrade = nil
			w.sendTradeState(p, peer, tradeEnd)
		}
	}
	w.sendTradeState(p, p, tradeEnd)
	p.Trade = nil
	if trade.id != 0 {
		w.dropCriticalDeferredTradeID(p.Session, trade.id)
	}
	if p.InWorld {
		p.Session.Send(wire.CloseTrade(p.ID))
	}
	if opponent := w.playerByID(trade.OpponentID); trade.invitation.session == nil && opponent != nil && opponent.Trade != nil &&
		opponent.Trade.invitation.session == nil && opponent.Trade.OpponentID == p.ID &&
		(trade.id == 0 || opponent.Trade.id == 0 || opponent.Trade.id == trade.id) {
		w.sendTradeState(opponent, opponent, tradeEnd)
		oppTradeID := opponent.Trade.id
		if oppTradeID == 0 {
			oppTradeID = trade.id
		}
		opponent.Trade = nil
		if oppTradeID != 0 {
			w.dropCriticalDeferredTradeID(opponent.Session, oppTradeID)
		}
		if opponent.InWorld {
			opponent.Session.Send(wire.CloseTrade(opponent.ID))
		}
	}
	log.Printf("TRADE canceled for player=%d: %s", p.ID, reason)
}

func (w *World) activeTradeOpponent(p *Player) *Player {
	if p == nil || p.Trade == nil || p.Trade.invitation.session != nil {
		return nil
	}
	opponent := w.playerByID(p.Trade.OpponentID)
	if opponent == nil || opponent.Trade == nil || opponent.Trade.invitation.session != nil || opponent.Trade.OpponentID != p.ID {
		return nil
	}
	if p.Trade.id != 0 && opponent.Trade.id != 0 && p.Trade.id != opponent.Trade.id {
		return nil
	}
	return opponent
}

func (w *World) activeTradePair(p *Player) (*Player, uint64) {
	opponent := w.activeTradeOpponent(p)
	if opponent == nil {
		return nil, 0
	}
	id := p.Trade.id
	if id == 0 {
		id = opponent.Trade.id
	}
	if id == 0 {
		id = nextTradeID.Add(1)
	}
	p.Trade.id = id
	opponent.Trade.id = id
	return opponent, id
}

// A reciprocal context is shared even when only one participant has a pending
// account write. Do not cancel it from the other player's timeout or command.
func (w *World) criticalTradeReserved(p *Player) bool {
	return w.criticalPlayerReserved(p) || w.criticalPlayerReserved(w.activeTradeOpponent(p))
}

func (w *World) criticalTradeConflict(p *Player) criticalConflict {
	if conflict := w.criticalPlayerConflict(p); conflict != noConflict {
		return conflict
	}
	if opponent := w.activeTradeOpponent(p); opponent != nil {
		return w.criticalPlayerConflict(opponent)
	}
	return noConflict
}

func (w *World) tickTrades(now time.Time) {
	for _, p := range w.players {
		if p.Trade != nil && !p.Trade.ExpiresAt.IsZero() && !now.Before(p.Trade.ExpiresAt) {
			w.cancelTrade(p, "timed out")
		}
	}
}
