package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRemB10ValidAdvancedCombineStacks(t *testing.T) {
	mixtures := []struct {
		artisan string
		ids     []uint16
	}{
		{"Odin", []uint16{413, 413, 413, 413, 413, 413, 413}},
		{"Odin", []uint16{4127, 4127, 5135, 413, 413, 413, 413}},
		{"Ehre", []uint16{2442, 2443, 2444}},
		{"Ehre", []uint16{697, 697, 3338}},
	}
	badEffs := [][6]byte{
		{effectAmount, 1, 0, 0, effectAmount, 1},
		{0, 0, effectAmount, 0},
	}
	for _, mix := range mixtures {
		var req combineRequest
		for i, id := range mix.ids {
			req.Items[i] = model.Item{Index: id}
			if i%2 == 1 {
				req.Items[i].Eff = [6]byte{effectAmount, 1}
			}
		}
		if !validAdvancedCombineStacks(req, mix.artisan) {
			t.Fatalf("%s mixture %v should be valid", mix.artisan, mix.ids)
		}
		stack := req
		stack.Items[1].Eff = [6]byte{0, 0, 0, 0, effectAmount, 200}
		if !validAdvancedCombineStacks(stack, mix.artisan) {
			t.Fatalf("%s mixture %v refused a stack of materials", mix.artisan, mix.ids)
		}
		for _, badEff := range badEffs {
			bad := req
			bad.Items[1].Eff = badEff
			before := bad.Items
			if validAdvancedCombineStacks(bad, mix.artisan) {
				t.Fatalf("%s mixture %v with eff %v should fail", mix.artisan, mix.ids, badEff)
			}
			if bad.Items != before {
				t.Fatalf("%s rejected request mutated items", mix.artisan)
			}
		}
	}

	var ehre combineRequest
	ehre.Items[0] = model.Item{Index: 5115}
	ehre.Items[1] = model.Item{Index: 5129}
	ehre.Items[2] = model.Item{Index: 413, Eff: [6]byte{effectAmount, 26}}
	if !validAdvancedCombineStacks(ehre, "Ehre") {
		t.Fatal("Ehre rune recipe with 26x413 should be allowed")
	}
	for _, slot := range []int{0, 1} {
		stack := ehre
		stack.Items[slot].Eff = [6]byte{effectAmount, 2}
		if !validAdvancedCombineStacks(stack, "Ehre") {
			t.Fatalf("Ehre refused a rune stack in slot %d", slot)
		}
	}
}

func TestRemB10MountCustomCapAndAdvanceStage(t *testing.T) {
	w := inlineWorld(&World{
		mounts: model.MountCatalog{Types: map[int]model.MountStats{
			model.MountType(2360): {MaxHP: 7891},
		}},
	})
	mount := model.Item{Index: 2360}
	mount.SetMountHP(7800)
	mount.SetMountFood(10)
	ok, msg := w.mountFeed(&mount, 2420)
	if !ok {
		t.Fatalf("mountFeed failed: %s", msg)
	}
	if mount.MountFood() != 12 {
		t.Fatalf("mount food = %d, want 12", mount.MountFood())
	}
	if mount.MountHP() != 7891 {
		t.Fatalf("mount HP = %d, want 7891", mount.MountHP())
	}

	hatchling := model.Item{Index: 2330}
	hatchling.SetMountLongev(58)
	hatchling.SetMountLevel(25)
	hatchling.SetMountFood(40)
	hatchling.Eff[5] = 7
	advanceMountStage(&hatchling, 20, func(n int) int { return n - 1 })
	if hatchling.Index != 2360 {
		t.Fatalf("advanced index = %d, want 2360", hatchling.Index)
	}
	if hatchling.MountLongev() != model.MountMaxLongevity {
		t.Fatalf("advanced longevity = %d, want %d", hatchling.MountLongev(), model.MountMaxLongevity)
	}
	if hatchling.Eff[2] != 0 || hatchling.MountFood() != 40 || hatchling.Eff[5] != 0 {
		t.Fatalf("unexpected advanced mount state: %+v", hatchling)
	}
}

func TestRemB10SapphirePlanExactAndReject(t *testing.T) {
	ch := &model.Char{}
	ch.Inv[0] = model.Item{Index: model.SapphirePack}
	ch.Inv[1] = model.Item{Index: model.SapphirePack}
	ch.Inv[2] = model.Item{Index: model.SapphirePack}
	ch.Inv[3] = model.Item{Index: model.SapphireItem, Eff: [6]byte{61, 7}}

	if got := sapphireCount(ch); got != 37 {
		t.Fatalf("sapphireCount = %d, want 37", got)
	}
	before := ch.Inv
	if consumeSapphires(ch, 38) {
		t.Fatal("consumeSapphires(38) should fail")
	}
	if ch.Inv != before {
		t.Fatal("consumeSapphires(38) mutated inventory")
	}
	if !consumeSapphires(ch, 37) {
		t.Fatal("consumeSapphires(37) should succeed")
	}
	if got := sapphireCount(ch); got != 0 {
		t.Fatalf("sapphireCount after 37 = %d, want 0", got)
	}
	for i, it := range ch.Inv {
		if it != (model.Item{}) {
			t.Fatalf("slot %d not empty after exact spend: %+v", i, it)
		}
	}
}

func TestRemB10SeedShopItemAmountCatalog(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	defs := catalog.Items
	cases := []struct {
		id   uint16
		def  model.ItemDef
		want int
	}{
		{411, defs[411], 10},
		{3432, defs[3432], 100},
		{3433, defs[3433], 100},
		{3434, defs[3434], 100},
		{3435, defs[3435], 100},
		{3436, defs[3436], 100},
	}
	for _, tc := range cases {
		item := model.Item{Index: tc.id}
		seedShopItemAmount(&item, tc.def)
		if amt := itemStackAmount(item); int(amt) != tc.want {
			t.Fatalf("item %d amount = %d, want %d", tc.id, amt, tc.want)
		}
	}
}
