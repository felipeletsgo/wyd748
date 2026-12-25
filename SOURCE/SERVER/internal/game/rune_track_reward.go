package game

import (
	"errors"
	"log"
	"maps"
	"reflect"
	"slices"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// A settled room can close before an eligible character can take the award.
// The World holds those awards by character UID. The globals row of the channel
// saves them, and the transaction that pays one removes it from that row.
// An award never changes after creation.
type runeTrackReward struct {
	items [2]model.Item
	gold  uint32
}

// appendRuneTrackClaims adds the unpaid awards to the claims of the globals row.
func (w *World) appendRuneTrackClaims(claims []model.HellGateRewardClaim) []model.HellGateRewardClaim {
	for _, uid := range slices.Sorted(maps.Keys(w.runeTrackRewards)) {
		for _, reward := range w.runeTrackRewards[uid] {
			saved := &model.RuneTrackReward{Gold: reward.gold}
			for _, item := range reward.items {
				if item.Index != 0 {
					saved.Items = append(saved.Items, item)
				}
			}
			claims = append(claims, model.HellGateRewardClaim{CharacterUID: uid, RuneTrack: saved})
		}
	}
	return claims
}

// restoreRuneTrackClaims takes the Rune Track awards and returns the others.
func (w *World) restoreRuneTrackClaims(claims []model.HellGateRewardClaim) []model.HellGateRewardClaim {
	var others []model.HellGateRewardClaim
	for _, claim := range claims {
		if claim.RuneTrack == nil {
			others = append(others, claim)
			continue
		}
		reward := &runeTrackReward{gold: claim.RuneTrack.Gold}
		copy(reward.items[:], claim.RuneTrack.Items)
		w.addRuneTrackReward(claim.CharacterUID, reward)
	}
	return others
}

func (w *World) addRuneTrackReward(uid string, reward *runeTrackReward) {
	if w.runeTrackRewards == nil {
		w.runeTrackRewards = make(map[string][]*runeTrackReward)
	}
	w.runeTrackRewards[uid] = append(w.runeTrackRewards[uid], reward)
}

// removeRuneTrackReward drops the oldest award of one character.
func (w *World) removeRuneTrackReward(uid string) {
	if rest := w.runeTrackRewards[uid][1:]; len(rest) != 0 {
		w.runeTrackRewards[uid] = rest
	} else {
		delete(w.runeTrackRewards, uid)
	}
}

// runeTrackRewardsSaved reports that the globals row holds every chosen award.
// Otherwise it starts the save. A rejected save stays dirty for the next tick.
func (w *World) runeTrackRewardsSaved() bool {
	if w.criticalWrites == nil {
		w.flushInstanceStateIfDirty()
	}
	version, dirty := w.instanceDirtyRuntimes[""]
	if dirty && w.criticalWrites != nil && !w.criticalInstanceRuntimeReserved("") {
		if err := w.queueHellGateRewardCheckpoint("", version); err != nil &&
			!errors.Is(err, errCriticalPersistenceBusy) && !errors.Is(err, errCriticalPersistenceFull) {
			log.Printf("Rune Track awards wait for a save: %v", err)
		}
	}
	return !dirty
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
		w.addRuneTrackReward(member.Char.UID, reward)
		inst.RuneTrack.RewardsUnsaved = true
		w.markInstanceGlobalsDirty()
	}
	party.PendingReward = false
}

func (w *World) deliverRuneTrackRewards(now time.Time) {
	if w.shuttingDown {
		return
	}
	// A fixed order lets the economy simulation repeat a seed.
	for _, uid := range slices.Sorted(maps.Keys(w.runeTrackRewards)) {
		pending := w.runeTrackRewards[uid]
		// Every claim is in one row, so one award is in progress at a time.
		if w.criticalInstanceRuntimeReserved("") {
			return
		}
		p := w.playersByCharacterUID[uid]
		if p == nil || p.Char == nil || p.Char.UID != uid || w.runeTrackPlayer(runeTrackRef(p)) != p ||
			p.Account == nil || p.Session == nil || p.Session.IsClosed() || w.gameplaySpaceForPlayer(p) != "" ||
			w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) || p.runeTrackRetry.waiting(uid, now) {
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
		p.runeTrackRetry.postpone(uid, w.now())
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
		p.runeTrackRetry = claimRetry{}
		if accountCarryOrGoldChanged(before, proposal) {
			w.closeTradeContext(p, "Rune Track reward")
		}
		w.publishRuneDrops(drops)
		w.publishRuneReward(p, &before.Chars[p.CharSlot], drops)
	}
	claims := w.runeTrackRewards[uid]
	w.removeRuneTrackReward(uid)
	if w.criticalWrites == nil {
		if err := w.saveAccountsAndInstanceState(proposal); err != nil {
			w.runeTrackRewards[uid] = claims
			release()
			log.Printf("Rune Track deferred reward: %v", err)
			return
		}
		installAccountInPlace(p.Account, proposal)
		publish()
		return
	}
	write := criticalWrite{accounts: []*model.Account{proposal}, instances: w.instanceStateSnapshot(),
		instanceKeys: []store.InstanceParticipant{{Channel: w.instanceRowChannel()}},
		economy:      economy(model.EconomyReasonWorldEvent, "Rune Track reward")}
	w.runeTrackRewards[uid] = claims // unpaid until the commit is known
	_, err := w.submitCriticalSharedWriteWithRejection(write, []*Player{p}, func(criticalPersistenceResult) error {
		if err := check(); err != nil {
			return err
		}
		if !installAccountInPlace(p.Account, proposal) {
			return errCriticalPersistenceIdentity
		}
		w.removeRuneTrackReward(uid)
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
