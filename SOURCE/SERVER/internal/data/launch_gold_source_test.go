package data

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

// Items whose use gives a fixed amount of gold by project choice. They must not
// reach players through a normal shop or drop.
var restrictedGoldItems = map[uint16]bool{481: true, 525: true}

// TestProductionContentHasNoGoldLoop reads each template that a production
// generator file spawns. A player must not buy an item and use or sell it for
// more gold than the lowest purchase price.
func TestProductionContentHasNoGoldLoop(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	file := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	catalog, err := LoadCatalog(file("catalog/itemlist.csv"), file("catalog/Itemname.csv"), file("catalog/SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := LoadVolatilesWithInstances(file("content/volatiles.json"), file("content/instances.json"),
		file("spawns/instances"), catalog.Items, catalog.Skills)
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := LoadNPCs(file("npcs"))
	if err != nil {
		t.Fatal(err)
	}
	templates := map[string]model.NPCDef{}
	for _, npc := range npcs {
		templates[npc.Name] = npc
	}

	spawned := map[string]bool{}
	err = filepath.WalkDir(file("spawns"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".txt" || entry.Name() == "index.txt" ||
			strings.HasPrefix(entry.Name(), "NPCGenerTest") || strings.HasPrefix(entry.Name(), "NPCGenerVisualQA") {
			return err
		}
		generators, err := LoadNPCGener(path)
		for _, generator := range generators {
			spawned[generator.Leader], spawned[generator.Follower] = true, true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	shops, offers, drops, boxes := 0, 0, 0, 0
	for name := range spawned {
		npc := templates[name]
		for _, item := range npc.Carry {
			if item.Index != 0 {
				drops++
			}
			if restrictedGoldItems[item.Index] {
				t.Errorf("%s drops restricted gold item %d", name, item.Index)
			}
		}
		if len(npc.Vende) != 0 {
			shops++
		}
		for _, item := range npc.Vende {
			if item.Index == 0 {
				continue
			}
			offers++
			if restrictedGoldItems[item.Index] {
				t.Errorf("%s sells restricted gold item %d", name, item.Index)
			}
			price := catalog.Items[item.Index].Price
			gold := uint32(0)
			if rule, _, ok := rules.Rule(item.Index); ok {
				gold = rule.Gold
				if rule.ValueSource == "price" {
					gold = price
				}
			}
			// The Discount skill reduces a purchase by 26 percent at most.
			if lowest := uint32(uint64(price) * 74 / 100); gold > lowest {
				t.Errorf("%s sells item %d from %d gold and its use gives %d", name, item.Index, lowest, gold)
			}
			// The Bargain skill sells a box reward for 31.5 percent at most.
			if rule, _, ok := rules.Rule(item.Index); ok {
				for _, reward := range rule.RewardItems {
					boxes++
					if best := uint64(catalog.Items[reward].Price) * 315 / 1000; best > uint64(price)*74/100 {
						t.Errorf("%s sells box %d for %d gold and its item %d sells for %d", name, item.Index, price, reward, best)
					}
				}
			}
		}
	}
	t.Logf("shops=%d offers=%d drops=%d box rewards=%d", shops, offers, drops, boxes)
	if shops < 20 || offers < 200 || drops < 1000 {
		t.Fatalf("the test read too little content: shops=%d offers=%d drops=%d", shops, offers, drops)
	}
	t.Logf("spawned templates=%d shops=%d offers=%d drops=%d", len(spawned), shops, offers, drops)
}
