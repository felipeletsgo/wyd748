package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestAutoTradeToggleClosesTheRegisteredShop(t *testing.T) {
	seller, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
	world, store := economyWorld(seller)
	item := model.Item{Index: 4011}
	world.items[item.Index] = model.ItemDef{Index: item.Index}
	seller.Account.Cargo[7] = item

	world.onAutoTrade(seller.Session, autoTradePacket(seller.ID, seller.Account, "Seller Shop", 7))
	shop := seller.GhostShop
	if shop == nil || world.ghostShops[shop.ID] != shop {
		t.Fatal("initial request did not open and register the shop")
	}
	drainPackets(seller)

	world.onShopControl(seller.Session, shopControl(shopStop, shop.ID, shop.serial))

	if seller.GhostShop != nil || world.ghostShops[shop.ID] != nil || store.batchSaves != 0 {
		t.Fatalf("toggle left shop open or persisted a close: owner=%v registered=%v saves=%d",
			seller.GhostShop != nil, world.ghostShops[shop.ID] != nil, store.batchSaves)
	}
	closeSeen, noticeSeen := false, false
	for packet, ok := seller.Session.DequeuePacketForTest(); ok; packet, ok = seller.Session.DequeuePacketForTest() {
		if !wire.Decrypt(packet) {
			t.Fatal("close toggle sent an invalid encrypted packet")
		}
		switch wire.ParseHeader(packet).Type {
		case wire.OpShopControl:
			closeSeen = packet[13] == shopStopped
		case wire.OpMessagePanel:
			noticeSeen = true
		}
	}
	if !closeSeen || !noticeSeen {
		t.Fatalf("close toggle packets missing: close=%v confirmation=%v", closeSeen, noticeSeen)
	}
}

func TestAutoTradeRejectsInvalidOpeningContexts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Player, *World)
		bad   bool
	}{
		{name: "active trade", setup: func(p *Player, _ *World) { p.Trade = &TradeState{} }},
		{name: "outside Armia", setup: func(p *Player, _ *World) { p.X, p.Y = 2200, 2100 }},
		{name: "malformed listing", bad: true},
		{name: "shop ID already occupied", setup: func(p *Player, w *World) {
			id := ghostShopIDBase + p.ID
			w.ghostShops[id] = &GhostShop{ID: id, OwnerID: 99}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seller, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
			world, store := economyWorld(seller)
			item := model.Item{Index: 4011}
			seller.Account.Cargo[7] = item
			world.items[item.Index] = model.ItemDef{Index: item.Index}
			if tc.setup != nil {
				tc.setup(seller, world)
			}
			beforeAccount := accountStateSnapshot(seller.Account)
			packet := autoTradePacket(seller.ID, seller.Account, "Seller Shop", 7)
			if tc.bad {
				packet = nil
			}

			world.onAutoTrade(seller.Session, packet)
			settleWrites(world)

			if seller.GhostShop != nil || !reflect.DeepEqual(accountStateSnapshot(seller.Account), beforeAccount) || store.batchSaves != 0 {
				t.Fatal("rejected shop opening changed account state or persisted")
			}
			if seller.Session.QueuedPacketsForTest() == 0 {
				t.Fatal("rejected shop opening did not explain or resynchronize the rejection")
			}
		})
	}
}
