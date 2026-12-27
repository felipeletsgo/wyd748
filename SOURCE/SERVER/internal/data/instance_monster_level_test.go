package data

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"wydgo/internal/model"
)

// The owner set every instance monster to level 399 on 2026-12-26. Monsters
// that already had a higher level keep it.
const instanceMonsterLevel = 399

func TestInstanceMonstersReachTheOwnerLevel(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	npcs, err := LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]*model.NPCDef, len(npcs))
	for i := range npcs {
		byName[npcs[i].Name] = &npcs[i]
	}

	used := make(map[string]string)
	files, err := filepath.Glob(filepath.Join(root, "spawns", "instances", "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("instance generators: %v, %v", files, err)
	}
	for _, file := range files {
		geners, err := LoadNPCGener(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, gener := range geners {
			used[gener.Leader], used[gener.Follower] = filepath.Base(file), filepath.Base(file)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "content", "instances.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range regexp.MustCompile(`"(?:npc|controllerNPC)": "([^"]+)"`).FindAllSubmatch(raw, -1) {
		used[string(match[1])] = "instances.json"
	}

	zones, err := LoadQuestZones(filepath.Join(root, "content", "quest_zones.json"))
	if err != nil || len(zones.Zones) == 0 {
		t.Fatalf("quest zones: %d, %v", len(zones.Zones), err)
	}
	inZone := func(gener model.NPCGener) bool {
		for _, zone := range zones.Zones {
			if zone.Contains(uint16(gener.Segments[0].X), uint16(gener.Segments[0].Y)) {
				return true
			}
		}
		return false
	}
	areas, err := filepath.Glob(filepath.Join(root, "spawns", "areas", "*", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	questMonsters := 0
	var public []model.NPCGener
	for _, file := range areas {
		geners, err := LoadNPCGener(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, gener := range geners {
			if !inZone(gener) {
				public = append(public, gener)
				continue
			}
			questMonsters++
			used[gener.Leader], used[gener.Follower] = "quest zone", "quest zone"
		}
	}
	if questMonsters == 0 {
		t.Fatal("no generator starts inside a quest zone")
	}

	checked := make(map[string]bool)
	for name, source := range used {
		npc := byName[name]
		if npc == nil || !npc.IsMonster() {
			continue
		}
		checked[name] = true
		if npc.Score == nil || npc.Score.Level < instanceMonsterLevel {
			t.Errorf("%s in %s is below level %d", name, source, instanceMonsterLevel)
		}
	}
	if len(checked) < 190 {
		t.Fatalf("checked only %d instance monsters", len(checked))
	}
	// A shared template would also change an open-world monster.
	for _, gener := range public {
		for _, name := range []string{gener.Leader, gener.Follower} {
			if checked[name] {
				t.Errorf("open-world generator %d uses instance monster %s", gener.Label, name)
			}
		}
	}
	if npc := byName["Guer_Caveira"]; npc == nil || npc.Score.Level != 110 {
		t.Error("the dungeon Guer_Caveira must keep its level")
	}
}
