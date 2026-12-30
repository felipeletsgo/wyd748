package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func fairyTestDef(index uint16, days int) model.ItemDef {
	def := model.ItemDef{Index: index}
	if days > 0 {
		def.StaticEffects = []model.StaticEffect{
			{Name: "EF_WDAY", Value: days},
			{Name: "EF_HOUR", Value: 0},
			{Name: "EF_MIN", Value: 0},
		}
	}
	return def
}

func fairyTestWorld() *World {
	items := make(map[uint16]model.ItemDef)
	for _, index := range []uint16{3900, 3901, 3902, 3903, 3904, 3905, 3906, 3907, 3908} {
		days := 3
		if index >= 3903 && index <= 3905 {
			days = 5
		}
		if index >= 3906 {
			days = 7
		}
		items[index] = fairyTestDef(index, days)
	}
	items[3911] = fairyTestDef(3911, 7)
	items[3912] = fairyTestDef(3912, 15)
	items[3913] = fairyTestDef(3913, 30)
	items[3914] = fairyTestDef(3914, 7)
	items[3915] = fairyTestDef(3915, 7)
	return inlineWorld(&World{items: items})
}

func TestFairyBonusMatrix(t *testing.T) {
	w := fairyTestWorld()
	for _, tc := range []struct {
		name      string
		index     uint16
		exp, drop int
	}{
		{name: "green", index: 3900, exp: 16},
		{name: "blue", index: 3901, drop: 32},
		{name: "red", index: 3902, exp: 16, drop: 32},
		{name: "green 7 days with increased EXP", index: 3911, exp: 32},
		{name: "green 15 days", index: 3912, exp: 32},
		{name: "green 30 days", index: 3913, exp: 32},
		{name: "silver", index: 3914, exp: 16, drop: 32},
		{name: "gold", index: 3915, exp: 18, drop: 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ch := &model.Char{}
			ch.Equip[fairySlot] = model.Item{Index: tc.index}
			got := w.activeFairyBonus(ch)
			if got.expPercent != tc.exp || got.dropPercent != tc.drop {
				t.Fatalf("bonus=%+v, want exp=%d drop=%d", got, tc.exp, tc.drop)
			}
		})
	}
}

func TestFairyFirstEquipUsesUIDBoundAbsoluteDeadline(t *testing.T) {
	w := fairyTestWorld()
	now := time.Unix(1_700_000_000, 0).UTC()
	item := model.Item{Index: 3900, UID: "11111111111141118111111111111111"}
	changed, err := w.activateTimedItem(&item, fairySlot, now)
	if err != nil || !changed {
		t.Fatalf("activation changed=%t err=%v", changed, err)
	}
	if item.ActivatedUnix != now.Unix() || item.ExpiresUnix != now.Add(3*24*time.Hour).Unix() {
		t.Fatalf("unexpected deadline: %+v", item)
	}
	before := item
	changed, err = w.activateTimedItem(&item, fairySlot, now.Add(time.Hour))
	if err != nil || changed || item != before {
		t.Fatalf("second equip reset deadline: changed=%t err=%v item=%+v", changed, err, item)
	}
}

func TestFairyDeadlineContinuesUnequippedAndOffline(t *testing.T) {
	w := fairyTestWorld()
	now := time.Unix(1_700_000_000, 0).UTC()
	item := model.Item{Index: 3902, UID: "22222222222242228222222222222222"}
	if _, err := w.activateTimedItem(&item, fairySlot, now); err != nil {
		t.Fatal(err)
	}
	// The deadline belongs to the UID, not to a Player clock or an equipment
	// slot. Moving/relogging cannot pause or reset it.
	copyInInventory := item
	if copyInInventory.ExpiresUnix != now.Add(3*24*time.Hour).Unix() {
		t.Fatalf("deadline changed outside equipment: %+v", copyInInventory)
	}
	if _, err := w.activateTimedItem(&copyInInventory, fairySlot, now.Add(4*24*time.Hour)); !errors.Is(err, errTimedItemExpired) {
		t.Fatalf("expired fairy accepted after offline time: %v", err)
	}
}

func TestExpiredFairyProvidesNoBonus(t *testing.T) {
	w := fairyTestWorld()
	w.clock = newFakeClock(time.Unix(1_700_000_000, 0))
	ch := &model.Char{}
	ch.Equip[fairySlot] = model.Item{Index: 3915, ActivatedUnix: 1, ExpiresUnix: 2}
	if got := w.activeFairyBonus(ch); got != (fairyBonus{}) {
		t.Fatalf("expired fairy bonus=%+v", got)
	}
}

