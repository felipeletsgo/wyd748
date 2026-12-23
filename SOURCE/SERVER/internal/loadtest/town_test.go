package loadtest

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	mathrand "math/rand"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func townTestBot(t *testing.T, index int) *bot {
	t.Helper()
	client, peer := net.Pipe()
	go func() { _, _ = io.Copy(io.Discard, peer) }()
	t.Cleanup(func() { _ = client.Close(); _ = peer.Close() })
	b := &bot{index: index, conn: client, counters: &loadCounters{}, town: newTown(), targets: map[uint16]targetPosition{},
		config: RunConfig{CombatProfile: CombatProfileTown}, rng: mathrand.New(mathrand.NewSource(1))}
	b.id.Store(uint32(index))
	b.predictedX.Store(uint32(townMerchant.at.x))
	b.predictedY.Store(uint32(townMerchant.at.y))
	return b
}

func townState(action byte, id uint64, peer uint16, revision uint32) []byte {
	pkt := wire.Build(wire.OpTradeState, wire.SceneField, 772)
	binary.LittleEndian.PutUint16(pkt[154:], peer)
	pkt[156], pkt[157] = 1, action
	binary.LittleEndian.PutUint64(pkt[160:], id)
	binary.LittleEndian.PutUint32(pkt[168:], revision)
	return pkt
}

func TestTownProvisioningGivesEachRoleItsStock(t *testing.T) {
	prepare := func(index int) *model.Account {
		account := &model.Account{Chars: make([]model.Char, 1)}
		account.Chars[0].Score = &model.Score{}
		prepareTown(account, index)
		return account
	}
	buyer, seller, crafter := prepare(1), prepare(5), prepare(21)
	if buyer.Chars[0].Gold != townGold || buyer.Chars[0].Inv[0].Index != townTradeItem || buyer.Cargo[0].Index != 0 {
		t.Fatalf("buyer gold=%d first=%d cargo=%d", buyer.Chars[0].Gold, buyer.Chars[0].Inv[0].Index, buyer.Cargo[0].Index)
	}
	if seller.Cargo[townCargoSlots-1].Index != townTradeItem || seller.Cargo[townCargoSlots].Index != 0 {
		t.Fatal("the shopkeeper cargo does not hold the shop stock")
	}
	if crafter.Chars[0].Score.Merchant&0xC0 != 1<<6 {
		t.Fatal("the crafter does not start in Azran")
	}
	for k, want := range TownRecipe {
		if crafter.Chars[0].Inv[k] != want {
			t.Fatalf("recipe slot %d=%+v", k, crafter.Chars[0].Inv[k])
		}
	}
}

func TestTownBotFollowsOneTrade(t *testing.T) {
	b, now := townTestBot(t, 1), time.Now()
	town := b.town
	town.gold, town.carry[4] = townGold, model.Item{Index: townTradeItem}
	town.names["BOTAAAAB"] = 2
	open, invite := town.stepTrade(b, now)
	if !open || invite[157] != townTradeInvite || binary.LittleEndian.Uint16(invite[154:]) != 2 {
		t.Fatalf("invitation open=%t packet=%v", open, invite)
	}
	town.read(b, townState(townTradeSent, 9, 2, 0))
	town.read(b, townState(townTradeActive, 9, 2, 0))
	if !b.townBusy() {
		t.Fatal("the bot can move and cancel its trade")
	}
	_, offer := town.stepTrade(b, now)
	if offer[157] != townTradeUpdate || offer[152] != 0 || offer[132] != 4 || townItem(offer[12:]).Index != townTradeItem ||
		binary.LittleEndian.Uint32(offer[148:]) == 0 {
		t.Fatalf("offer=%v", offer)
	}
	if _, early := town.stepTrade(b, now.Add(townTradeReview)); early != nil {
		t.Fatal("the bot confirmed before the peer offer")
	}
	town.read(b, townState(townTradeUpdate, 9, 2, 7))
	_, confirm := town.stepTrade(b, now.Add(townTradeReview))
	if confirm == nil || confirm[152] != 1 || binary.LittleEndian.Uint32(confirm[168:]) != 7 || string(confirm[12:152]) != string(offer[12:152]) {
		t.Fatalf("confirmation=%v", confirm)
	}
	town.read(b, wire.CloseTrade(1))
	if b.townBusy() || b.counters.town.confirmed.Load() != 1 || b.counters.town.closed.Load() != 1 {
		t.Fatal("the completed trade was not counted")
	}
}

func TestTownBotEndsATradeWithoutAnAnswer(t *testing.T) {
	b, now := townTestBot(t, 1), time.Now()
	b.town.read(b, townState(townTradeSent, 9, 2, 0))
	_, end := b.town.stepTrade(b, now.Add(townTradeLimit+time.Second))
	if end == nil || end[157] != townTradeEnd || b.townBusy() {
		t.Fatalf("packet=%v busy=%t", end, b.townBusy())
	}
}

func TestTownBotReadsItsInventoryAndSales(t *testing.T) {
	b := townTestBot(t, 5)
	town, now := b.town, time.Now()
	shop := town.openShop(b, now)
	if len(shop) != 196 || town.selling != townShopSlots || town.nextCargo != townShopSlots {
		t.Fatalf("shop length=%d selling=%d next=%d", len(shop), town.selling, town.nextCargo)
	}
	town.read(b, wire.SendItem(5, 2, 0, model.Item{}))
	town.read(b, wire.SendItem(5, 1, 3, model.Item{Index: townTradeItem}))
	if town.selling != townShopSlots-1 || b.counters.town.shopSales.Load() != 1 || town.carry[3].Index != townTradeItem {
		t.Fatalf("selling=%d carry=%+v", town.selling, town.carry[3])
	}
	town.read(b, wire.CreateItem(townMerchant.at.x+9, townMerchant.at.y, 10001, model.Item{Index: townTradeItem}, 0, 0, 0, 0, 0))
	if town.pickUp(b) != nil {
		t.Fatal("the bot requested an item out of range")
	}
	town.read(b, wire.CreateItem(townMerchant.at.x+1, townMerchant.at.y, 10002, model.Item{Index: townTradeItem}, 0, 0, 0, 0, 0))
	if pkt := town.pickUp(b); pkt == nil || binary.LittleEndian.Uint16(pkt[20:]) != 10002 {
		t.Fatalf("pickup=%v", pkt)
	}
	for k, item := range TownRecipe {
		town.carry[10+k] = item
	}
	if pkt := town.craft(b); len(pkt) != 84 || pkt[76] != 10 || pkt[81] != 15 {
		t.Fatalf("craft=%v", pkt)
	}
}
