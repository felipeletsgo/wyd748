package data

import (
	"path/filepath"
	"testing"
)

// Each class has one shop with its complete grade C armor, for the same price.
func TestGradeCArmorShopsCoverEveryClass(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	catalog, err := LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	geners, err := LoadNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	spawned := map[string]bool{}
	for _, gener := range geners {
		if gener.Enabled {
			spawned[gener.Leader] = true
		}
	}
	class := map[string]int{"Smith__": 1, "Rapein_": 2, "Arnod_": 4, "Lainy_": 8}
	for _, npc := range npcs {
		want, ok := class[npc.Name]
		if !ok {
			continue
		}
		delete(class, npc.Name)
		if !spawned[npc.Name] || npc.Score == nil || npc.Score.Merchant != 1 {
			t.Errorf("%s: no enabled generator or not a merchant", npc.Name)
		}
		pieces := map[int]int{}
		for slot, item := range npc.Vende {
			if item.Index == 0 {
				continue
			}
			def := catalog.Items[item.Index]
			if item.Index == 4018 && slot == 8 {
				continue
			}
			effects := map[string]int{}
			for _, effect := range def.StaticEffects {
				effects[effect.Name] = effect.Value
			}
			if effects["EF_CLASS"] != want || effects["EF_ITEMLEVEL"] != 3 || def.Price != 40000 {
				t.Errorf("%s slot %d: item %d class=%d grade=%d price=%d", npc.Name, slot, item.Index,
					effects["EF_CLASS"], effects["EF_ITEMLEVEL"], def.Price)
			}
			pieces[def.Pos]++
		}
		for _, position := range []int{2, 4, 8, 16, 32} {
			if pieces[position] != 2 {
				t.Errorf("%s: %d pieces for equipment position %d, want 2", npc.Name, pieces[position], position)
			}
		}
	}
	if len(class) != 0 {
		t.Fatalf("missing shops: %v", class)
	}
}
