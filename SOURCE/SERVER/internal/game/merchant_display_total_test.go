package game

import (
	"encoding/binary"
	"testing"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestMerchantDisplayedTotalMatrix(t *testing.T) {
	count := 0
	for selector := uint32(0); selector < 256; selector++ {
		kind, ok := shopTypeForMerchant(selector)
		if !ok || kind != wire.ShopNormal {
			continue
		}
		for _, id := range []uint16{4010, 4011, 4026, 4027, 4028, 4029} {
			for _, owner := range []uint32{0, 1} {
				for discount := 0; discount <= 26; discount++ {
					if discount > 0 && discount < 6 {
						continue
					}
					const price = 100003
					w, st, p, m := cityEconomyFixture(t, model.ItemDef{Index: id, Price: price})
					m.Def.Score.Merchant = selector
					w.guilds.Wars.Cities.Territories[0].Owner = uint16(owner)
					p.Char.Gold = 200000
					if discount != 0 {
						p.Char.Class = 3
						p.Char.LearnedSkill = 1 << 11
						effectiveScore(p.Char).Mastery[2] = uint32(discount-6) * 10
					}
					p.shopGeneration = 1
					stock := m.Def.Vende
					q, list := w.buildShopQuote(p, m, stock, kind, wire.ShopList(stock, 0, kind))
					p.shopQuote = q
					shown := binary.LittleEndian.Uint32(list[244:])
					base := uint32(price * (100 - discount) / 100)
					want := base + base*owner*cityWarTaxRate/100
					w.onQuotedBuy(p.Session, fixtureBuy(m.ID, stock[0], shown))
					if shown != want || uint32(p.Char.Gold)+shown != 200000 || st.gameSaves != int(owner) || p.Char.Inv[0].Index != id {
						t.Fatalf("selector %d id %d owner %d discount %d got %d want %d gold %d saves %d", selector, id, owner, discount, shown, want, p.Char.Gold, st.gameSaves)
					}
					count++
				}
			}
		}
	}
	if count != 16*6*2*22 {
		t.Fatal(count)
	}
}