func TestDirectSilverUsesCatalogDuration(t *testing.T) {
	w := fairyTestWorld()
	ch := &model.Char{}
	ch.Equip[fairySlot] = model.Item{Index: 3914}
	if got := w.activeFairyBonus(ch); got != (fairyBonus{expPercent: 16, dropPercent: 32}) {
		t.Fatalf("direct silver bonus=%+v", got)
	}
	if !w.hasActiveSilverFairy(ch) {
		t.Fatal("active silver fairy must enable Water automation")
	}
}

func TestFairyFlashUsesEquippedFairyAndCommitsBothSlots(t *testing.T) {
	for _, tc := range []struct {
		name         string
		flash, fairy uint16
		want         uint16
		keepTarget   bool
		expired      bool
		storeReject  bool
	}{
		{name: "red three days", flash: silverFlashIndex, fairy: 3902, want: silverFairyIndex},
		{name: "red five days", flash: silverFlashIndex, fairy: 3905, want: silverFairyIndex},
		{name: "red seven days", flash: silverFlashIndex, fairy: 3908, want: silverFairyIndex},
		{name: "silver", flash: goldFlashIndex, fairy: silverFairyIndex, want: goldFairyIndex},
		{name: "gold requires silver", flash: goldFlashIndex, fairy: 3902},
		{name: "silver requires red", flash: silverFlashIndex, fairy: 3900},
		{name: "expired", flash: silverFlashIndex, fairy: 3902, expired: true},
		{name: "explicit destination", flash: silverFlashIndex, fairy: 3902, keepTarget: true},
		{name: "write rejected", flash: silverFlashIndex, fairy: 3902, want: silverFairyIndex, storeReject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, fallback, backend, queue, release := criticalCargoFixture(t)
			w.clock = newFakeClock(w.now())
			queue.now = w.now
			if tc.storeReject {
				backend.failure = criticalCertifiedRejection(t)
			}
			w.items = fairyTestWorld().items
			w.items[tc.flash] = model.ItemDef{Index: tc.flash}
			now := w.now().Unix()
			fairy := model.Item{Index: tc.fairy, UID: "11111111111141118111111111111111", ActivatedUnix: now - 60, ExpiresUnix: now + 300}
			if tc.expired {
				fairy.ExpiresUnix = now
			}
			flash := model.Item{Index: tc.flash, UID: "22222222222242228222222222222222"}
			setItemAmount(&flash, 2)
			p.Char.Equip[fairySlot], p.Char.Inv[0] = fairy, flash
			before := accountStateSnapshot(p.Account)
			packet := useItemPacket(0, 0)
			if !tc.keepTarget {
				clear(packet[20:28])
			}
			w.onUseItem(p.Session, packet)
			assertCriticalCargoUnchanged(t, p, before, fallback)
			if tc.want == 0 {
				if len(queue.pending) != 0 || p.Session.QueuedPacketsForTest() != 2 {
					t.Fatal("rejection must resync the Flash and send the reason")
				}
				return
			}
			write := awaitCriticalWrite(t, backend.entered)
			wantFairy, wantFlash := fairy, flash
			wantFairy.Index = tc.want
			consumeOne(&wantFlash)
			proposed := write.accounts[0].Chars[p.CharSlot]
			durableFairy := wantFairy
			durableFairy.PausedUnix = w.now().Unix()
			if proposed.Equip[fairySlot] != durableFairy || proposed.Inv[0] != wantFlash {
				t.Fatalf("unexpected durable upgrade: fairy=%+v flash=%+v", proposed.Equip[fairySlot], proposed.Inv[0])
			}
			w.onUseItem(p.Session, packet)
			if len(queue.pending) != 1 || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("repeated request published or queued another write before acknowledgement")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if tc.storeReject {
				assertCriticalCargoUnchanged(t, p, before, fallback)
				if w.criticalPlayerReserved(p) || p.Session.QueuedPacketsForTest() == 0 {
					t.Fatal("certified rejection must release the reservation and notify the owner")
				}
				return
			}
			if p.Char.Equip[fairySlot] != wantFairy || p.Char.Inv[0] != wantFlash || w.criticalPlayerReserved(p) {
				t.Fatal("acknowledgement must publish both changes and release the reservation")
			}
			items := 0
			for packet, ok := p.Session.DequeuePacketForTest(); ok; packet, ok = p.Session.DequeuePacketForTest() {
				if wire.Decrypt(packet) && wire.ParseHeader(packet).Type == wire.OpSendItem {
					items++
				}
			}
			if items != 2 {
				t.Fatalf("owner received %d item updates; want Carry and Equip", items)
			}
		})
	}
}
