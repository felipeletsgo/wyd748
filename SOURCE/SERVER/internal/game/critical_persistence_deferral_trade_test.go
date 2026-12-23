package game

import (
	"encoding/binary"
	"strings"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Some packets name only a slot. While a trade commits, that slot can receive
// another item. A waiting packet must not then act on the received item, but
// it must still act on the items outside the trade.
func TestDeferredItemPacketsNeverReachTradedItem(t *testing.T) {
	const stack = economyMoneyItem // stackable and usable
	given, received, kept := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	build := func(op uint16, size int, words ...uint32) func(*Player, uint32) []byte {
		return func(p *Player, slot uint32) []byte {
			b := wire.Build(op, p.ID, size)
			for i, word := range words {
				if word == ^uint32(0) {
					word = slot
				}
				binary.LittleEndian.PutUint32(b[12+i*4:], word)
			}
			return b
		}
	}
	const slot = ^uint32(0)
	move := func(p *Player, from uint32) []byte {
		b := wire.Build(wire.OpSwapItem, p.ID, 20)
		b[12], b[13], b[14], b[15] = placeInv, byte(from), placeInv, byte(from+10)
		return b
	}
	remove := build(wire.OpDeleteItem, deleteItemPacketSize, slot, uint32(stack))
	for _, test := range []struct {
		name    string
		packets []func(*Player, uint32) []byte
	}{
		{"delete", []func(*Player, uint32) []byte{remove}},
		{"drop", []func(*Player, uint32) []byte{func(p *Player, from uint32) []byte {
			b := build(wire.OpDropItem, 32, placeInv, slot)(p, from)
			binary.LittleEndian.PutUint16(b[24:], p.X)
			binary.LittleEndian.PutUint16(b[26:], p.Y)
			return b
		}}},
		{"split", []func(*Player, uint32) []byte{build(wire.OpSplitItem, splitItemPacketSize, slot, uint32(stack), 1)}},
		{"move", []func(*Player, uint32) []byte{move}},
		{"use", []func(*Player, uint32) []byte{build(wire.OpUseItem, 36, placeInv, slot)}},
		{"move then delete", []func(*Player, uint32) []byte{move, func(p *Player, from uint32) []byte { return remove(p, from+10) }}},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := newEconomySimulation(t, economyConfig{seed: 1, steps: 1})
			e.st.rejection = nil // this test commits every write
			a, b := e.players[4], e.players[5]
			item := func(uid string) model.Item {
				return model.Item{Index: stack, UID: uid, Eff: [6]byte{effectAmount, 9}}
			}
			a.Char.Inv, b.Char.Inv = [model.MaxCarry]model.Item{}, [model.MaxCarry]model.Item{}
			a.Char.Inv[0], a.Char.Inv[1], b.Char.Inv[0] = item(given), item(kept), item(received)
			a.Trade = &TradeState{id: 9, OpponentID: b.ID, CarryPos: emptyTradePositions()}
			b.Trade = &TradeState{id: 9, OpponentID: a.ID, CarryPos: emptyTradePositions()}
			aInv, bInv := a.Char.Inv, b.Char.Inv
			aInv[0], bInv[0] = b.Char.Inv[0], a.Char.Inv[0]
			if err := e.w.queueTrade(a, b, aInv, bInv, a.Char.Gold, b.Char.Gold); err != nil {
				t.Fatal(err)
			}
			for from := range uint32(2) {
				for _, packet := range test.packets {
					pkt := packet(a, from)
					binary.LittleEndian.PutUint16(pkt, uint16(len(pkt)))
					e.w.handle(command{s: a.Session, pkt: pkt})
				}
			}
			if e.w.criticalDeferredCount != 2*len(test.packets) {
				t.Fatalf("the fixture deferred %d packets", e.w.criticalDeferredCount)
			}
			if err := e.settle(); err != nil {
				t.Fatal(err)
			}
			if got := a.Char.Inv[0]; got != item(received) {
				t.Fatalf("a waiting packet changed the received item; slot holds %+v", got)
			}
			if a.Char.Inv[1] == item(kept) || e.w.criticalDeferredCount != 0 {
				t.Fatalf("a packet for an item outside the trade was lost: %+v", a.Char.Inv[1])
			}
		})
	}
}
