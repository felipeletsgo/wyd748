package game

import "wydgo/internal/model"

// Plan both aggregates privately, including seal ownership and account-local ID
// remapping. Workers receive neither live players nor trade continuations.
func (w *World) queueTrade(a, b *Player, aInv, bInv [model.MaxCarry]model.Item, aGold, bGold uint32) error {
	for _, p := range []*Player{a, b} {
		if p == nil || p.Account == nil || p.Char == nil || p.Trade == nil ||
			p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			return errCriticalPersistenceIdentity
		}
	}
	aTrade, bTrade := a.Trade, b.Trade
	aOffer, bOffer := *aTrade, *bTrade
	aAccount, bAccount := accountStateSnapshot(a.Account), accountStateSnapshot(b.Account)
	aCopy := &Player{Account: aAccount, Char: &aAccount.Chars[a.CharSlot]}
	bCopy := &Player{Account: bAccount, Char: &bAccount.Chars[b.CharSlot]}
	aCopy.Char.Inv, bCopy.Char.Inv = aInv, bInv
	aCopy.Char.Gold, bCopy.Char.Gold = aGold, bGold
	if err := w.transferTradeCapsules(aCopy, bCopy, aOffer.Items); err != nil {
		return err
	}
	if err := w.transferTradeCapsules(bCopy, aCopy, bOffer.Items); err != nil {
		return err
	}
	rejected := w.rejectDetachedProposal("trade", "Save failed. The inventory was not changed.", w.resendInventory, a, b)
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{aAccount, bAccount}, economy: economy(model.EconomyReasonTrade, "player trade")}, []*Player{a, b}, false,
		func(criticalPersistenceResult) error {
			// Identity binding protects accounts/characters; this separately binds
			// the shared trade context before either economic result is installed.
			if a.Trade != aTrade || b.Trade != bTrade || *aTrade != aOffer || *bTrade != bOffer {
				return errCriticalPersistenceIdentity
			}
			aBefore, bBefore := a.Char.Inv, b.Char.Inv
			a.Char.Inv, b.Char.Inv = aCopy.Char.Inv, bCopy.Char.Inv
			w.dropRetargetedItemPackets(a, aBefore)
			w.dropRetargetedItemPackets(b, bBefore)
			a.Char.Gold, b.Char.Gold = aGold, bGold
			a.Account.CelestialCapsules, b.Account.CelestialCapsules = aAccount.CelestialCapsules, bAccount.CelestialCapsules
			w.finishTrade(a, b)
			return nil
		}, nil, func(result criticalPersistenceResult) error {
			// Nothing moved. Close the confirmed offers so both players review
			// a fresh trade instead of resubmitting the rejected one.
			if a.Trade == aTrade && b.Trade == bTrade {
				w.closeTradeContext(a, "save rejected")
			}
			return rejected(result)
		})
	return err
}
