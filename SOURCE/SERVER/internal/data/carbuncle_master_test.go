package data

import (
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestCarbMastersUseBuffNPCProfile(t *testing.T) {
	npcs, err := LoadNPCs(filepath.Join("..", "..", "data", "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]model.NPCDef, len(npcs))
	for _, npc := range npcs {
		byName[npc.Name] = npc
	}
	for index := 1; index <= 6; index++ {
		name := "Carb_Mstr" + string(rune('0'+index))
		npc, exists := byName[name]
		if !exists {
			t.Fatalf("template %s ausente", name)
		}
		if npc.VisibleName() != "Carbunkle" || npc.InteractionName() != name {
			t.Errorf("%s: label=%q interaction=%q", name, npc.VisibleName(), npc.InteractionName())
		}
		if npc.Tipo != model.TipoNPC || npc.Score == nil || npc.Score.Merchant != 43 ||
			npc.Score.Level < 23 || npc.Score.Level > 26 {
			t.Errorf("perfil de buff invalido em %s: tipo=%q score=%+v", name, npc.Tipo, npc.Score)
		}
	}
}

func TestCarbMasterNearKibita(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	groups, err := LoadChannelNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	const x, y = 2130, 2102
	count := 0
	for _, g := range groups {
		start, dest := g.Segments[0], g.Segments[model.MaxGenerSegments-1]
		if !g.Enabled || start.X != x || start.Y != y {
			continue
		}
		count++
		if g.Leader != "Carb_Mstr5" || g.MaxNumMob != 1 || g.MinGroup != 0 || g.MaxGroup != 0 ||
			g.RouteType != 0 || start.Range != 0 || dest.X != x || dest.Y != y || dest.Range != 0 {
			t.Errorf("expected one stationary buff NPC at (%d, %d), got %+v", x, y, g)
		}
	}
	if count != 1 {
		t.Fatalf("got %d active groups at (%d, %d), want 1", count, x, y)
	}
	terrain, err := LoadTerrain(filepath.Join(root, "world/maps/HeightMap.dat"), filepath.Join(root, "world/maps/AttributeMap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !terrain.Walkable(x, y) {
		t.Fatalf("Carbunkle spawn (%d, %d) is blocked", x, y)
	}
}

func TestInactiveNPCDefinitionsAndGeneratorsAreRemoved(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	removed := map[string]bool{"Arch": true, "Compounder": true, "Carbunkle_Anct": true}
	for name := range removed {
		if _, err := os.Stat(filepath.Join(root, "npcs", name+".json")); !os.IsNotExist(err) {
			t.Fatalf("inactive NPC definition %s remains: %v", name, err)
		}
	}
	geners, err := LoadChannelNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, gener := range geners {
		if removed[gener.Leader] || removed[gener.Follower] {
			t.Fatalf("inactive NPC generator remains: %+v", gener)
		}
	}
}
