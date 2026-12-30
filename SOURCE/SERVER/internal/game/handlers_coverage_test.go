package game

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func handlerTestWorld(t *testing.T) (*World, *Player, *craftStore) {
	t.Helper()
	p, _ := networkedTestPlayer(1, "Handler", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	st := &craftStore{}
	w.store = st
	w.items = make(map[uint16]model.ItemDef)
	w.groundItems = make(map[uint16]*GroundItem)
	w.ghostShops = make(map[uint16]*GhostShop)
	w.nextItemID = 10000
	return w, p, st
}

func useNPCPacket(id uint16) []byte {
	pkt := make([]byte, 20)
	binary.LittleEndian.PutUint16(pkt[0:2], uint16(len(pkt)))
	binary.LittleEndian.PutUint16(pkt[4:6], 0x28B)
	binary.LittleEndian.PutUint16(pkt[12:14], id)
	return pkt
}

func TestInventorySwapAndShortSkillHandlers(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: 100}
	p.Char.Inv[1] = model.Item{Index: 200}

	swap := make([]byte, 20)
	swap[12], swap[13], swap[14], swap[15] = placeInv, 0, placeInv, 1
	w.onSwapItem(p.Session, swap)
	settleWrites(w)
	if p.Char.Inv[0].Index != 200 || p.Char.Inv[1].Index != 100 {
		t.Fatalf("swap not applied: inv[0]=%d inv[1]=%d", p.Char.Inv[0].Index, p.Char.Inv[1].Index)
	}

	before := p.Char.Inv
	swap[13] = model.PlayerCarrySlots
	w.onSwapItem(p.Session, swap)
	settleWrites(w)
	if p.Char.Inv != before {
		t.Fatal("swap with an invisible slot changed inventory")
	}

	p.Char.Class = 0
	p.Char.LearnedSkill = 1 << 2
	short := w.formBar(p)
	for i := 12; i < 32; i++ {
		short[i] = 0xFF
	}
	short[12], short[13] = 2, 3
	w.onSetShortSkill(p.Session, short)
	if p.Char.ShortSkill[0] != 2 || p.Char.ShortSkill[1] != 0xFF {
		t.Fatalf("incorrect shortcut filter: %v", p.Char.ShortSkill[:2])
	}
}

func TestSwapRejectsItemWithWrongNecklacePosition(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.items[640] = model.ItemDef{Index: 640, Pos: 1 << 8}
	p.Char.Inv[0] = model.Item{Index: 640}
	p.Char.Equip[9] = model.Item{Index: 200}
	beforeInv, beforeNecklace := p.Char.Inv[0], p.Char.Equip[9]

	swap := make([]byte, 20)
	swap[12], swap[13], swap[14], swap[15] = placeInv, 0, placeEquip, 9
	w.onSwapItem(p.Session, swap)
	settleWrites(w)
	if p.Char.Inv[0] != beforeInv || p.Char.Equip[9] != beforeNecklace {
		t.Fatalf("wrong necklace position mask changed state: inv=%+v equip9=%+v",
			p.Char.Inv[0], p.Char.Equip[9])
	}
	if p.Session.QueuedPacketsForTest() != 2 {
		t.Fatalf("rejected swap should restore both cells, packets=%d", p.Session.QueuedPacketsForTest())
	}
}

