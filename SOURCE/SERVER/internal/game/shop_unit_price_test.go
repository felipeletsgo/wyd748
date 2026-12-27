package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func shopPriceWorld(t *testing.T) *World {
	t.Helper()
	catalog, volatiles := fairyDustCatalog(t)
	npcs, err := data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	w := &World{npcs: npcs, items: catalog.Items, volatiles: volatiles}
	if err := w.initShopItemDefaults(); err != nil {
		t.Fatal(err)
	}
	return w
}

// The owner excludes scrolls and potions from the sale to an NPC.
func TestScrollsAndPotionsHaveNoResale(t *testing.T) {
	w := shopPriceWorld(t)
	named := regexp.MustCompile(`(?i)potion|scroll|courage|kappa|transformation`)
	checked := 0
	for id, def := range w.items {
		if !named.MatchString(def.Name) && itemAbility(model.Item{}, def, "EF_VOLATILE") != 1 {
			continue
		}
		checked++
		for _, amount := range []byte{0, 1, 120} {
			item := model.Item{Index: id}
			if amount > 0 {
				item.Eff = [6]byte{effectAmount, amount}
			}
			if base, net, treasury, ok := w.inventorySaleQuote(&model.Char{}, item, 0, false); !ok || base+net+treasury != 0 {
				t.Errorf("%d %s x%d sells for %d", id, def.Name, amount, net)
			}
		}
	}
	if checked < 100 {
		t.Fatalf("checked %d items", checked)
	}
}

func TestStackPricesFollowTheAmount(t *testing.T) {
	w := shopPriceWorld(t)
	for _, tc := range []struct {
		id        uint16
		amount    byte
		buy, sell uint64
	}{
		{419, 1, 480000, 120000}, {419, 10, 4800000, 1200000}, // Scrap: one catalog price for each unit.
		{420, 10, 8000000, 2000000}, {412, 3, 3000000, 750000},
		{2390, 0, 10000, 2500}, {2390, 1, 10000, 2500}, {2390, 120, 1200000, 300000},
		{4016, 1, 2000, 0}, {4017, 1, 5000, 0}, {4018, 1, 10000, 0}, {4018, 10, 100000, 0}, {4019, 1, 500000, 0}, {4025, 10, 3000, 0}, {3207, 100, 1000000, 250000},
		{2420, 5, 3000, 750}, {2420, 1, 600, 150}, {2420, 120, 72000, 18000}, // The catalog price pays five units.
		{3368, 1, 625, 156}, {3368, 20, 12500, 3120},
		{3445, 10, 500000, 125000}, {498, 5, 25000, 6250},
		{682, 120, 12000, 0}, {3322, 120, 220000, 0}, {3436, 30, 3300000, 0}, // Potions and scrolls keep the slot price.
		{4131, 10, 7500000, 0}, // The sapphire pack is one item.
	} {
		item := model.Item{Index: tc.id}
		if tc.amount > 0 {
			item.Eff = [6]byte{effectAmount, tc.amount}
		}
		if got := w.shopCatalogPrice(item); got != tc.buy {
			t.Errorf("buy %d x%d = %d, want %d", tc.id, tc.amount, got, tc.buy)
		}
		if _, got, _, ok := w.inventorySaleQuote(&model.Char{}, item, 0, false); !ok || got != tc.sell {
			t.Errorf("sell %d x%d = %d, want %d", tc.id, tc.amount, got, tc.sell)
		}
	}
	// A partial catalog unit never becomes cheaper than its exact share.
	w.items[2420] = model.ItemDef{Index: 2420, Price: 11, StaticEffects: w.items[2420].StaticEffects}
	if got := w.shopCatalogPrice(model.Item{Index: 2420, Eff: [6]byte{effectAmount, 1}}); got != 3 {
		t.Fatalf("rounded purchase %d", got)
	}
}

// Compare the cheapest purchase with the best sale of every NPC product.
func TestNoShopProductSellsAboveItsPurchasePrice(t *testing.T) {
	w := shopPriceWorld(t)
	ch := &model.Char{Class: 3, LearnedSkill: 1<<9 | 1<<11}
	ch.Score = testScore(model.Score{})
	ch.Score.Mastery[2] = 255
	if got := passiveMerchantPurchasePrice(ch, 100000); got != 74000 {
		t.Fatalf("maximum discount gives %d", got)
	}
	if got := passiveMerchantSalePrice(ch, 419, 100000); got != 126000 {
		t.Fatalf("maximum sale bonus gives %d", got)
	}
	shops, products, sold := 0, 0, 0
	for _, npc := range w.npcs {
		if npc.Score == nil {
			continue
		}
		kind, ok := shopTypeForMerchant(npc.Score.Merchant)
		if !ok || kind == wire.ShopPremium || npc.Score.Merchant == skillMasterMerchant {
			continue
		}
		shops++
		for _, stock := range npc.Vende {
			if _, exists := w.items[stock.Index]; !exists || stock.Index == 0 {
				continue
			}
			products++
			for _, amount := range []byte{0, 1, 2, 10, 120, 255} {
				item := stock
				if amount > 0 {
					if !w.isStackableItem(item.Index) {
						continue
					}
					item.Eff = [6]byte{effectAmount, amount}
				}
				buy := w.merchantPurchasePrice(ch, item)
				_, sale, _, valid := w.inventorySaleQuote(ch, item, 0, false)
				if !valid || sale > buy {
					t.Errorf("%s: item %d x%d costs %d and sells for %d", npc.Name, item.Index, amount, buy, sale)
				}
				if sale > 0 {
					sold++
				}
			}
		}
	}
	if shops < 50 || products < 500 || sold < 500 {
		t.Fatalf("shops %d products %d sales %d", shops, products, sold)
	}
	t.Logf("shops %d products %d sales %d", shops, products, sold)
}

