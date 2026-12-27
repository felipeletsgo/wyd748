package game

import (
	"errors"
	"fmt"
	"log"
	"maps"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// Owner rule: this merchant charges the honor that ghost shops give, and no
// gold, city tax or trade discount applies to its goods.
type honorShopRole struct {
	Template string            `json:"template"`
	Prices   map[uint16]uint32 `json:"prices"`
}

func (r honorShopRole) validate(w *World) error {
	if r.Template == "" && len(r.Prices) == 0 {
		return nil
	}
	def := w.npcTemplate(r.Template)
	if def == nil || def.Score == nil || def.Tipo != model.TipoNPC {
		return fmt.Errorf("honorShop has an invalid template reference %q", r.Template)
	}
	if kind, ok := shopTypeForMerchant(def.Score.Merchant); !ok || kind != wire.ShopNormal {
		return fmt.Errorf("honorShop template %q is not a normal shop", r.Template)
	}
	if len(r.Prices) == 0 {
		return fmt.Errorf("honorShop has no prices")
	}
	for index, price := range r.Prices {
		if _, exists := w.items[index]; !exists || price == 0 || price > model.MaxQuestCounter {
			return fmt.Errorf("honorShop has an invalid price %d for item %d", price, index)
		}
	}
	return nil
}

func (w *World) isHonorShop(m *Mob) bool {
	return mobHasTemplate(m, w.npcRoles.HonorShop.Template)
}

// buyWithHonor completes a purchase from the honor merchant. An item without a
// configured price is not for sale, so new stock can never be free.
func (w *World) buyWithHonor(s *net.Session, p *Player, pkt []byte, index int, item model.Item, merchant, sellSlot uint16) {
	price := w.npcRoles.HonorShop.Prices[item.Index]
	if price == 0 || !p.shopQuote.accepts(pkt, index, item, uint64(price)) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Shop_Item_No_Longer_Available")))
		return
	}
	w.cancelTrade(p, "shop purchase")
	balance := counterBalance(p, honorCounter)
	if balance < price {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Not_Enough_Honor", price, balance)))
		return
	}
	if err := w.commitHonorPurchase(p, item, price, merchant, sellSlot); err != nil {
		log.Printf("[#%d] honor purchase item=%d: %v", s.ID, item.Index, err)
		key := "_WG_Purchase_Could_Not_Submitted_Please_Try"
		if errors.Is(err, errShopInventoryFull) {
			key = "_WG_Inventory_Full_3"
		}
		s.Send(wire.MessagePanel(w.msgFor(p, key)))
	}
}

// commitHonorPurchase saves the item and the honor debit in one transaction.
// Honor lives in the character sidecar, so the account alone cannot hold it.
func (w *World) commitHonorPurchase(p *Player, item model.Item, price uint32, merchant, sellSlot uint16) error {
	proposed, err := criticalShopProposal(p)
	if err != nil {
		return err
	}
	ch := &proposed.Chars[p.CharSlot]
	dst := addToInv(ch, item)
	if dst < 0 {
		return errShopInventoryFull
	}
	detached := &Player{Char: ch, SpecialCoins: maps.Clone(p.SpecialCoins)}
	if !spendCounters(detached, map[string]uint32{honorCounter: price}) {
		return fmt.Errorf("honor balance is below %d", price)
	}
	apply := func() { p.Char.Inv[dst], p.SpecialCoins = ch.Inv[dst], detached.SpecialCoins }
	publish := func() {
		publishShopPurchase(p, merchant, sellSlot, dst)
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Honor_Balance", counterBalance(p, honorCounter))))
		log.Printf("[#%d] bought item %d for %d honor -> inv[%d]", p.Session.ID, item.Index, price, dst)
	}
	state := buildCharState(detached, w.now())
	if w.criticalWrites == nil {
		if err := w.saveAccountAndCharStateForUID(proposed, ch.UID, state); err != nil {
			return err
		}
		apply()
		publish()
		return nil
	}
	if !w.criticalStoreHasSidecars() {
		return errCriticalPersistenceIdentity
	}
	return w.queueCriticalAccountWrite(p, proposed, criticalWrite{
		character: &criticalCharacterState{uid: ch.UID, state: state},
	}, "honor merchant purchase", "Save failed. The purchase was not applied.", apply, publish, false, criticalAccountMutationHooks{})
}
