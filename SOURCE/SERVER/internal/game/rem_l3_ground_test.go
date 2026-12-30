package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestRemL3GroundProtectionStartsOnceOnPublishAndSyncsWater(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	tPublish := t0.Add(25 * time.Second)
	tLater := tPublish.Add(15 * time.Second)
	fixedExpire := t0.Add(groundItemLifetime)

	scroll := model.Item{Index: 412, UID: "water-scroll-1"}
	w := inlineWorld(&World{
		waterGroundRewards: map[string]waterGroundReward{
			"rt-water-1": {
				WaterGroundReward: model.WaterGroundReward{
					Item:           scroll,
					X:              150,
					Y:              150,
					Expire:         fixedExpire,
					OwnerUID:       "owner-uid",
					ProtectedUntil: t0.Add(groundItemProtection),
				},
			},
		},
	})

	g := &GroundItem{
		ID:                   10020,
		Item:                 scroll,
		X:                    150,
		Y:                    150,
		Expire:               fixedExpire,
		OwnerUID:             "owner-uid",
		ProtectedUntil:       t0.Add(groundItemProtection),
		waterRewardRuntime:   "rt-water-1",
		deferProtectionStart: true,
	}

	w.startGroundProtectionOnPublish(g, tPublish)
	wantProtected := tPublish.Add(groundItemProtection)
	if !g.ProtectedUntil.Equal(wantProtected) {
		t.Fatalf("ProtectedUntil = %v, want %v", g.ProtectedUntil, wantProtected)
	}
	if !g.Expire.Equal(fixedExpire) {
		t.Fatalf("Expire changed to %v, want %v", g.Expire, fixedExpire)
	}
	if !w.waterGroundRewards["rt-water-1"].ProtectedUntil.Equal(wantProtected) {
		t.Fatalf("persisted Water ProtectedUntil = %v, want %v", w.waterGroundRewards["rt-water-1"].ProtectedUntil, wantProtected)
	}

	w.startGroundProtectionOnPublish(g, tLater)
	if !g.ProtectedUntil.Equal(wantProtected) {
		t.Fatalf("ProtectedUntil extended on second publish to %v, want %v", g.ProtectedUntil, wantProtected)
	}
}

