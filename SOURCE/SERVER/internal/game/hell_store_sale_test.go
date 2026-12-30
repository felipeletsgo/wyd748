package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func hellStoreSalePacket(merchant, sourceType, slot uint16, price uint32) []byte {
	request := saleIngressPacket(merchant, sourceType, slot)
	binary.LittleEndian.PutUint32(request[20:24], price)
	return request
}

func TestDionysRefusesItemSales(t *testing.T) {
	for _, name := range []string{"quoted", "legacy"} {
		t.Run(name, func(t *testing.T) {
			w, p, st, merchant := hellStoreWorld(t)
			attachDionysStore(w, p, merchant)
			if !w.hellStoreAvailable(p, merchant) {
				t.Fatal("expected a live Dionys with crafting available")
			}
			w.items[419] = model.ItemDef{Index: 419, Price: 200000}
			p.Char.Inv[5] = model.Item{Index: 419, UID: "dionys-carry-item"}
			gold, carry := p.Char.Gold, p.Char.Inv
			if name == "quoted" {
				w.onQuotedSellItem(p.Session, hellStoreSalePacket(merchant.ID, placeInv, 5, 25000))
			} else {
				request := inboundPacket(wire.OpSellItem, 20)
				binary.LittleEndian.PutUint16(request[12:14], merchant.ID)
				binary.LittleEndian.PutUint16(request[14:16], placeInv)
				binary.LittleEndian.PutUint16(request[16:18], 5)
				w.onSellItem(p.Session, request)
				settleWrites(w)
			}
			if p.Char.Gold != gold || p.Char.Inv != carry || st.saves != 0 {
				t.Fatal("Dionys sale changed inventory, gold, or persisted state")
			}
			frame, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(frame) || wire.ParseHeader(frame).Type != wire.OpMessagePanel || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("Dionys should send only the localized refusal")
			}
		})
	}
}

func TestHellStorePublicSaleRetainsQuarterPrice(t *testing.T) {
	w, p, st, merchant := hellStoreWorld(t)
	w.items[419] = model.ItemDef{Index: 419, Price: 200000}
	p.Char.Inv[5] = model.Item{Index: 419}
	gold := p.Char.Gold
	w.onQuotedSellItem(p.Session, hellStoreSalePacket(merchant.ID, placeInv, 5, 50000))
	settleWrites(w)
	if p.Char.Gold != gold+50000 || p.Char.Inv[5] != (model.Item{}) || st.saves != 1 {
		t.Fatal("public merchant changed its quarter-price economics")
	}
	for _, expected := range []uint16{wire.OpSendItem, wire.OpUpdateEtc} {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != expected {
			t.Fatal("sale did not publish inventory then gold after commit")
		}
	}
	if p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("unexpected extra sale response")
	}
}
