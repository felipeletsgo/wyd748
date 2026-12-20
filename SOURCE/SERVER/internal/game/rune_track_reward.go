package game

import (
	"log"
	"reflect"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// A settled room can close before an eligible character can take the award.
// The World holds those awards by character UID for the lifetime of the process.
type runeTrackReward struct {
	items [2]model.Item
	gold  uint32
}

func (w *World) retainRuneTrackRewards(inst *ItemInstance, party *runeTrackParty) {
	config := w.uxmal.Uxmal
	runes := config.Runes[inst.UxmalRoom]
	if len(runes) == 0 {
		return
	}
	for _, member := range w.runeTrackMembers(inst, party) {
		reward := &runeTrackReward{items: [2]model.Item{{Index: runes[w.intn(len(runes))]}}}
		if runeTrackRef(member) == party.Leader {
			reward.gold = party.Gold
			if inst.UxmalRoom < 6 {
				reward.items[1] = model.Item{Index: config.TicketItem}
				setItemSanc(&reward.items[1], config.TicketNextSanc[inst.UxmalRoom])
			}
		}
		if w.runeTrackRewards == nil {
			w.runeTrackRewards = make(map[string][]*runeTrackReward)
		}
		uid := member.Char.UID
		w.runeTrackRewards[uid] = append(w.runeTrackRewards[uid], reward)
	}
	party.PendingReward = false
}

func (w *World) deliverRuneTrackRewards(now time.Time) {
	if len(w.runeTrackRewards) == 0 || now.Before(w.nextRuneTrackReward) || w.shuttingDown {
		return
	}
	w.nextRuneTrackReward = now.Add(time.Second)
	for uid, pending := range w.runeTrackRewards {
		p := w.playersByCharacterUID[uid]
		if p == nil || p.Char == nil || p.Char.UID != uid || w.runeTrackPlayer(runeTrackRef(p)) != p ||
			p.Account == nil || p.Session == nil || p.Session.IsClosed() || w.gameplaySpaceForPlayer(p) != "" ||
			w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
			continue
		}
		w.deliverRuneTrackReward(p, uid, pending[0])
	}
}

// Start the pickup window when players can first see the reward.
func (w *World) publishRuneDrops(drops []*GroundItem) {
	if len(drops) == 0 {
		return
	}
	now := w.now()
	for _, drop := range drops {
		drop.criticalDrop = 0
		drop.Expire = now.Add(groundItemLifetime)
		if drop.OwnerUID != "" {
			drop.ProtectedUntil = now.Add(groundItemProtection)
		}
		w.scheduleGroundItemExpiry(drop)
		w.publishItemSpawn(drop)
	}
}

func (w *World) deliverRuneTrackReward(p *Player, uid string, reward *runeTrackReward) {
	before := accountStateSnapshot(p.Account)
	proposal := accountStateSnapshot(p.Account)
	char := &proposal.Chars[p.CharSlot]
	var drops []*GroundItem
	release := func() {
		for _, drop := range drops {
			drop.criticalDrop = 0
			w.unregisterGroundItem(drop)
		}
	}
	for _, descriptor := range reward.items {
		if descriptor.Index == 0 {
			continue
		}
		item, err := materializeItem(descriptor)
		if err != nil {
			release()
			return
		}
		if slot := firstFreeVisibleInventorySlot(char); slot >= 0 {
			char.Inv[slot] = item
			continue
		}
		drop := w.createGroundDropCell(p.X, p.Y, item, false, "", ownerOf(p))
		if drop == nil {
			release()
			return
		}
		drop.criticalDrop = 1
		drops = append(drops, drop)
	}
	if reward.gold != 0 {
		char.Gold = uint32(min(uint64(2_000_000_000), uint64(char.Gold)+uint64(reward.gold)))
	}
	check := func() error {
		claims := w.runeTrackRewards[uid]
		if len(claims) == 0 || claims[0] != reward || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
			return errCriticalPersistenceIdentity
		}
		for _, drop := range drops {
			if w.groundItems[drop.ID] != drop || drop.criticalDrop != 1 {
				return errCriticalPersistenceIdentity
			}
		}
		return nil
	}
	publish := func() {
		claims := w.runeTrackRewards[uid]
		if len(claims) == 1 {
			delete(w.runeTrackRewards, uid)
		} else {
			claims[0] = nil
			w.runeTrackRewards[uid] = claims[1:]
		}
		if accountCarryOrGoldChanged(before, proposal) {
			w.closeTradeContext(p, "Rune Track reward")
		}
		w.publishRuneDrops(drops)
		w.publishRuneReward(p, &before.Chars[p.CharSlot], drops)
	}
	if w.criticalWrites == nil {
		if err := w.saveAccountsAtomic(proposal); err != nil {
			release()
			log.Printf("Rune Track deferred reward: %v", err)
			return
		}
		installAccountInPlace(p.Account, proposal)
		publish()
		return
	}
	write := criticalWrite{accounts: []*model.Account{proposal}}
	_, err := w.submitCriticalSharedWriteWithRejection(write, []*Player{p}, func(criticalPersistenceResult) error {
		if err := check(); err != nil {
			return err
		}
		if !installAccountInPlace(p.Account, proposal) {
			return errCriticalPersistenceIdentity
		}
		return nil
	}, func(criticalPersistenceResult) error {
		publish()
		return nil
	}, func(result criticalPersistenceResult) error {
		if err := check(); err != nil {
			return err
		}
		release()
		log.Printf("Rune Track deferred reward rejected: %v", result.err)
		return nil
	})
	if err != nil {
		release()
	}
}

func (w *World) publishRuneReward(p *Player, before *model.Char, drops []*GroundItem) {
	if !p.InWorld || p.Session == nil || p.Session.IsClosed() {
		return
	}
	var ticket uint16
	if w.uxmal != nil && w.uxmal.Uxmal != nil {
		ticket = w.uxmal.Uxmal.TicketItem
	}
	ticketStored := false
	for slot, item := range p.Char.Inv {
		if item != before.Inv[slot] {
			ticketStored = ticketStored || item.Index == ticket
			p.Session.Send(wire.SendItem(p.ID, placeInv, byte(slot), item))
		}
	}
	p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	runeFloor, ticketFloor := false, false
	for _, drop := range drops {
		if drop.OwnerUID != p.Char.UID {
			continue
		}
		if drop.Item.Index == ticket {
			ticketFloor = true
		} else {
			runeFloor = true
		}
	}
	key := "_WG_Rune_Track_Completed_Rune_Received"
	switch {
	case runeFloor && ticketFloor:
		key = "_WG_Rune_Both_Floor"
	case ticketFloor:
		key = "_WG_Rune_Ticket_Floor"
	case runeFloor && ticketStored:
		key = "_WG_Rune_Floor_Ticket_Stored"
	case runeFloor:
		key = "_WG_Rune_Floor"
	case ticketStored:
		key = "_WG_Rune_Both_Stored"
	}
	p.Session.Send(wire.MessagePanel(w.msgFor(p, key)))
}