func TestShopOpenBuyAndSellLifecycle(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	w.items[419] = model.ItemDef{Index: 419, Price: 1000}
	shop := &Mob{
		ID: 1100, X: 2101, Y: 2100,
		Def: &model.NPCDef{
			Name: "Merchant", Tipo: model.TipoNPC,
			Score: &model.Score{Merchant: nativeShopMerchant},
			Vende: []model.Item{{Index: 419}},
		},
	}
	w.registerMobSpatial(shop)
	p.show(shop.ID)
	p.Char.Gold = 5000

	w.onUseNPC(p.Session, useNPCPacket(shop.ID))
	if p.ShopNPC != shop.ID {
		t.Fatalf("opened shop was not authoritative: %d", p.ShopNPC)
	}

	buy := make([]byte, 24)
	// The 7.48 request binds the clicked list to the visible merchant at @12.
	binary.LittleEndian.PutUint16(buy[12:14], shop.ID)
	binary.LittleEndian.PutUint16(buy[14:16], 0)
	w.onBuyItem(p.Session, buy)
	settleWrites(w)
	if p.Char.Inv[0].Index != 419 || p.Char.Gold != 4000 || st.saves != 1 {
		t.Fatalf("incorrect purchase: item=%d gold=%d saves=%d", p.Char.Inv[0].Index, p.Char.Gold, st.saves)
	}

	sell := make([]byte, 20)
	sell[14], sell[16] = placeInv, 0
	// A sale cannot use a shop other than the opened one, even with a valid
	// item and slot. Rejection preserves the item, gold and persistence.
	binary.LittleEndian.PutUint16(sell[12:14], shop.ID+1)
	w.onSellItem(p.Session, sell)
	settleWrites(w)
	if p.Char.Inv[0].Index != 419 || p.Char.Gold != 4000 || st.saves != 1 {
		t.Fatalf("sale to a different merchant changed state: item=%d gold=%d saves=%d",
			p.Char.Inv[0].Index, p.Char.Gold, st.saves)
	}
	binary.LittleEndian.PutUint16(sell[12:14], shop.ID)
	packetsBeforeSale := p.Session.QueuedPacketsForTest()
	w.onSellItem(p.Session, sell)
	settleWrites(w)
	if p.Char.Inv[0].Index != 0 || p.Char.Gold != 4250 || st.saves != 2 {
		t.Fatalf("incorrect sale: item=%d gold=%d saves=%d", p.Char.Inv[0].Index, p.Char.Gold, st.saves)
	}
	// A normal sale updates only the sold slot and gold. The 0x3E8 buyback
	// list is sent only when the player explicitly requests that UI;
	// otherwise it replaces the merchant grid in the 7.48 client.
	if got := p.Session.QueuedPacketsForTest(); got != packetsBeforeSale+2 {
		t.Fatalf("normal sale queued %d new packets, want 2 without a buyback list", got-packetsBeforeSale)
	}
}

func TestShopAndCargoRejectInvalidOperations(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	w.items[401] = model.ItemDef{Index: 401, Price: 1000}
	shop := &Mob{ID: 1101, X: 2101, Y: 2100, Def: &model.NPCDef{
		Name: "Merchant", Tipo: model.TipoNPC,
		Score: &model.Score{Merchant: nativeShopMerchant},
		Vende: []model.Item{{Index: 401}},
	}}
	cargo := &Mob{ID: 1102, X: 2102, Y: 2100, Def: &model.NPCDef{
		Name: "Cargo", Tipo: model.TipoNPC,
		Score: &model.Score{Merchant: 2},
	}}
	w.registerMobSpatial(shop)
	w.registerMobSpatial(cargo)
	w.mobs = append(w.mobs, shop, cargo)
	p.show(shop.ID)
	p.show(cargo.ID)
	p.CargoNPC = cargo.ID

	p.ShopNPC = shop.ID
	p.Char.Gold = 999
	// Native 0x379 has 24 bytes; a 16-byte buffer exercised only malformed
	// packet rejection and never reached the gold rule.
	buy := make([]byte, 24)
	// Exercise the expected insufficient-gold path with a valid merchant ID.
	binary.LittleEndian.PutUint16(buy[12:14], shop.ID)
	w.onBuyItem(p.Session, buy)
	settleWrites(w)
	if p.Char.Inv[0].Index != 0 || st.saves != 0 {
		t.Fatal("purchase without gold was applied")
	}
	// Ordinary purchase rejections must produce the 0x101 panel consumed by
	// the 7.48 client instead of ending silently on the server.
	if got := p.Session.QueuedPacketsForTest(); got != 1 {
		t.Fatalf("purchase without gold queued %d packets, want an error panel", got)
	}

	transfer := make([]byte, 16)
	binary.LittleEndian.PutUint32(transfer[12:16], 500)
	p.Char.Gold = 1000
	w.onCargoGold(p.Session, transfer, true)
	settleWrites(w)
	if p.Char.Gold != 500 || p.Account.CargoGold != 500 {
		t.Fatalf("incorrect deposit: char=%d cargo=%d", p.Char.Gold, p.Account.CargoGold)
	}
	w.onCargoGold(p.Session, transfer, false)
	settleWrites(w)
	if p.Char.Gold != 1000 || p.Account.CargoGold != 0 {
		t.Fatalf("incorrect withdrawal: char=%d cargo=%d", p.Char.Gold, p.Account.CargoGold)
	}

	binary.LittleEndian.PutUint32(transfer[12:16], 1001)
	w.onCargoGold(p.Session, transfer, true)
	settleWrites(w)
	if p.Char.Gold != 1000 || p.Account.CargoGold != 0 {
		t.Fatal("deposit without funds changed state")
	}
}

