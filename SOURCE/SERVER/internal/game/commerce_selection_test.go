package game

import (
	"encoding/binary"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func fixtureBuy(merchant uint16, item model.Item, cost uint32) []byte {
	b := inboundPacket(wire.OpMerchantBuyV1, 40)
	binary.LittleEndian.PutUint16(b[12:], merchant)
	binary.LittleEndian.PutUint32(b[24:], 1)
	wire.PutItem(b, 28, item)
	binary.LittleEndian.PutUint32(b[36:], cost)
	return b
}
func (w *World) fixtureQuote(p *Player, m *Mob) {
	p.shopGeneration = 1
	kind, _ := shopTypeForMerchant(m.Def.Score.Merchant)
	items := shopDisplayList(m.Def.Vende, kind)
	p.shopQuote, _ = w.buildShopQuote(p, m, items, kind, wire.ShopList(items, 0, kind))
	settleWrites(w)
}

// Older domain fixtures supply native grid coordinates. Only tests translate them.
func (w *World) onBuyItem(s *net.Session, pkt []byte) {
	if len(pkt) == 24 {
		p := w.players[s]
		b := inboundPacket(wire.OpMerchantBuyV1, 40)
		copy(b[6:24], pkt[6:])
		if p != nil {
			if m := w.mobsByID[p.ShopNPC]; m != nil && m.Def != nil && m.Def.Score != nil {
				w.fixtureQuote(p, m)
				settleWrites(w)
				i, ok := shopSlotFromClient(binary.LittleEndian.Uint16(b[14:]))
				if ok && i < 27 {
					binary.LittleEndian.PutUint32(b[24:], 1)
					copy(b[28:], p.shopQuote.items[i][:])
					binary.LittleEndian.PutUint32(b[36:], p.shopQuote.prices[i])
				}
			}
		}
		pkt = b
	}
	w.onQuotedBuy(s, pkt)
	settleWrites(w)
}

func TestL6CommerceQuote(t *testing.T) {
	w, p, _, m, base, q, release := criticalShopFixture(t, "buy")
	req := inboundPacket(wire.OpMerchantRequestV1, 20)
	binary.LittleEndian.PutUint16(req[12:], m.ID)
	binary.LittleEndian.PutUint16(req[14:], 1)
	binary.LittleEndian.PutUint32(req[16:], 19)
	start := time.Now()
	w.onUseNPC(p.Session, req)
	list, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(list) || len(list) != 352 || wire.ParseHeader(list).Type != wire.OpMerchantListV1 || binary.LittleEndian.Uint32(list[240:]) != 19 {
		t.Fatalf("unexpected quote length %d", len(list))
	}
	t.Logf("actor to queue and local decode %s, request %d reply %d", time.Since(start), len(req), len(list))
	buy := inboundPacket(wire.OpMerchantBuyV1, 40)
	binary.LittleEndian.PutUint16(buy[12:], m.ID)
	copy(buy[24:28], list[240:244])
	copy(buy[28:36], list[16:24])
	copy(buy[36:], list[244:248])
	for _, off := range []int{12, 24, 28, 30, 36} {
		buy[off] ^= 1
		w.onQuotedBuy(p.Session, buy)
		buy[off] ^= 1
		if w.criticalPlayerReserved(p) || p.Char.Gold != 10000 {
			t.Fatalf("changed byte %d admitted", off)
		}
	}
	w.onQuotedBuy(p.Session, buy)
	if !w.criticalPlayerReserved(p) || p.Char.Gold != 10000 {
		t.Fatal("invalid admission boundary")
	}
	proposal := awaitCriticalWrite(t, base.entered)
	if proposal.accounts[0].Chars[p.CharSlot].Gold != 9000 {
		t.Fatal("wrong proposal")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if p.Char.Gold != 9000 || w.shuttingDown {
		t.Fatal("missing committed debit")
	}
}
func TestL6CommerceSeal(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 400)
	p.Account.CelestialCapsules = []model.CelestialCapsule{{ID: 9, ItemUID: "seal-9"}}
	p.Char.Inv[3] = model.NewCelestialSeal("seal-9", 9)
	b := inboundPacket(wire.OpSealSelectionV1, 28)
	b[12], b[13], b[16] = 1, 3, 17
	wire.PutItem(b, 20, p.Char.Inv[3])
	selectSeal := func() []byte {
		w.selectSeal(p.Session, b)
		reply, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(reply) || len(reply) != 36 {
			t.Fatal("selection reply")
		}
		confirm := inboundPacket(wire.OpSealExtractV1, 60)
		confirm[12], confirm[16] = placeInv, 3
		copy(confirm[52:], reply[28:])
		return confirm
	}
	first := selectSeal()
	p.Char.Inv[3].UID = "different"
	if p.consumeSealSelection(first) {
		t.Fatal("accepted replaced UID")
	}
	p.Char.Inv[3].UID = "seal-9"
	if p.consumeSealSelection(first) {
		t.Fatal("accepted replay")
	}
	fresh := selectSeal()
	if !p.consumeSealSelection(fresh) || p.consumeSealSelection(fresh) {
		t.Fatal("selection not single use")
	}
}
func TestL6CommerceSizes(t *testing.T) {
	for op, size := range map[uint16]int{wire.OpSealSelectionV1: 28, wire.OpSealExtractV1: 60, wire.OpMerchantRequestV1: 20, wire.OpMerchantBuyV1: 40} {
		if n, ok := exactInboundPacketSize(op); !ok || n != size {
			t.Fatalf("wrong size %x", op)
		}
	}
	for _, op := range []uint16{wire.OpPutoutSeal, wire.OpBuyItem} {
		if _, ok := exactInboundPacketSize(op); ok {
			t.Fatal("unbound legacy write")
		}
	}
}
