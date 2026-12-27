package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// honorShopFixture opens the installed honor merchant with its real stock.
func honorShopFixture(t *testing.T, honor uint32) (*World, *Player, *criticalTestStore, *criticalPersistence, func()) {
	t.Helper()
	w, p, _, shop, backend, queue, release := criticalShopFixture(t, "buy")
	queue.store = &criticalStateTestStore{&criticalBatchTestStore{backend}}
	root := filepath.Join("..", "..", "data")
	roles, err := LoadNPCRoles(filepath.Join(root, "content", "npc-roles.json"))
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, _ := fairyDustCatalog(t)
	w.items, w.npcs, w.npcRoles = catalog.Items, npcs, roles
	if err := roles.HonorShop.validate(w); err != nil {
		t.Fatal(err)
	}
	shop.Def = w.npcTemplate(roles.HonorShop.Template)
	p.Char.Inv = [len(p.Char.Inv)]model.Item{}
	p.Char.Gold = 7
	p.SpecialCoins = nil
	grantCounters(p, map[string]uint32{honorCounter: honor, fameCounter: 3})
	return w, p, backend, queue, release
}

func honorShopRequest(p *Player, slot uint16) []byte {
	pkt := inboundPacket(wire.OpMerchantBuyV1, 24)
	binary.LittleEndian.PutUint16(pkt[12:], p.ShopNPC)
	binary.LittleEndian.PutUint16(pkt[14:], slot)
	return pkt
}

func honorShopPackets(t *testing.T, p *Player) (packets [][]byte) {
	t.Helper()
	for p.Session.QueuedPacketsForTest() > 0 {
		packet, _ := p.Session.DequeuePacketForTest()
		if !wire.Decrypt(packet) {
			t.Fatal("invalid packet")
		}
		packets = append(packets, packet)
	}
	return packets
}

func hasHonorPacket(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if wire.ParseHeader(packet).Type == wire.ParseHeader(want).Type && bytes.Equal(packet[12:], want[12:]) {
			return true
		}
	}
	return false
}

func TestHonorShopChargesHonorForTheInstalledStock(t *testing.T) {
	want := []struct {
		item  uint16
		price uint32
		bound bool
	}{{4144, 60, true}, {3314, 20, true}, {3986, 300, false}, {3336, 50, true}, {3438, 300, false}}
	for slot, row := range want {
		w, p, backend, queue, release := honorShopFixture(t, row.price+5)
		w.onBuyItem(p.Session, honorShopRequest(p, uint16(slot)))
		write := awaitCriticalWrite(t, backend.entered)
		saved := write.accounts[0].Chars[p.CharSlot]
		if write.character == nil || write.character.state.SpecialCoins[honorCounter] != 5 ||
			write.character.state.SpecialCoins[fameCounter] != 3 || saved.Inv[0].Index != row.item || saved.Gold != 7 {
			t.Fatalf("item %d: the item and the honor debit are not one write", row.item)
		}
		if counterBalance(p, honorCounter) != row.price+5 || p.Char.Inv[0].Index != 0 {
			t.Fatalf("item %d changed live state before the save", row.item)
		}
		// A second request during the save must not buy again.
		w.onBuyItem(p.Session, honorShopRequest(p, uint16(slot)))
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		if counterBalance(p, honorCounter) != 5 || counterBalance(p, fameCounter) != 3 || p.Char.Gold != 7 ||
			p.Char.Inv[0] != saved.Inv[0] || p.Char.Inv[1].Index != 0 || len(backend.entered) != 0 {
			t.Fatalf("item %d: wrong balance or stock after the save", row.item)
		}
		if got := w.itemIsImmovable(p.Char.Inv[0]); row.item != 3986 && got != row.bound {
			t.Errorf("item %d bound=%v, want %v", row.item, got, row.bound)
		}
		packets := honorShopPackets(t, p)
		if !hasHonorPacket(packets, wire.BuyItem(p.ID, p.ShopNPC, uint16(slot), 0, 7)) ||
			!hasHonorPacket(packets, wire.MessagePanel(w.msg("_WG_Honor_Balance", 5))) {
			t.Fatalf("item %d: no purchase or balance answer", row.item)
		}
	}
}