func TestRemL3GroundCloseInstanceNoDoubleOccupancy(t *testing.T) {
	now := time.Now()
	w := inlineWorld(&World{
		groundItems: make(map[uint16]*GroundItem),
		itemInstances: map[string]*ItemInstance{
			"rt-free":     {},
			"rt-reserved": {},
			"rt-blocked":  {},
			"rt-water":    {},
		},
		waterGroundRewards: make(map[string]waterGroundReward),
	})

	freeItem := &GroundItem{
		ID:             10101,
		Item:           model.Item{Index: 412, UID: "free-1"},
		X:              200,
		Y:              200,
		InstanceID:     "rt-free",
		OwnerUID:       "owner-1",
		ProtectedUntil: now.Add(40 * time.Second),
		Expire:         now.Add(90 * time.Second),
	}
	w.registerGroundItem(freeItem)
	w.closeItemInstance("rt-free")
	if freeItem.InstanceID != "" {
		t.Fatalf("expected free item to release publicly, got InstanceID=%q", freeItem.InstanceID)
	}
	if freeItem.X != 200 || freeItem.Y != 200 {
		t.Fatalf("expected free item to stay at (200,200), got (%d,%d)", freeItem.X, freeItem.Y)
	}

	reservedItem := &GroundItem{
		ID:           10102,
		Item:         model.Item{Index: 412, UID: "res-1"},
		X:            250,
		Y:            250,
		InstanceID:   "rt-reserved",
		criticalDrop: 9,
		Expire:       now.Add(90 * time.Second),
	}
	w.registerGroundItem(reservedItem)
	w.closeItemInstance("rt-reserved")
	if reservedItem.InstanceID != "rt-reserved" {
		t.Fatalf("expected reserved drop to remain private until settled, got InstanceID=%q", reservedItem.InstanceID)
	}

	var nextID uint16 = 10200
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			w.registerGroundItem(&GroundItem{
				ID:     nextID,
				Item:   model.Item{Index: 412, UID: "blocker"},
				X:      uint16(300 + dx),
				Y:      uint16(300 + dy),
				Expire: now.Add(2 * time.Minute),
			})
			nextID++
		}
	}
	blockedItem := &GroundItem{
		ID:         10220,
		Item:       model.Item{Index: 412, UID: "blocked-nonwater"},
		X:          300,
		Y:          300,
		InstanceID: "rt-blocked",
		Expire:     now.Add(90 * time.Second),
	}
	w.registerGroundItem(blockedItem)
	w.closeItemInstance("rt-blocked")
	if w.groundItems[blockedItem.ID] != blockedItem {
		t.Fatalf("expected blocked non-Water item not to be destructively removed")
	}
	if blockedItem.InstanceID == "" {
		t.Fatalf("expected blocked non-Water item not to occupy an already occupied public cell")
	}
	if blockedItem.X != 300 || blockedItem.Y != 300 {
		t.Fatalf("expected blocked item to preserve original placement (300,300), got (%d,%d)", blockedItem.X, blockedItem.Y)
	}

	var centerBlocker *GroundItem
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			g := &GroundItem{
				ID:     nextID,
				Item:   model.Item{Index: 412, UID: "water-blocker"},
				X:      uint16(350 + dx),
				Y:      uint16(350 + dy),
				Expire: now.Add(2 * time.Minute),
			}
			if dx == 0 && dy == 0 {
				centerBlocker = g
			}
			w.registerGroundItem(g)
			nextID++
		}
	}
	waterScroll := model.Item{Index: 412, UID: "water-blocked-scroll"}
	waterProt := now.Add(45 * time.Second)
	waterExp := now.Add(100 * time.Second)
	w.setWaterGroundReward("rt-water", waterGroundReward{
		WaterGroundReward: model.WaterGroundReward{
			Item:           waterScroll,
			X:              350,
			Y:              350,
			Expire:         waterExp,
			OwnerUID:       "owner-water",
			ProtectedUntil: waterProt,
		},
	})
	waterItem := &GroundItem{
		ID:                 10250,
		Item:               waterScroll,
		X:                  350,
		Y:                  350,
		InstanceID:         "rt-water",
		OwnerUID:           "owner-water",
		ProtectedUntil:     waterProt,
		Expire:             waterExp,
		waterRewardRuntime: "rt-water",
	}
	w.registerGroundItem(waterItem)
	w.closeItemInstance("rt-water")
	if w.groundItems[waterItem.ID] != nil {
		t.Fatalf("expected blocked Water item to unregister live object while pending")
	}
	if _, pending := w.pendingWaterGroundRewards["rt-water"]; !pending {
		t.Fatalf("expected blocked Water item to remain as one pending claim")
	}

	publicOnCenter := 0
	for _, g := range w.groundItems {
		if g != nil && g.InstanceID == "" && g.X == 350 && g.Y == 350 {
			publicOnCenter++
		}
	}
	if publicOnCenter != 1 {
		t.Fatalf("expected exactly 1 public item on (350,350), got %d", publicOnCenter)
	}

	w.unregisterGroundItem(centerBlocker)
	w.restoreWaterGroundItems(now.Add(2 * time.Second))
	if _, pending := w.pendingWaterGroundRewards["rt-water"]; pending {
		t.Fatalf("expected pending Water claim to restore once center cell freed")
	}
	var restored *GroundItem
	for _, g := range w.groundItems {
		if g != nil && g.waterRewardRuntime == "rt-water" {
			restored = g
			break
		}
	}
	if restored == nil {
		t.Fatalf("expected restored Water item on public ground")
	}
	if restored.InstanceID != "" || restored.X != 350 || restored.Y != 350 {
		t.Fatalf("expected restored Water item at public (350,350), got space=%q (%d,%d)", restored.InstanceID, restored.X, restored.Y)
	}
	if !restored.ProtectedUntil.Equal(waterProt) || !restored.Expire.Equal(waterExp) {
		t.Fatalf("expected restored Water deadlines preserved, got prot=%v exp=%v", restored.ProtectedUntil, restored.Expire)
	}
}
