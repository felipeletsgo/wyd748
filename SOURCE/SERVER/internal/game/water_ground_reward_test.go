package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestWaterGroundRewardRestoresWhenCarryWasFull(t *testing.T) {
	w, leader, inst, backend, clock := instanceRewardCoverageFixture(t)
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		leader.Char.Inv[slot] = model.Item{Index: 100}
	}
	if _, ok := w.grantItemInstanceReward(inst, clock.Now()); !ok {
		t.Fatal("could not complete Water with full Carry")
	}
	var original *GroundItem
	for _, item := range w.groundItems {
		if item.Item.Index == inst.Config.RewardItem {
			original = item
		}
	}
	if original == nil || original.Item.UID == "" {
		t.Fatal("grant did not allocate a ground scroll with a stable UID")
	}
	saved := backend.snapshots[len(backend.snapshots)-1]
	restarted, _, _, _, _ := instanceTestWorld()
	restarted.store = &channelSnapshotStore{state: saved}
	if err := restarted.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	if len(restarted.groundItems) != 1 {
		t.Fatalf("restored %d ground items, want one Water scroll", len(restarted.groundItems))
	}
	for _, item := range restarted.groundItems {
		if item.Item != original.Item || item.X != original.X || item.Y != original.Y ||
			item.OwnerUID != original.OwnerUID || item.InstanceID != inst.RuntimeID ||
			!item.Expire.Equal(original.Expire) || !item.ProtectedUntil.Equal(original.ProtectedUntil) {
			t.Fatalf("restored scroll differs from the grant: got %+v, original %+v", item, original)
		}
	}
	expired, _, _, _, expiryClock := instanceTestWorld()
	expired.store = &channelSnapshotStore{state: saved}
	expiryClock.Advance(groundItemLifetime)
	if err := expired.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	if len(expired.groundItems) != 0 || expired.instanceDirtyRuntimes[inst.RuntimeID] == 0 {
		t.Fatal("expired scroll reappeared or its row was not scheduled for cleanup")
	}
	blocked, _, _, _, blockedClock := instanceTestWorld()
	blocked.store = &channelSnapshotStore{state: saved}
	var center *GroundItem
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			fixture := &GroundItem{ID: uint16(100 + len(blocked.groundItems)), Permanent: true,
				X: uint16(int(original.X) + dx), Y: uint16(int(original.Y) + dy)}
			blocked.registerGroundItem(fixture)
			if dx == 0 && dy == 0 {
				center = fixture
			}
		}
	}
	if err := blocked.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	if len(blocked.groundItems) != 9 || len(blocked.pendingWaterGroundRewards) != 1 {
		t.Fatal("a blocked cell lost the pending scroll or created an overlapping object")
	}
	blocked.unregisterGroundItem(center)
	blockedClock.Advance(time.Second)
	blocked.tickGroundItems(blockedClock.Now())
	blocked.tickGroundItems(blockedClock.Now())
	if len(blocked.groundItems) != 9 || len(blocked.pendingWaterGroundRewards) != 0 {
		t.Fatal("clearing the cell did not restore exactly one scroll")
	}
}
