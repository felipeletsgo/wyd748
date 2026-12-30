package game

import (
	"encoding/binary"
	"reflect"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func requestStone(t *testing.T, w *World, p *Player) ([]byte, []byte) {
	t.Helper()
	readPvPTestPackets(t, p)
	b := wire.Build(wire.OpCelestialDecision, p.ID, 36)
	b[12], b[16] = 1, 42
	w.onCelestialDecision(p.Session, b)
	settleWrites(w)
	frames := readPvPTestPackets(t, p)
	if len(frames) != 1 || len(frames[0]) != 48 || wire.ParseHeader(frames[0]).Type != wire.OpCelestialQuote {
		t.Fatalf("quote frames %x", frames)
	}
	q := frames[0]
	if q[12] != 1 || q[28] != 42 || q[14] != 0 || binary.LittleEndian.Uint16(q[16:]) != p.Char.Inv[0].Index {
		t.Fatal("quote binding")
	}
	b[13], b[16] = 1, 0
	copy(b[20:], q[32:])
	return q, b
}

func stoneRules(w *World) {
	w.items = map[uint16]model.ItemDef{idealStoneItem: {Index: idealStoneItem}, furyStoneItem: {Index: furyStoneItem}}
	w.volatiles = model.VolatileCatalog{Items: map[uint16]model.VolatileRule{idealStoneItem: {Action: "celestial_ideal", Consume: true}, furyStoneItem: {Action: "celestial_fury", Consume: true}}, ItemCodes: map[uint16]int{idealStoneItem: 211, furyStoneItem: 187}}
}

func TestStoneConsentCosts(t *testing.T) {
	for _, tc := range []struct {
		name                string
		level               uint32
		kind, class, chance byte
		fame                uint32
		roll                int
	}{
		{"ascend", 399, 1, 2, 100, 0, 0},
		{"TK", 120, 2, 0, 100, 100, 0}, {"FM", 120, 2, 1, 100, 100, 0}, {"BM", 120, 2, 2, 100, 100, 0}, {"HT", 120, 2, 3, 100, 100, 0},
		{"unlock", 89, 3, 2, 60, 500, 59}, {"locked", 89, 3, 2, 60, 500, 60}, {"arcana", 199, 4, 2, 30, 500, 29}, {"failed", 199, 4, 2, 30, 500, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, backend, queue, release := criticalCelestialQueueFixture(t, tc.level)
			stoneRules(w)
			w.rng = fixedRNG{value: tc.roll}
			p.SpecialCoins = map[string]uint32{fameCounter: tc.fame}
			if tc.kind != 1 {
				p.Char.Evolution = "celestial"
			}
			if tc.kind == 2 {
				p.Char.Equip[sefirotSlot] = model.Item{Index: 1760 + uint16(tc.class)}
			}
			if tc.kind >= 3 {
				p.Char.Inv[0] = model.Item{Index: furyStoneItem}
				p.Char.Equip[1] = model.Item{Index: 3501}
				if tc.kind == 4 {
					for n := 1; n <= 4; n++ {
						p.Char.Inv[n] = model.Item{Index: uint16(5333 + n)}
					}
				}
			}
			q, b := requestStone(t, w, p)
			if q[13] != tc.kind || q[15] != tc.class || q[18] != tc.chance || binary.LittleEndian.Uint32(q[20:]) != tc.fame || len(queue.pending) != 0 {
				t.Fatalf("bad quote %x", q)
			}
			if tc.kind == 2 && (binary.LittleEndian.Uint16(q[24:]) != 1760+uint16(tc.class) || q[26] != 1) || tc.kind == 4 && (binary.LittleEndian.Uint16(q[24:]) != 5334 || q[26] != 4) {
				t.Fatal("ingredient mismatch")
			}
			w.onCelestialDecision(p.Session, b)
			awaitCriticalWrite(t, backend.entered)
			slot := p.CharSlot
			settleCriticalCelestialWrite(t, w, queue, release)
			w.onCelestialDecision(p.Session, b)
			ch := p.Account.Chars[slot]
			if len(queue.pending) != 0 || ch.Inv[0].Index == idealStoneItem || ch.Inv[0].Index == furyStoneItem || counterBalance(p, fameCounter) != 0 {
				t.Fatal("payment or replay")
			}
			switch tc.kind {
			case 1:
				if ch.Evolution != "celestial" || ch.Exp != 0 || ch.LearnedSkill != celestialSoulBit || ch.Equip[model.CapeSlot].Index != 3197 {
					t.Fatal("ascension")
				}
			case 2:
				if ch.AlternateCelestial == nil || ch.AlternateCelestial.Class != tc.class || ch.Equip[sefirotSlot].Index != 0 {
					t.Fatal("class or debit")
				}
			case 3:
				if ch.CelestialLevel90Unlocked != (tc.roll < 60) {
					t.Fatal("unlock")
				}
			case 4:
				if ch.CelestialArcana != (tc.roll < 30) {
					t.Fatal("arcana")
				}
				for n := 1; n <= 4; n++ {
					if ch.Inv[n].Index != 0 {
						t.Fatal("unpaid ingredient")
					}
				}
			}
		})
	}
}