// Send the real purchase and sale requests for a stack in the shop.
func TestStackPurchaseAndSaleUseTheDisplayedTotal(t *testing.T) {
	for _, tc := range []struct {
		id             uint16
		amount         byte
		price          uint32
		cost, received uint32 // The city adds 10% to the cost and keeps 10% of the sale.
	}{
		{419, 10, 1000, 11000, 2250},
		{419, 1, 1000, 1100, 225},
		{400, 10, 1000, 1100, 0}, // A potion keeps the slot price.
	} {
		w, st, p, shop := cityEconomyFixture(t, model.ItemDef{Index: tc.id, Price: tc.price})
		shop.Def.Vende[0].Eff = [6]byte{effectAmount, tc.amount}
		p.Char.Gold, p.shopGeneration = 20000, 1
		q, list := w.buildShopQuote(p, shop, shop.Def.Vende, wire.ShopNormal, wire.ShopList(shop.Def.Vende, 0, wire.ShopNormal))
		p.shopQuote = q
		if shown := binary.LittleEndian.Uint32(list[244:]); shown != tc.cost {
			t.Fatalf("item %d x%d shows %d, want %d", tc.id, tc.amount, shown, tc.cost)
		}
		if tc.amount > 1 && tc.id == 419 {
			w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, shop.Def.Vende[0], 1100))
			if p.Char.Gold != 20000 || p.Char.Inv[0].Index != 0 || st.gameSaves != 0 {
				t.Fatal("the shop sold a stack for the price of one unit")
			}
		}
		w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, shop.Def.Vende[0], tc.cost))
		if p.Char.Gold != 20000-tc.cost || p.Char.Inv[0].Index != tc.id || p.Char.Inv[0].Eff[1] != tc.amount || st.gameSaves != 1 {
			t.Fatalf("purchase %d x%d: gold %d item %+v saves %d", tc.id, tc.amount, p.Char.Gold, p.Char.Inv[0], st.gameSaves)
		}
		sell := make([]byte, 20)
		binary.LittleEndian.PutUint16(sell[12:], shop.ID)
		sell[14] = placeInv
		w.onSellItem(p.Session, sell)
		if p.Char.Gold != 20000-tc.cost+tc.received || p.Char.Inv[0].Index != 0 || st.gameSaves+st.saves < 2 {
			t.Fatalf("sale %d x%d: gold %d item %+v", tc.id, tc.amount, p.Char.Gold, p.Char.Inv[0])
		}
	}
}

// A player can create a character, finish the recruit quests, sell the rewards,
// delete the character and repeat.
func TestRecruitQuestRewardsGiveNoLargeResale(t *testing.T) {
	w := shopPriceWorld(t)
	raw, err := os.ReadFile("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	var content struct {
		Quests []struct {
			ID      int `json:"id"`
			Rewards struct {
				Items []struct {
					Index  uint16 `json:"index"`
					Amount int    `json:"amount"`
				} `json:"items"`
			} `json:"rewards"`
		} `json:"quests"`
	}
	if err := json.Unmarshal(raw, &content); err != nil {
		t.Fatal(err)
	}
	rewards, total := 0, uint64(0)
	for _, quest := range content.Quests {
		for _, reward := range quest.Rewards.Items {
			_, net, _, ok := w.inventorySaleQuote(&model.Char{}, model.Item{Index: reward.Index}, 0, false)
			if !ok {
				t.Fatal(quest.ID, reward.Index)
			}
			rewards++
			total += net * uint64(max(1, reward.Amount))
		}
	}
	// The limit is the amulet of quest 17, which sold before the stack prices.
	if rewards < 5 || total > 12500 {
		t.Fatalf("%d quest rewards sell for %d gold", rewards, total)
	}
}

// A stack above the gold limit gives the gold message, not a retired offer.
func TestStackPriceAboveTheGoldLimitIsRefused(t *testing.T) {
	w, st, p, shop := cityEconomyFixture(t, model.ItemDef{Index: 4011, Price: 1_000_000_000})
	shop.Def.Vende[0].Eff = [6]byte{effectAmount, 5}
	p.Char.Gold, p.shopGeneration = maxCharacterGold, 1
	q, list := w.buildShopQuote(p, shop, shop.Def.Vende, wire.ShopNormal, wire.ShopList(shop.Def.Vende, 0, wire.ShopNormal))
	p.shopQuote = q
	w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, shop.Def.Vende[0], binary.LittleEndian.Uint32(list[244:])))
	packet, ok := p.Session.DequeuePacketForTest()
	want := wire.MessagePanel(w.msg("_NN_Not_Enough_Money"))
	if !ok || !wire.Decrypt(packet) || !bytes.Equal(packet[12:], want[12:]) || p.Char.Gold != maxCharacterGold || p.Char.Inv[0].Index != 0 || st.gameSaves != 0 {
		t.Fatalf("gold %d item %d saves %d", p.Char.Gold, p.Char.Inv[0].Index, st.gameSaves)
	}
}