func TestHonorShopRejectsWithoutAnyChange(t *testing.T) {
	for _, reason := range []string{"balance", "no-honor", "inventory", "price-changed", "gold-price", "unpriced", "no-sidecar"} {
		t.Run(reason, func(t *testing.T) {
			w, p, backend, queue, _ := honorShopFixture(t, 60)
			w.fixtureQuote(p, w.mobsByID[p.ShopNPC])
			request := inboundPacket(wire.OpMerchantBuyV1, 40)
			copy(request[6:24], honorShopRequest(p, 0)[6:])
			binary.LittleEndian.PutUint32(request[24:], 1)
			copy(request[28:], p.shopQuote.items[0][:])
			binary.LittleEndian.PutUint32(request[36:], 60)
			prices := map[uint16]uint32{4144: 60}
			switch reason {
			case "balance":
				p.SpecialCoins[honorCounter] = 59
			case "no-honor":
				p.SpecialCoins = nil
			case "inventory":
				for i := range p.Char.Inv {
					p.Char.Inv[i] = model.Item{Index: 200}
				}
			case "price-changed":
				prices[4144] = 61
			case "gold-price":
				binary.LittleEndian.PutUint32(request[36:], 0)
			case "unpriced":
				delete(prices, 4144)
			case "no-sidecar":
				queue.store = backend
			}
			w.npcRoles.HonorShop.Prices = prices
			before, honor := accountStateSnapshot(p.Account), counterBalance(p, honorCounter)
			w.onQuotedBuy(p.Session, request)
			if len(backend.entered) != 0 || w.criticalPlayerReserved(p) || counterBalance(p, honorCounter) != honor ||
				p.Char.Inv != before.Chars[p.CharSlot].Inv || p.Char.Gold != 7 {
				t.Fatal("a rejected honor purchase changed state")
			}
			packets := honorShopPackets(t, p)
			if len(packets) != 1 || wire.ParseHeader(packets[0]).Type != wire.OpMessagePanel {
				t.Fatalf("got %d answers, want one notice", len(packets))
			}
			if reason == "balance" && !hasHonorPacket(packets, wire.MessagePanel(w.msg("_WG_Not_Enough_Honor", uint32(60), uint32(59)))) {
				t.Fatal("the notice does not name the price and the balance")
			}
		})
	}
}

func TestHonorShopUncertainSaveKeepsHonorAndItem(t *testing.T) {
	w, p, backend, queue, release := honorShopFixture(t, 60)
	backend.failure = errors.New("commit acknowledgement lost")
	w.onBuyItem(p.Session, honorShopRequest(p, 0))
	awaitCriticalWrite(t, backend.entered)
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if counterBalance(p, honorCounter) != 60 || p.Char.Inv[0].Index != 0 || !p.PersistencePoisoned {
		t.Fatal("an uncertain save published a purchase or stayed active")
	}
}

func TestHonorShopListShowsHonorPrices(t *testing.T) {
	w, p, _, _, _ := honorShopFixture(t, 60)
	m := w.mobsByID[p.ShopNPC]
	state, ok := wire.ParseMerchantPricePolicy(func() []byte { return final3Frame(w.merchantPricePolicyPacket(m)) }())
	if !ok || state.Policy != wire.MerchantPricePolicyHonor {
		t.Fatalf("policy %+v", state)
	}
	w.fixtureQuote(p, m)
	for slot, price := range []uint32{60, 20, 300, 50, 300, 0} {
		if p.shopQuote.prices[slot] != price {
			t.Errorf("slot %d shows %d, want %d", slot, p.shopQuote.prices[slot], price)
		}
	}
	for _, item := range m.Def.Vende {
		if item.Index != 0 && w.npcRoles.HonorShop.Prices[item.Index] == 0 {
			t.Errorf("item %d has no honor price", item.Index)
		}
	}
	if len(w.npcRoles.HonorShop.Prices) != countShopItems(m.Def.Vende) {
		t.Error("a price has no stock")
	}
}

func TestHonorShopConfigurationRejectsUnsafePrices(t *testing.T) {
	w, _, _, _, _ := honorShopFixture(t, 0)
	name := w.npcRoles.HonorShop.Template
	for _, role := range []honorShopRole{
		{Template: "absent", Prices: map[uint16]uint32{4144: 1}},
		{Template: name},
		{Template: name, Prices: map[uint16]uint32{4144: 0}},
		{Template: name, Prices: map[uint16]uint32{4144: model.MaxQuestCounter + 1}},
		{Template: name, Prices: map[uint16]uint32{65000: 1}},
		{Prices: map[uint16]uint32{4144: 1}},
	} {
		if role.validate(w) == nil {
			t.Errorf("accepted %+v", role)
		}
	}
	if err := (honorShopRole{}).validate(w); err != nil {
		t.Error(err)
	}
}