func TestBuyItemCoversMerchantGridCatalogAndRollbackRejections(t *testing.T) {
	for _, test := range []struct {
		name      string
		merchant  uint32
		shopSlot  uint16
		noCatalog bool
		full      bool
		saveError bool
		wantSaves int
	}{
		{name: "nonmerchant NPC", merchant: 2},
		{name: "invalid remapped grid gap", merchant: nativeShopMerchant, shopSlot: 9},
		{name: "item absent from server catalog", merchant: nativeShopMerchant, noCatalog: true},
		{name: "carry inventory full", merchant: nativeShopMerchant, full: true},
		{name: "account save fails", merchant: nativeShopMerchant, saveError: true, wantSaves: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p, backend := handlerTestWorld(t)
			if !test.noCatalog {
				w.items[400] = model.ItemDef{Index: 400, Price: 1000}
			}
			merchant := test.merchant
			if merchant == 0 {
				merchant = nativeShopMerchant
			}
			shop := &Mob{ID: 1100, X: 2101, Y: 2100, Def: &model.NPCDef{
				Name: "TestMerchant", Tipo: model.TipoNPC,
				Score: &model.Score{Merchant: merchant}, Vende: []model.Item{{Index: 400}},
			}}
			w.registerMobSpatial(shop)
			p.show(shop.ID)
			p.ShopNPC, p.Char.Gold = shop.ID, 5000
			if test.full {
				for slot := range p.Char.Inv[:model.PlayerCarrySlots] {
					p.Char.Inv[slot] = model.Item{Index: 401}
				}
			}
			if test.saveError {
				backend.err = errors.New("injected account write failure")
			}
			before := accountStateSnapshot(p.Account)
			request := make([]byte, 24)
			binary.LittleEndian.PutUint16(request[12:14], shop.ID)
			binary.LittleEndian.PutUint16(request[14:16], test.shopSlot)
			w.onBuyItem(p.Session, request)
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || backend.saves != test.wantSaves {
				t.Fatalf("rejected purchase changed the account or saved %d times", backend.saves)
			}
			if refusalPackets(t, p) == 0 {
				t.Fatal("purchase rejection sent no terminal panel")
			}
		})
	}
}

