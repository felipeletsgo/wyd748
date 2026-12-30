package game

import (
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// merchantPricePolicyForMob derives the authoritative merchant sale pricing
// policy from template roles, independent of the merchant's visible name.
func (w *World) merchantPricePolicyForMob(m *Mob) (policy byte, ok bool) {
	if w == nil || m == nil || m.Dead || m.Def == nil || m.ID < wire.MerchantPricePolicyMinMerchantID {
		return 0, false
	}
	switch {
	case mobHasTemplate(m, w.npcRoles.HellGateProtector):
		policy = wire.MerchantPricePolicyHellGateDionys
		ok = true
	case mobHasTemplate(m, w.npcRoles.HellGateShop):
		policy = wire.MerchantPricePolicyStandard
		ok = true
	case w.isHonorShop(m):
		policy = wire.MerchantPricePolicyHonor
		ok = true
	case m.Def.Score != nil:
		if _, isShop := shopTypeForMerchant(m.Def.Score.Merchant); isShop {
			policy = wire.MerchantPricePolicyStandard
			ok = true
		}
	}
	return policy, ok
}

func (w *World) merchantPricePolicyPacket(m *Mob) []byte {
	policy, ok := w.merchantPricePolicyForMob(m)
	if !ok {
		return nil
	}
	return wire.MerchantPricePolicy(m.ID, policy, 0) // No merchant charges a tax.
}

// merchantSaleQuote computes the authoritative sale price, including
// passive trade bonuses and zero-resale exclusions.
// packUnits is the number of units that the catalog price pays.
func merchantSaleQuote(ch *model.Char, itemID uint16, catalogPrice, packUnits uint64, exists bool) uint64 {
	basePrice := uint64(0)
	if exists {
		basePrice = catalogPrice / 4 / packUnits // WYD sale price is 25% of purchase price.
	}
	basePrice = passiveMerchantSalePrice(ch, itemID, basePrice)
	return zeroResaleMerchantPrice(int(itemID), basePrice)
}

// catalogPackUnits returns the units that one catalog price pays.
// EF_AMOUNT gives that amount for a pack, such as five units of mount feed.
func (w *World) catalogPackUnits(index uint16) uint64 {
	if !w.isStackableItem(index) {
		return 1
	}
	return uint64(max(1, itemAbility(model.Item{}, w.items[index], "EF_AMOUNT")))
}

// shopCatalogPrice scales the catalog price to the amount in the shop slot.
// Scrolls, potions and unstackable products keep one price for the slot.
func (w *World) shopCatalogPrice(item model.Item) uint64 {
	price := uint64(w.items[item.Index].Price)
	if !w.isStackableItem(item.Index) || isScrollOrPotion(int(item.Index)) {
		return price
	}
	_, count, ok := stackSignature(item)
	if !ok {
		return price
	}
	pack := w.catalogPackUnits(item.Index)
	return (price*uint64(count) + pack - 1) / pack
}

// merchantPurchasePrice applies the trade discount to one shop slot. The
// discount never goes below the gold that the slot gives on use. A silver bar
// gives its full price, so a discount on it would create gold.
func (w *World) merchantPurchasePrice(ch *model.Char, item model.Item) uint64 {
	price, value := w.shopCatalogPrice(item), uint64(w.itemGoldValue(item))
	// Each use spends one unit of the amount, also on an unstackable item.
	for i := 0; i < len(item.Eff); i += 2 {
		if item.Eff[i] == effectAmount {
			value *= uint64(max(item.Eff[i+1], 1))
			break
		}
	}
	return max(passiveMerchantPurchasePrice(ch, price), value)
}

// itemGoldValue returns the gold that one use or pickup of the item gives.
func (w *World) itemGoldValue(item model.Item) uint32 {
	def, exists := w.items[item.Index]
	rule, _, registered := w.volatiles.Rule(item.Index)
	if !exists || !registered {
		return 0
	}
	if rule.Action == "gold" || rule.Action == "ground_gold" {
		return volatileGoldValue(rule, item, def)
	}
	return rule.Gold
}

// Quote one unit first. Scaling after all rounding keeps every partition additive.
func (w *World) inventorySaleQuote(ch *model.Char, item model.Item) (price uint64, valid bool) {
	def, exists := w.items[item.Index]
	price = merchantSaleQuote(ch, item.Index, uint64(def.Price), w.catalogPackUnits(item.Index), exists)
	if !w.isStackableItem(item.Index) {
		return price, true
	}
	for i := 0; i < len(item.Eff); i += 2 {
		if item.Eff[i] != effectAmount {
			continue
		}
		_, count, ok := stackSignature(item)
		if !ok {
			return 0, false
		}
		return price * uint64(count), true
	}
	return price, true
}
