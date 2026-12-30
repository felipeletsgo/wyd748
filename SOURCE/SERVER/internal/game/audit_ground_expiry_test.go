package game

import (
	"encoding/binary"
	"math/rand"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestAuditGroundCellDirectBucketMatchesCanonical(t *testing.T) {
	w := worldWithNetworkedPlayers()
	w.setGroundItemsForTest(
		&GroundItem{ID: 1, X: 1024, Y: 1024, InstanceID: " private-a "},
		&GroundItem{ID: 2, X: 1025, Y: 1024, Permanent: true},
		&GroundItem{ID: 3, X: 1023, Y: 1023},
	)
	source, ghost := w.groundItems[1], &GroundItem{ID: 1, X: 1024, Y: 1024, Permanent: true}
	if !w.groundCellOccupied(1024, 1024, "private-a") || w.groundCellOccupied(1024, 1024, "") {
		t.Fatal("the ground index does not match the registered items")
	}
	w.groundItemCells[spatialKey(1024, 1024)][1] = ghost
	if w.groundCellOccupied(1024, 1024, "") {
		t.Fatal("stale item with a reused ID occupied a cell")
	}
	w.registerGroundItem(source)
	random := rand.New(rand.NewSource(33))
	spaces := []string{"", "private-a", "private-b"}
	for id := uint16(4); id < 325; id++ {
		w.registerGroundItem(&GroundItem{
			ID: id, X: uint16(1000 + random.Intn(80)), Y: uint16(1000 + random.Intn(80)),
			InstanceID: spaces[random.Intn(len(spaces))], Permanent: id%19 == 0,
		})
	}
	for i := 0; i < 30_000; i++ {
		x, y := uint16(1000+random.Intn(80)), uint16(1000+random.Intn(80))
		space := spaces[random.Intn(len(spaces))]
		want := false
		for _, item := range w.groundItems {
			if item.X == x && item.Y == y && item.occupiesGroundSpace(space) {
				want = true
				break
			}
		}
		if got := w.groundCellOccupied(x, y, space); got != want {
			t.Fatalf("query %d (%d,%d,%q) returned %v, want %v", i, x, y, space, got, want)
		}
	}
	if got := testing.AllocsPerRun(100, func() { w.groundCellOccupied(1024, 1024, "private-a"); settleWrites(w) }); got != 0 {
		t.Fatalf("steady ground cell lookup allocates %f", got)
	}
}

func TestAuditTimedSweepFiltersRangeAndPausedEquipment(t *testing.T) {
	w, p, store, _ := newTimedSwapWorld(t, nil)
	now := w.now()
	fairy := model.Item{Index: 3900, UID: "relative-fairy", ExpiresUnix: now.Add(12 * time.Hour).Unix()}
	horse := model.Item{Index: 3980, UID: "fixed-horse", ExpiresUnix: now.Add(48 * time.Hour).Unix()}
	costume := model.Item{Index: 4300, UID: "fixed-costume", ExpiresUnix: now.Add(14 * 24 * time.Hour).Unix()}
	paused := model.Item{Index: 3917, UID: "paused-fairy", ExpiresUnix: now.Add(24 * time.Hour).Unix(), PausedUnix: now.Unix()}
	p.Char.Equip[fairySlot] = fairy
	p.Char.Equip[mountSlot] = horse
	p.Char.Equip[model.CostumeSlot] = costume
	const secondFairySlot = 11
	const pausedSlot = 10
	secondFairy := model.Item{Index: 3979, UID: "relative-fairy-last", ExpiresUnix: now.Add(24 * time.Hour).Unix()}
	p.Char.Equip[secondFairySlot] = secondFairy
	p.Char.Equip[pausedSlot] = paused
	before := p.Char.Equip
	for _, elapsed := range []time.Duration{0, timedItemSweepInterval, 2 * timedItemSweepInterval} {
		w.tickTimedItems(now.Add(elapsed))
		for _, slot := range []uint16{secondFairySlot, fairySlot} {
			packet := nextPacket(t, p)
			if wire.ParseHeader(packet).Type != wire.OpSendItem || binary.LittleEndian.Uint16(packet[14:16]) != slot ||
				binary.LittleEndian.Uint16(packet[16:18]) != p.Char.Equip[slot].Index {
				t.Fatalf("sweep %s sent an unexpected item refresh", elapsed)
			}
		}
		if p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("sweep resent fixed-date or paused equipment")
		}
	}
	if store.saves != 0 || p.Char.Equip != before {
		t.Fatal("presentation sweep wrote or changed the equipment")
	}
	for _, fixed := range []model.Item{horse, costume} {
		first := model.ExpiryDisplayEffects(fixed, now)
		later := model.ExpiryDisplayEffects(fixed, now.Add(4*time.Minute))
		if first != later || first[0] != model.EffectWDay {
			t.Fatal("fixed-date wire projection changed between refreshes")
		}
	}
	if model.ExpiryDisplayEffects(fairy, now) == model.ExpiryDisplayEffects(fairy, now.Add(4*time.Minute)) {
		t.Fatal("running fairy's visible duration must change")
	}
}