func TestDropAndPickupLifecycle(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.items[412] = model.ItemDef{Index: 412, Price: 100}
	p.Char.Inv[4] = model.Item{Index: 412, Eff: [6]byte{1, 2, 3, 4, 5, 6}}

	drop := make([]byte, 32)
	binary.LittleEndian.PutUint32(drop[12:16], placeInv)
	binary.LittleEndian.PutUint32(drop[16:20], 4)
	binary.LittleEndian.PutUint32(drop[20:24], 3)
	w.onDropItem(p.Session, drop)
	settleWrites(w)
	if p.Char.Inv[4].Index != 0 || len(w.groundItems) != 1 {
		t.Fatalf("drop not materialized: inv=%d ground=%d", p.Char.Inv[4].Index, len(w.groundItems))
	}

	var ground *GroundItem
	for _, item := range w.groundItems {
		ground = item
	}
	get := make([]byte, 28)
	binary.LittleEndian.PutUint32(get[12:16], placeInv)
	binary.LittleEndian.PutUint32(get[16:20], 7)
	binary.LittleEndian.PutUint16(get[20:22], ground.ID)
	w.onGetItem(p.Session, get)
	settleWrites(w)
	if len(w.groundItems) != 0 || p.Char.Inv[7].Index != 412 || p.Char.Inv[7].Eff[5] != 6 {
		t.Fatalf("pickup lost state: ground=%d item=%+v", len(w.groundItems), p.Char.Inv[7])
	}
}

func TestDropAndPickupValidation(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.items[413] = model.ItemDef{Index: 413}
	p.Char.Inv[0] = model.Item{Index: 413}

	invalidDrop := make([]byte, 32)
	binary.LittleEndian.PutUint32(invalidDrop[12:16], placeEquip)
	w.onDropItem(p.Session, invalidDrop)
	settleWrites(w)
	if p.Char.Inv[0].Index != 413 || len(w.groundItems) != 0 {
		t.Fatal("drop from an invalid source changed state")
	}

	w.registerGroundItem(&GroundItem{ID: 10001, Item: model.Item{Index: 413}, X: 2200, Y: 2200})
	get := make([]byte, 28)
	binary.LittleEndian.PutUint32(get[12:16], placeInv)
	binary.LittleEndian.PutUint16(get[20:22], 10001)
	w.onGetItem(p.Session, get)
	if _, ok := w.groundItems[10001]; !ok {
		t.Fatal("out-of-range item was picked up")
	}
}

func TestMovementStopAndChangeCityHandlers(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(100, 0))
	w.clock = clock

	move := make([]byte, 52)
	binary.LittleEndian.PutUint16(move[24:26], 2105)
	binary.LittleEndian.PutUint16(move[26:28], 2106)
	w.onMove(p.Session, move)
	if p.X != 2100 || p.Y != 2100 || !p.MovePublished {
		t.Fatalf("future destination applied immediately: player=(%d,%d)", p.X, p.Y)
	}
	clock.Advance(1500 * time.Millisecond) // six steps at RunSpeed 4.
	w.advancePlayerMovement(p, clock.Now())
	if p.X != 2105 || p.Y != 2106 || p.Char.X != 2105 || p.Char.Y != 2106 {
		t.Fatalf("movement did not arrive: player=(%d,%d) char=(%d,%d)", p.X, p.Y, p.Char.X, p.Char.Y)
	}

	stop := make([]byte, 52)
	binary.LittleEndian.PutUint16(stop[12:14], p.X)
	binary.LittleEndian.PutUint16(stop[14:16], p.Y)
	w.onActionStop(p.Session, stop)
	if p.X != 2105 || p.Y != 2106 || p.MovePublished {
		t.Fatalf("incorrect action stop: (%d,%d) published=%v", p.X, p.Y, p.MovePublished)
	}

	moveStop := make([]byte, 36)
	binary.LittleEndian.PutUint32(moveStop[20:24], uint32(p.X))
	binary.LittleEndian.PutUint32(moveStop[24:28], uint32(p.Y))
	w.onMoveStop(p.Session, moveStop)
	if p.X != 2105 || p.Y != 2106 || p.MovePublished {
		t.Fatalf("incorrect move stop: (%d,%d) published=%v", p.X, p.Y, p.MovePublished)
	}

	// The packet claims Armia, but the server must bind Azran from the
	// authoritative position and preserve the low six Merchant bits.
	p.X, p.Y = cityWarZones[1].exitX, cityWarZones[1].exitY
	p.Char.X, p.Char.Y = p.X, p.Y
	p.Char.Score.Merchant = 0xC5
	p.Char.RuntimeScore.Merchant = 0xC5
	w.updatePlayerSpatial(p)
	changeCity := make([]byte, 16)
	binary.LittleEndian.PutUint32(changeCity[12:16], 0)
	w.onChangeCity(p.Session, changeCity)
	settleWrites(w)
	if got := p.Char.Score.Merchant; got != 0x45 {
		t.Fatalf("ChangeCity did not bind Azran through Merchant bits: %#x", got)
	}
	if p.Char.RuntimeScore.Merchant != 0x45 || st.saves != 1 {
		t.Fatalf("ChangeCity did not synchronize/persist hometown: runtime=%#x saves=%d",
			p.Char.RuntimeScore.Merchant, st.saves)
	}
}

