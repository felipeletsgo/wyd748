package game

import (
	"testing"

	"wydgo/internal/model"
)

func applyMountItemForTest(t *testing.T, action string, source uint16, mount model.Item, rng interface{ Intn(int) int }) (*World, *Player, *craftStore) {
	t.Helper()
	w, p, st := useItemWorld(model.VolatileRule{Action: "mount", MountAction: action, Consume: true})
	p.Char.Inv[0] = model.Item{Index: source, UID: "mount-consumable"}
	if mount.Index != 0 {
		p.Char.Equip[mountSlot] = mount
	}
	w.rng = rng
	w.applyMountItem(p, p.Session, &p.Char.Inv[0], 0,
		model.VolatileRule{MountAction: action, Consume: true}, 0, useItemRequest{})
	settleWrites(w)
	return w, p, st
}

func TestApplyMountItemRunsActionSpecificPersistenceAndFeedback(t *testing.T) {
	t.Run("hatch delegates to hatch accelerator", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{MountAction: "hatch"})
		w.applyMountItem(p, p.Session, &p.Char.Inv[0], 0, model.VolatileRule{MountAction: "hatch"}, 0, useItemRequest{})
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("hatch accelerator without an equipped egg changed state")
		}
	})

	t.Run("requires an equipped mount", func(t *testing.T) {
		w, p, st := applyMountItemForTest(t, "feed", 3367, model.Item{}, fixedRNG{value: 0})
		if p.Char.Inv[0].Index != 3367 || st.saves != 0 {
			t.Fatal("mount feed without an equipped mount was consumed")
		}
		_ = w
	})

	t.Run("feed success", func(t *testing.T) {
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(1_000)
		mount.SetMountFood(10)
		mount.SetMountLongev(20)
		_, p, st := applyMountItemForTest(t, "feed", 3367, mount, fixedRNG{value: 0})
		if p.Char.Inv[0].Index != 0 || p.Char.Equip[mountSlot].MountHP() != 6_000 ||
			p.Char.Equip[mountSlot].MountFood() != 12 || st.saves != 1 {
			t.Fatalf("mount feed result=%+v source=%+v saves=%d", p.Char.Equip[mountSlot], p.Char.Inv[0], st.saves)
		}
	})

	t.Run("essence publishes growth and penalty rolls", func(t *testing.T) {
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(100)
		mount.SetMountLongev(20)
		mount.SetMountLevel(20)
		_, p, st := applyMountItemForTest(t, "essence", 2390, mount,
			&mountEssenceSequenceRNG{values: []int{99, 0}})
		if p.Char.Inv[0].Index != 0 || p.Char.Equip[mountSlot].MountLevel() != 19 ||
			p.Char.Equip[mountSlot].MountHP() != model.MountEssenceHP || st.saves != 1 {
			t.Fatalf("essence result=%+v source=%+v saves=%d", p.Char.Equip[mountSlot], p.Char.Inv[0], st.saves)
		}
	})

	t.Run("longevity recovery", func(t *testing.T) {
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(10_000)
		mount.SetMountLongev(20)
		_, p, st := applyMountItemForTest(t, "longevity", 100, mount, fixedRNG{value: 0})
		if p.Char.Inv[0].Index != 0 || p.Char.Equip[mountSlot].MountLongev() != 21 || st.saves != 1 {
			t.Fatalf("longevity result=%+v source=%+v saves=%d", p.Char.Equip[mountSlot], p.Char.Inv[0], st.saves)
		}
	})

	t.Run("growth potion", func(t *testing.T) {
		mount := model.Item{Index: model.MountBabyBase + 3}
		mount.SetMountHP(1_000)
		mount.SetMountLongev(20)
		_, p, st := applyMountItemForTest(t, "growth", 3344, mount, fixedRNG{value: 0})
		if p.Char.Inv[0].Index != 0 || p.Char.Equip[mountSlot].Index == mount.Index || st.saves != 1 {
			t.Fatalf("growth result=%+v source=%+v saves=%d", p.Char.Equip[mountSlot], p.Char.Inv[0], st.saves)
		}
	})

	t.Run("unknown action is rejected", func(t *testing.T) {
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(100)
		mount.SetMountLongev(10)
		_, p, st := applyMountItemForTest(t, "unknown", 100, mount, fixedRNG{value: 0})
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("unknown mount action mutated player state")
		}
	})

	t.Run("critical path uses persistence admission", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "mount", MountAction: "feed", Consume: true})
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(1_000)
		mount.SetMountFood(10)
		mount.SetMountLongev(20)
		p.Char.Equip[mountSlot] = mount
		w.criticalWrites = newCriticalPersistenceOwner(&criticalPersistence{stopping: true})
		w.applyMountItem(p, p.Session, &p.Char.Inv[0], 0,
			model.VolatileRule{MountAction: "feed", Consume: true}, 0, useItemRequest{})
		if p.Char.Inv[0].Index != 100 || p.Char.Equip[mountSlot] != mount || st.saves != 0 {
			t.Fatal("rejected critical write applied the mount feed")
		}
	})

	t.Run("nil player is ignored", func(t *testing.T) {
		w := inlineWorld(&World{})
		w.applyMountItem(nil, nil, nil, 0, model.VolatileRule{MountAction: "feed"}, 0, useItemRequest{})
	})
}
