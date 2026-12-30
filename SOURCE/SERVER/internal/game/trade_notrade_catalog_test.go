package game

import (
	"encoding/binary"
	"path/filepath"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestQuestTicketsCanTradeAndSell(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	for id := uint16(4038); id <= 4042; id++ {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, store := economyWorld(a, b)
		w.items = catalog.Items
		ticket := model.Item{Index: id}
		bound := model.Item{Index: id, Eff: [6]byte{model.EffectNoTrade, 1}}
		if w.validateTradableItem(bound) == nil || !w.itemIsAccountBound(bound) {
			t.Fatalf("item %d lost its instance binding", id)
		}
		a.Char.Inv[0], b.Char.Gold = ticket, 2000
		w.onTrade(a.Session, tradeOfferPacket(b.ID, a.Char, 0, false))
		w.onTrade(b.Session, tradeOfferPacket(a.ID, b.Char, 0, false))
		for _, confirm := range []bool{false, true} {
			w.onTrade(a.Session, tradeOfferPacket(b.ID, a.Char, 0, confirm, 0))
			w.onTrade(b.Session, tradeOfferPacket(a.ID, b.Char, 1000, confirm))
			settleWrites(w)
		}
		if b.Char.Inv[0].Index != id || a.Char.Inv[0].Index != 0 || a.Char.Gold != 1000 || store.batchSaves != 1 {
			t.Fatalf("trade failed for item %d", id)
		}
		b.Account.Cargo[7], b.Char.Inv[0] = b.Char.Inv[0], model.Item{}
		w.onAutoTrade(b.Session, autoTradePacket(b.ID, b.Account, "Tickets", 7))
		if b.GhostShop == nil {
			t.Fatalf("shop rejected item %d", id)
		}
		list := make([]byte, 16)
		binary.LittleEndian.PutUint32(list[12:], uint32(b.GhostShop.ID))
		w.onReqTradeList(a.Session, list)
		w.onReqBuyAutoTrade(a.Session, ghostBuyPacket(b.GhostShop, 0))
		settleWrites(w)
		if a.Char.Inv[0].Index != id || b.Account.Cargo[7].Index != 0 || store.batchSaves != 2 {
			t.Fatalf("shop sale failed for item %d", id)
		}
		shop := &Mob{ID: 1100, X: 2100, Y: 2101, Def: &model.NPCDef{Name: "Merchant", Tipo: model.TipoNPC,
			Score: testScore(model.Score{Merchant: nativeShopMerchant}), Vende: []model.Item{{Index: 400}}}}
		w.registerMobSpatial(shop)
		a.show(shop.ID)
		w.onUseNPC(a.Session, useNPCPacket(shop.ID))
		sell := make([]byte, 20)
		binary.LittleEndian.PutUint16(sell[12:], shop.ID)
		sell[14] = placeInv
		w.onSellItem(a.Session, sell)
		settleWrites(w)
		if a.Char.Inv[0].Index != 0 || a.Char.Gold == 0 {
			t.Fatalf("merchant sale failed for item %d", id)
		}
	}
}

// Items the client marks untradeable (effect 111, EF_NOTRADE) must be refused
// by the authoritative trade validation with the real server catalog.
func TestTradeRefusesNativeNoTradeItemsFromCatalog(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	w := inlineWorld(&World{items: catalog.Items})
	var items [maxTradeItems]model.Item
	for _, index := range []uint16{3980, 4080, 4106} { // timed horse, emblem, quest crystal
		items[0] = model.Item{Index: index}
		if err := w.validateTradableItems(items); err == nil || err.Error() != "This item cannot be traded." {
			t.Errorf("item %d: expected the non-tradable refusal, got %v", index, err)
		}
	}
	// Ordinary armor, scraps and, by owner decision, Oriharucon powder, the hatch accelerator
	// and all Repliction grades are tradable.
	for _, index := range []uint16{1101, 412, 413, 419, 420, 3438, 4016, 4017, 4018, 4019, 4020, 4021, 4022, 4023, 4024, 4025} {
		items[0] = model.Item{Index: index}
		if err := w.validateTradableItems(items); err != nil {
			t.Errorf("tradable item %d was refused: %v", index, err)
		}
	}
}