func TestStoneConsentRejectsChanges(t *testing.T) {
	w, p, backend, queue, _ := criticalCelestialQueueFixture(t, 199)
	stoneRules(w)
	p.Char.Evolution = "celestial"
	p.Char.Inv[0] = model.Item{Index: furyStoneItem}
	p.Char.Equip[1] = model.Item{Index: 3501}
	p.SpecialCoins = map[string]uint32{fameCounter: 510}
	for n := 1; n <= 4; n++ {
		p.Char.Inv[n] = model.Item{Index: uint16(5333 + n)}
	}
	w.onUnquotedItem(p.Session, useItemPacket(0, 0))
	for _, name := range []string{"cancel", "version", "short", "wrong token", "slot", "stone", "fame", "level", "cythera", "form", "expired"} {
		_, b := requestStone(t, w, p)
		switch name {
		case "cancel":
			b[13] = 2
		case "version":
			b[12] = 2
		case "short":
			b = b[:35]
		case "wrong token":
			b[20] ^= 1
		case "slot":
			p.Char.Inv[0].UID = "replacement"
		case "stone":
			p.Char.Inv[3].UID = "replacement"
		case "fame":
			p.SpecialCoins[fameCounter]--
		case "level":
			p.Char.Score.Level = 198
		case "cythera":
			p.Char.Equip[1].Index = 3502
		case "form":
			w.advanceForm(p)
		case "expired":
			w.clock.(*fakeClock).Advance(30 * time.Second)
		}
		before := accountStateSnapshot(p.Account)
		w.onCelestialDecision(p.Session, b)
		if name == "cancel" {
			b[13] = 1
			w.onCelestialDecision(p.Session, b)
		}
		if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || len(queue.pending) != 0 || len(backend.entered) != 0 {
			t.Fatal(name)
		}
		p.Char.Score.Level = 199
	}
}

func TestStoneConsentWorldDispatch(t *testing.T) {
	w, p, backend, queue, release := criticalCelestialQueueFixture(t, 120)
	stoneRules(w)
	p.Char.Evolution = "celestial"
	p.SpecialCoins = map[string]uint32{fameCounter: 100}
	send := func(b []byte) {
		binary.LittleEndian.PutUint16(b, uint16(len(b)))
		w.handle(command{s: p.Session, pkt: b})
	}
	bare := wire.Build(wire.OpUseItem, p.ID, 36)
	bare[12] = placeInv
	p.Char.Equip[sefirotSlot] = model.Item{Index: 1761}
	send(bare)
	if len(queue.pending) != 0 {
		t.Fatal("unquoted item admitted")
	}
	b := wire.Build(wire.OpCelestialDecision, p.ID, 36)
	b[12], b[16] = 1, 99
	p.Char.Equip[sefirotSlot] = model.Item{}
	send(b)
	if p.celestialQuote != nil || p.Session.QueuedPacketsForTest() == 0 {
		t.Fatal("missing Sefirot feedback")
	}
	readPvPTestPackets(t, p)
	p.Char.Equip[sefirotSlot] = model.Item{Index: 1761}
	send(b)
	frames := readPvPTestPackets(t, p)
	if len(frames) != 1 || len(frames[0]) != 48 || frames[0][15] != 1 {
		t.Fatalf("dispatch quote %x", frames)
	}
	b[13], b[16] = 1, 0
	copy(b[20:], frames[0][32:])
	p.Char.Equip[sefirotSlot].Index = 1762
	send(b)
	if len(queue.pending) != 0 || counterBalance(p, fameCounter) != 100 {
		t.Fatal("class change charged")
	}
	readPvPTestPackets(t, p)
	b = wire.Build(wire.OpCelestialDecision, p.ID, 36)
	b[12], b[16] = 1, 100
	send(b)
	frames = readPvPTestPackets(t, p)
	if len(frames) != 1 || len(frames[0]) != 48 || frames[0][15] != 2 {
		t.Fatal("replacement quote")
	}
	b[13], b[16] = 1, 0
	copy(b[20:], frames[0][32:])
	send(b)
	awaitCriticalWrite(t, backend.entered)
	settleCriticalCelestialWrite(t, w, queue, release)
	if counterBalance(p, fameCounter) != 0 || p.Char.AlternateCelestial == nil || p.Char.AlternateCelestial.Class != 2 {
		t.Fatal("dispatch settlement")
	}
}
