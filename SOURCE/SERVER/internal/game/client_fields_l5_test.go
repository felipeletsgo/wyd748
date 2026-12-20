package game

import (
	"fmt"
	"os"
	"testing"
	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestL5FieldPairs(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat("../../../CLIENT/client748/Env"); os.IsNotExist(err) {
		t.Skip("requires client inventory")
	}
	count := 0
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			paired := true
			for _, ext := range []string{"trn", "dat"} {
				info, err := os.Stat(fmt.Sprintf("../../../CLIENT/client748/Env/Field%02d%02d.%s", x, y, ext))
				if os.IsNotExist(err) {
					paired = false
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				paired = paired && info.Mode().IsRegular() && info.Size() > 0
			}
			if paired {
				count++
			}
			px, py := uint16(x*128+64), uint16(y*128+64)
			if model.ClientFieldAvailable(px, py) != paired {
				t.Fatalf("field %d,%d", x, y)
			}
			terrain.Height[int(py)*4096+int(px)] = 0
			terrain.Attribute[int(py/4)*1024+int(px/4)] = 0
			if terrain.Walkable(px, py) != paired {
				t.Fatalf("height override bypass %d,%d", px, py)
			}
		}
	}
	if count != 119 {
		t.Fatalf("review field version: %d pairs", count)
	}
}

func TestL5FieldRoutes(t *testing.T) {
	groups, err := data.LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	enabled := 0
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		enabled++
		for _, point := range group.Segments {
			if point.X != 0 && point.Y != 0 && !model.ClientFieldAvailable(point.X, point.Y) {
				t.Fatalf("route %d", group.Index)
			}
		}
	}
	if enabled == 0 {
		t.Fatal("empty population")
	}
	t.Logf("enabled groups %d of %d", enabled, len(groups))
	routes, err := data.LoadTeleports("../../data/world/teleports.ini")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range routes {
		if !model.ClientFieldAvailable(r.DestX, r.DestY) || !model.ClientFieldAvailable(r.SourceX, r.SourceY) {
			t.Fatal(r)
		}
	}
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range quests.Quests {
		if d := q.Rewards.Teleport; d != nil && !model.ClientFieldAvailable(d.X, d.Y) {
			t.Fatal(q.ID)
		}
	}
}
