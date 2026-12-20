package game

import (
	"log"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Cargo never equips items directly. The World validates slots, locks, and
// banker access before preparing this write. Trade closes on acknowledgement.
func (w *World) queueCargoItemSwap(p *Player, st, sp, dt, dp byte, targetID uint16) error {
	if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] ||
		(st != placeStorage && dt != placeStorage) || st == placeEquip || dt == placeEquip {
		return errCriticalPersistenceIdentity
	}
	src, dst := playerSlotOf(p, st, sp), playerSlotOf(p, dt, dp)
	if src == nil || dst == nil {
		return errCriticalPersistenceIdentity
	}
	if (src == dst || (*src == (model.Item{}) && *dst == (model.Item{}))) && bindCriticalPlayer(p).current(w) {
		p.Session.Send(wire.SwapItem(p.ID, st, sp, dt, dp, targetID))
		return nil
	}
	proposed := accountStateSnapshot(p.Account)
	planned := &Player{Account: proposed, Char: &proposed.Chars[p.CharSlot]}
	plannedSrc, plannedDst := playerSlotOf(planned, st, sp), playerSlotOf(planned, dt, dp)
	*plannedSrc, *plannedDst = *plannedDst, *plannedSrc
	sourceItem, destinationItem := *plannedSrc, *plannedDst
	return w.queueCriticalSlotWrite(p, proposed, "cargo item move",
		func() {
			// Actor-only pointers stay fenced through identity-checked delivery.
			// Never replace the live aggregate with a normalized worker snapshot.
			*src, *dst = sourceItem, destinationItem
		}, func() {
			p.Session.Send(wire.SwapItem(p.ID, st, sp, dt, dp, targetID))
			log.Printf("[#%d] SWAP ok %d/%d <-> %d/%d", p.Session.ID, st, sp, dt, dp)
		}, w.rejectDetachedProposal("cargo item move", "Save failed. The inventory was not changed.", func(p *Player) {
			resendSlots(p, st, sp, dt, dp)
		}, p))
}
