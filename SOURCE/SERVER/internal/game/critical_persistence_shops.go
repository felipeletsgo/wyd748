package game

import (
	"fmt"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Merchant proposals are private until the worker confirms the account write.
func criticalShopProposal(p *Player) (*model.Account, error) {
	if p == nil || p.Account == nil || p.Char == nil || !p.holdsCharSlot() {
		return nil, errCriticalPersistenceIdentity
	}
	return accountStateSnapshot(p.Account), nil
}

func (w *World) queueShopPurchase(p *Player, item model.Item, total uint64, merchant, sellSlot uint16) error {
	proposed, err := criticalShopProposal(p)
	if err != nil {
		return err
	}
	ch := &proposed.Chars[p.CharSlot]
	if item.Index == 0 || total > uint64(maxCharacterGold) || total > uint64(ch.Gold) {
		return fmt.Errorf("invalid shop purchase")
	}
	dst := addToInv(ch, item)
	if dst < 0 {
		return errShopInventoryFull
	}
	ch.Gold = goldAfterCost(ch.Gold, uint32(total))
	return w.submitCriticalShopItem(p, proposed, dst, "Save failed. The purchase was not applied.", "merchant purchase", func() {
		publishShopPurchase(p, merchant, sellSlot, dst)
	})
}

func (w *World) queueShopSale(p *Player, src int, net uint64) error {
	proposed, err := criticalShopProposal(p)
	if err != nil {
		return err
	}
	ch := &proposed.Chars[p.CharSlot]
	if src < 0 || src >= model.PlayerCarrySlots || ch.Inv[src].Index == 0 ||
		net > uint64(maxCharacterGold) || uint64(ch.Gold) > uint64(maxCharacterGold)-net {
		return fmt.Errorf("invalid shop sale")
	}
	ch.Inv[src], ch.Gold = model.Item{}, goldAfterCredit(ch.Gold, uint32(net))
	return w.submitCriticalShopItem(p, proposed, src, "Save failed. The inventory was not changed.", "shop sale", func() {
		p.Session.Send(wire.SendItem(p.ID, placeInv, byte(src), p.Char.Inv[src]))
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	})
}

// Publication is actor-owned and never included in the worker's snapshot.
// Install just the economic fields, preserving live identity and positions.
func (w *World) submitCriticalShopItem(p *Player, proposed *model.Account, slot int, rejected, operation string, publish func()) error {
	item, gold := proposed.Chars[p.CharSlot].Inv[slot], proposed.Chars[p.CharSlot].Gold
	apply := func() { p.Char.Inv[slot], p.Char.Gold = item, gold }
	reject := w.rejectDetachedProposal("merchant transaction", rejected, w.resendInventory, p)
	return w.queueCriticalSlotWrite(p, proposed, operation, apply, publish, reject)
}
