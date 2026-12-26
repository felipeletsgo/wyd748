package data

import (
	"path/filepath"
	"slices"
	"testing"

	"wydgo/internal/model"
)

// The owner tunes the EXP of each monster. The bounds are in TestLaunchNPCExperience.
func launchBalancedFixture(npc model.NPCDef, exp uint32, items map[uint16]model.ItemDef) model.NPCDef {
	npc.ExpReward = exp
	npc.Carry = slices.Clone(npc.Carry)
	for slot, item := range npc.Carry {
		item.Index = model.LaunchCarryDropIndex(&npc, items, item.Index)
		if item.Index == 0 {
			item = model.Item{}
		}
		npc.Carry[slot] = item
	}
	return npc
}

func TestLaunchNPCExperience(t *testing.T) {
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
	if len(npcs) == 0 {
		t.Fatal("NPC catalog is empty")
	}
	for _, npc := range npcs {
		if npc.ExpReward > model.MaxNPCBaseEXPReward {
			t.Errorf("NPC %q grants %d base EXP", npc.Name, npc.ExpReward)
		}
		for slot, item := range npc.Carry {
			if next := model.LaunchCarryDropIndex(&npc, catalog.Items, item.Index); next != item.Index {
				t.Errorf("NPC %q carry slot %d uses item %d, want %d", npc.Name, slot, item.Index, next)
			}
		}
	}

	bosses, err := LoadBossCatalog(filepath.Join(root, "content", "boss"))
	if err != nil {
		t.Fatal(err)
	}
	for _, boss := range bosses.Bosses {
		if reward := boss.Stats.ExpReward; reward != nil && *reward > model.MaxNPCBaseEXPReward {
			t.Errorf("boss %q grants %d base EXP", boss.ID, *reward)
		}
	}

	for _, path := range []string{
		filepath.Join(root, "config", "server.txt"),
		filepath.Join("..", "..", "..", "..", "tools", "deployment", "vps", "server.txt"),
	} {
		config, err := LoadServerConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if config.Gameplay.EXPMinimum != 350 {
			t.Errorf("%s configures EXP floor %d, want 350", path, config.Gameplay.EXPMinimum)
		}
		if config.BossPath != "" {
			t.Errorf("%s enables the world boss catalog", path)
		}
	}
	if bosses, err := LoadBossCatalog(DefaultServerConfig().BossPath); err != nil || len(bosses.Bosses) != 0 {
		t.Fatalf("default world boss catalog: %d bosses, error %v", len(bosses.Bosses), err)
	}
}
