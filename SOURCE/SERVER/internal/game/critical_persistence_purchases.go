package game

import "wydgo/internal/model"

// Hell Gate purchases do not credit a treasury.
func (w *World) queueHellStorePurchase(p *Player, item model.Item, dst int, price uint64, option int) error {
	if !p.holdsCharSlot() {
		return errCriticalPersistenceIdentity
	}
	proposed := accountStateSnapshot(p.Account)
	character := &proposed.Chars[p.CharSlot]
	character.Inv[dst] = item
	character.Gold = goldAfterCost(character.Gold, uint32(price))
	gold := character.Gold
	return w.queueCriticalSlotWrite(p, proposed, "Hell Gate store purchase", func() {
		p.Char.Inv[dst], p.Char.Gold = item, gold
	}, func() {
		publishHellStorePurchase(p, option, item, price, dst)
	}, w.rejectDetachedProposal("Hell Store purchase", "Save failed. The purchase was not applied.", w.resendInventory, p))
}
