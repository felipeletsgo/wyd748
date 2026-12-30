package game

import (
	"bytes"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestCelestialPublicationAfterAck(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level uint32
		roll  int
	}{
		{"unlock", 89, 59}, {"locked", 89, 60}, {"arcana", maxCelestialLevel, 29}, {"failed", maxCelestialLevel, 30}, {"create", 120, 0}, {"switch", 120, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, backend, q, release := criticalCelestialQueueFixture(t, tc.level)
			observer, _ := networkedTestPlayer(2, "Observer", p.X, p.Y)
			observer.show(p.ID)
			w.players[observer.Session] = observer
			claimPlayers(w)
			w.playersByID[observer.ID] = observer
			w.updatePlayerSpatial(observer)
			w.rng = fixedRNG{value: tc.roll}
			p.Char.Evolution = "celestial"
			p.Char.Equip[1] = model.Item{Index: 3501}
			p.Char.Inv[0] = model.Item{Index: furyStoneItem}
			p.SpecialCoins = map[string]uint32{fameCounter: 500}
			action := "celestial_fury"
			count := 1
			switch tc.name {
			case "create":
				action = "celestial_ideal"
				p.Char.Equip[sefirotSlot] = model.Item{Index: 1763}
				p.Char.Inv[0] = model.Item{Index: idealStoneItem}
			case "switch":
				configureCelestialShortcutForms(p, 0, 3)
				action = "celestial_switch"
				count = 2
			case "arcana", "failed":
				for n := 1; n <= 4; n++ {
					p.Char.Inv[n] = model.Item{Index: uint16(5333 + n)}
				}
			}
			readPvPTestPackets(t, p)
			for n := 0; n < count; n++ {
				if err := w.queueCelestialConsumable(p, 0, action); err != nil {
					t.Fatal(err)
				}
				awaitCriticalWrite(t, backend.entered)
				if p.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("early publication")
				}
				settleCriticalCelestialWrite(t, w, q, release)
				packets := readPvPTestPackets(t, p)
				counts := map[uint16]int{}
				for _, pkt := range packets {
					counts[wire.ParseHeader(pkt).Type]++
				}
				view := readPvPTestPackets(t, observer)
				if tc.name == "failed" {
					if len(packets) != 2 || counts[wire.OpUpdateCarry] != 1 || counts[wire.OpMessagePanel] != 1 ||
						len(view) != 0 || p.Char.CelestialArcana || p.Char.Equip[1].Index != 3501 ||
						counterBalance(p, fameCounter) != 0 {
						t.Fatalf("failed composition must update only the owner's carry and notice: %v", counts)
					}
					for _, item := range p.Char.Inv[:5] {
						if item.Index != 0 {
							t.Fatal("failed composition did not consume the stones")
						}
					}
					continue
				}
				if counts[wire.OpUpdateEtc] != 1 || counts[wire.OpUpdateCarry] != 1 || counts[wire.OpUpdateEquip] != 1 {
					t.Fatalf("owner frames %v", counts)
				}
				var total, saved int
				slot := byte(0)
				if tc.name == "create" {
					slot = sefirotSlot
				}
				if tc.name == "arcana" {
					slot = 1
				}
				found := slot == 0
				for _, pkt := range packets {
					total += len(pkt)
					switch wire.ParseHeader(pkt).Type {
					case wire.OpSendItem:
						if bytes.Equal(pkt[12:], wire.SendItem(p.ID, placeEquip, slot, p.Char.Equip[slot])[12:]) {
							found = true
						}
					case wire.OpUpdateEquip, wire.OpUpdateEtc:
						saved += len(pkt)
					}
				}
				if !found || saved != 96 {
					t.Fatalf("missing slot %d or wrong byte delta %d", slot, saved)
				}
				t.Logf("%d frames, %d bytes, removed 2 frames (%d bytes)", len(packets), total, saved)
				if len(view) != 2 || wire.ParseHeader(view[0]).Type != wire.OpSetHpMp || wire.ParseHeader(view[1]).Type != wire.OpUpdateEquip || !bytes.Equal(view[1][12:], playerAppearancePacket(p)[12:]) {
					t.Fatalf("observer frames %d", len(view))
				}
			}
		})
	}
}

func TestCelestialPublicationRetainsTransformation(t *testing.T) {
	w, p, _ := newCelestialWorld(t, 120)
	p.Char.Evolution = "celestial"
	p.Char.Affects[0] = model.Affect{Type: 16, Value: 1, Level: 200, ExpiresAt: time.Now().Add(time.Hour)}
	readPvPTestPackets(t, p)
	w.syncCelestialPlayer(p)
	var views [][]byte
	for _, pkt := range readPvPTestPackets(t, p) {
		if wire.ParseHeader(pkt).Type == wire.OpUpdateEquip {
			views = append(views, pkt[12:])
		}
	}
	if len(views) != 2 || bytes.Equal(views[0], views[1]) || !bytes.Equal(views[1], playerAppearancePacket(p)[12:]) {
		t.Fatalf("unexpected equipment %x", views)
	}
}

func TestCelestialPublicationExpiredMount(t *testing.T) {
	w, p, _ := newCelestialWorld(t, 120)
	p.Char.Evolution = "celestial"
	p.Char.Equip[mountSlot] = model.Item{Index: 2330, ExpiresUnix: 100}
	p.Char.Equip[mountSlot].SetMountHP(100)
	p.expiredMountDeadline = 100
	readPvPTestPackets(t, p)
	w.syncCelestialPlayer(p)
	var views [][]byte
	for _, pkt := range readPvPTestPackets(t, p) {
		if wire.ParseHeader(pkt).Type == wire.OpUpdateEquip {
			views = append(views, pkt[12:])
		}
	}
	if len(views) != 2 || bytes.Equal(views[0], views[1]) || !bytes.Equal(views[1], playerAppearancePacket(p)[12:]) {
		t.Fatalf("unexpected mounted equipment %x", views)
	}
}
