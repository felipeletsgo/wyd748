package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type launchCatalogPolicy struct {
	Items     map[uint16]string
	Templates map[string]string
}

func loadLaunchCatalogPolicy(t *testing.T) launchCatalogPolicy {
	t.Helper()
	var policy launchCatalogPolicy
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tools", "deployment", "qa-content.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &policy); err != nil || len(policy.Items) == 0 || len(policy.Templates) == 0 {
		t.Fatalf("invalid QA policy: %v", err)
	}
	return policy
}

func TestLaunchCatalogPartition(t *testing.T) {
	root := os.Getenv("WYD_LAUNCH_DATA")
	if root == "" {
		t.Skip("requires a staged launch inventory")
	}
	policy := loadLaunchCatalogPolicy(t)
	for _, beta := range []bool{true, false} {
		dir := root
		if beta {
			dir = filepath.Join("..", "..", "data")
		}
		file := func(name string) string { return filepath.Join(dir, name) }
		npcs, err := LoadNPCs(file("npcs"))
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, npc := range npcs {
			names[npc.Name] = true
		}
		for _, name := range policy.Templates {
			if names[name] != beta {
				t.Fatalf("beta=%t template=%s", beta, name)
			}
		}
		population, err := LoadChannelNPCGener(file("spawns/NPCGener.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, gen := range population {
			for _, name := range []string{gen.Leader, gen.Follower} {
				if name != "" && !names[name] {
					t.Fatalf("unresolved spawn %q", name)
				}
			}
		}
		if beta {
			for _, path := range []string{"spawns/NPCGenerTest.txt", "spawns/NPCGenerVisualQA.txt"} {
				overlay, err := LoadNPCGener(file(path))
				if err != nil || len(overlay) == 0 {
					t.Fatalf("invalid overlay %s: %v", path, err)
				}
				for _, gen := range overlay {
					if !names[gen.Leader] || !names[gen.Follower] {
						t.Fatalf("missing beta template in %s", path)
					}
				}
			}
		}
		catalog, err := LoadCatalog(file("catalog/itemlist.csv"), file("catalog/Itemname.csv"), file("catalog/SkillData.csv"))
		if err != nil {
			t.Fatal(err)
		}
		rules, err := LoadVolatilesWithInstances(file("content/volatiles.json"), file("content/instances.json"), file("spawns/instances"), catalog.Items, catalog.Skills)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = LoadRepliction(file("content/repliction.json"), catalog.Items); err != nil {
			t.Fatal(err)
		}
		for id := range policy.Items {
			if _, ok := catalog.Items[id]; ok != beta {
				t.Fatalf("beta=%t reserved item=%d", beta, id)
			}
			if _, _, ok := rules.Rule(id); ok && !beta {
				t.Fatalf("reserved action %d", id)
			}
		}
		t.Logf("beta=%t npcs=%d public generators=%d items=%d", beta, len(names), len(population), len(catalog.Items))
	}
}