func TestChangeCityRollsBackMerchantWhenSaveFails(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.X, p.Y = cityWarZones[2].exitX, cityWarZones[2].exitY
	p.Char.X, p.Char.Y = p.X, p.Y
	p.Char.Score.Merchant = 0x07
	p.Char.RuntimeScore.Merchant = 0x07
	w.updatePlayerSpatial(p)
	st.err = errors.New("disk")

	pkt := make([]byte, 16)
	binary.LittleEndian.PutUint32(pkt[12:16], 2)
	w.onChangeCity(p.Session, pkt)
	settleWrites(w)

	if p.Char.Score.Merchant != 0x07 || p.Char.RuntimeScore.Merchant != 0x07 || st.saves != 1 {
		t.Fatalf("save failure did not restore hometown: base=%#x runtime=%#x saves=%d",
			p.Char.Score.Merchant, p.Char.RuntimeScore.Merchant, st.saves)
	}
}

func TestClearInventoryRollbackAndDisconnect(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: 100}
	p.Char.Inv[62] = model.Item{Index: 200}
	p.Char.Inv[63] = model.Item{Index: 300}

	st.err = errors.New("save falhou")
	w.executeClearInventory(p.Session, p)
	settleWrites(w)
	if p.Char.Inv[0].Index != 100 || p.Char.Inv[63].Index != 300 {
		t.Fatal("save failure did not restore inventory")
	}

	st.err = nil
	w.executeClearInventory(p.Session, p)
	settleWrites(w)
	for i, item := range p.Char.Inv {
		if item.Index != 0 {
			t.Fatalf("slot %d survived /limparinv: %d", i, item.Index)
		}
	}

	w.onDisconnect(p.Session)
	settleWrites(w)
	if w.players[p.Session] != nil || w.playersByID[p.ID] != nil {
		t.Fatal("disconnect left the player registered in the world")
	}
}

func TestL6GodGovernmentNeutralReentry(t *testing.T) {
	for _, language := range []lang.Language{lang.English, lang.Portuguese} {
		w, p, store := handlerTestWorld(t)
		w.language = language
		m := &Mob{ID: 1900, X: p.X + 1, Y: p.Y, Def: &model.NPCDef{Name: "GodGovernment", Tipo: model.TipoNPC, Score: &model.Score{Merchant: 68}}}
		w.registerMobSpatial(m)
		before := accountStateSnapshot(p.Account)
		for i := 0; i < 2; i++ {
			p.show(m.ID)
			w.onUseNPC(p.Session, useNPCPacket(m.ID))
			settleWrites(w)
			want := wire.MessagePanel(w.msg("_WG_Character_Has_Nothing_Right_Now"))
			pkt, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel || !reflect.DeepEqual(pkt[12:], want[12:]) || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatalf("expected neutral response language=%v visit=%d", language, i)
			}
			p.hide(m.ID)
		}
		if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || store.saves != 0 || p.ShopNPC != 0 || p.CraftNPC != 0 || p.CargoNPC != 0 {
			t.Fatal("unavailable exchange changed account or service state")
		}
	}
}
