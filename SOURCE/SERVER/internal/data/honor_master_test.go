package data

import (
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestHonorMasterNearKibita(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	groups, err := LoadChannelNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	const x, y = 2138, 2106
	count := 0
	for _, g := range groups {
		start, dest := g.Segments[0], g.Segments[model.MaxGenerSegments-1]
		if g.Leader != "Mestre_de_Honra" {
			if g.Enabled && start.X == x && start.Y == y {
				t.Errorf("group %+v uses the same cell", g)
			}
			continue
		}
		count++
		if !g.Enabled || g.MaxNumMob != 1 || g.MaxGroup != 0 || start.X != x || start.Y != y ||
			start.Range != 0 || dest.X != x || dest.Y != y {
			t.Errorf("expected one stationary merchant at (%d, %d), got %+v", x, y, g)
		}
	}
	if count != 1 {
		t.Fatalf("got %d groups, want 1", count)
	}
	terrain, err := LoadTerrain(filepath.Join(root, "world/maps/HeightMap.dat"), filepath.Join(root, "world/maps/AttributeMap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !terrain.Walkable(x, y) {
		t.Fatalf("spawn (%d, %d) is blocked", x, y)
	}
}
