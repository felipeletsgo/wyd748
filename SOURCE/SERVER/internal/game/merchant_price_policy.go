package game

import (
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// merchantPricePolicyForMob derives the authoritative merchant sale pricing
// policy and city tax rate from template roles and territory, independent of
// the merchant's visible display name.
func (w *World) merchantPricePolicyForMob(m *Mob) (policy, taxRate byte, ok bool) {
	if w == nil || m == nil || m.Dead || m.Def == nil || m.ID < wire.MerchantPricePolicyMinMerchantID {
		return 0, 0, false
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
	if !ok {
		return 0, 0, false
	}
	if _, tax, taxed := w.cityShopTax(m); taxed {
		if tax > uint32(wire.MerchantPricePolicyMaxTaxRate) {
			tax = uint32(wire.MerchantPricePolicyMaxTaxRate)
		}
		taxRate = byte(tax)
	}
	return policy, taxRate, true
}

func (w *World) merchantPricePolicyPacket(m *Mob) []byte {
	policy, taxRate, ok := w.merchantPricePolicyForMob(m)
	if !ok {
		return nil
	}
	return wire.MerchantPricePolicy(m.ID, policy, taxRate)
}

// merchantSaleQuote computes the authoritative sale price and city treasury
// share, including passive trade bonuses, zero-resale exclusions, and city tax.
// packUnits is the number of units that the catalog price pays.
func merchantSaleQuote(ch *model.Char, itemID uint16, catalogPrice, packUnits uint64, exists bool,
	taxRate uint32, taxed bool) (basePrice, netPrice, treasury uint64) {
	if exists {
		basePrice = catalogPrice / 4 / packUnits // WYD sale price is 25% of purchase price.
	}
	basePrice = passiveMerchantSalePrice(ch, itemID, basePrice)
	basePrice = zeroResaleMerchantPrice(int(itemID), basePrice)
	netPrice = basePrice
	if taxed {
		tax := basePrice * uint64(taxRate) / 100
		netPrice -= tax
		treasury = tax / 4
	}
	return basePrice, netPrice, treasury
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
func (w *World) inventorySaleQuote(ch *model.Char, item model.Item, taxRate uint32, taxed bool) (base, net, treasury uint64, valid bool) {
	def, exists := w.items[item.Index]
	base, net, treasury = merchantSaleQuote(ch, item.Index, uint64(def.Price), w.catalogPackUnits(item.Index), exists, taxRate, taxed)
	if !w.isStackableItem(item.Index) {
		return base, net, treasury, true
	}
	for i := 0; i < len(item.Eff); i += 2 {
		if item.Eff[i] != effectAmount {
			continue
		}
		_, count, ok := stackSignature(item)
		if !ok {
			return 0, 0, 0, false
		}
		n := uint64(count)
		return base * n, net * n, treasury * n, true
	}
	return base, net, treasury, true
}
