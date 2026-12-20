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

func (w *World) salePolicyForMerchant(m *Mob) byte {
	if w != nil && m != nil && mobHasTemplate(m, w.npcRoles.HellGateProtector) {
		return wire.MerchantPricePolicyHellGateDionys
	}
	return wire.MerchantPricePolicyStandard
}

// merchantSaleQuote computes the authoritative sale price and city treasury
// share for a server-selected pricing policy, preserving Dionys bands,
// passive trade bonuses, zero-resale exclusions, and city tax.
func merchantSaleQuote(ch *model.Char, itemID uint16, catalogPrice uint64, exists bool,
	policy byte, taxRate uint32, taxed bool) (basePrice, netPrice, treasury uint64) {
	if exists {
		basePrice = catalogPrice / 4 // WYD sale price is 25% of purchase price.
	}
	if policy == wire.MerchantPricePolicyHellGateDionys {
		basePrice = dionysSalePrice(basePrice)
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

// Quote one unit first. Scaling after all rounding keeps every partition additive.
func (w *World) inventorySaleQuote(ch *model.Char, item model.Item, policy byte, taxRate uint32, taxed bool) (base, net, treasury uint64, valid bool) {
	def, exists := w.items[item.Index]
	base, net, treasury = merchantSaleQuote(ch, item.Index, uint64(def.Price), exists, policy, taxRate, taxed)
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
