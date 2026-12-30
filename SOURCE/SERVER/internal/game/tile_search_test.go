package game

import (
	"slices"
	"testing"

	"wydgo/internal/model"
)

func TestRingSearchVisitsRingsInOrderInsideTheMap(t *testing.T) {
	visit := func(x, y uint16, first, last int) (seen [][2]int) {
		_, _, found := ringSearch(x, y, first, last, func(nx, ny uint16) bool {
			seen = append(seen, [2]int{int(nx) - int(x), int(ny) - int(y)})
			return false
		})
		if found {
			t.Fatal("a search without an accepted tile reported success")
		}
		return seen
	}
	want := [][2]int{{0, 0}, {-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}}
	if got := visit(100, 100, 0, 1); !slices.Equal(got, want) {
		t.Fatalf("order=%v, want %v", got, want)
	}
	if got := visit(100, 100, 2, 2); len(got) != 16 || got[0] != [2]int{-2, -2} || got[5] != [2]int{-2, -1} || got[6] != [2]int{2, -1} {
		t.Fatalf("second ring=%v", got)
	}
	if got := visit(1, 1, 0, 1); !slices.Equal(got, [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}}) {
		t.Fatalf("low corner=%v", got)
	}
	if got := visit(model.TerrainWidth-1, model.TerrainHeight-1, 1, 1); len(got) != 3 {
		t.Fatalf("high corner=%v", got)
	}
	if x, y, ok := ringSearch(10, 10, 0, 3, func(x, y uint16) bool { return x == 12 && y == 9 }); !ok || x != 12 || y != 9 {
		t.Fatalf("accepted tile=(%d,%d) %t", x, y, ok)
	}
}

func TestCellScansMatchAFullScan(t *testing.T) {
	cells := map[uint32]map[uint16]*Mob{}
	var mobs []*Mob
	for i := range 400 {
		m := &Mob{ID: uint16(i + 1), X: uint16(i * 37 % 200), Y: uint16(i * 53 % 200)}
		key := spatialKey(m.X, m.Y)
		if cells[key] == nil {
			cells[key] = map[uint16]*Mob{}
		}
		cells[key][m.ID] = m
		mobs = append(mobs, m)
	}
	for _, center := range [][2]uint16{{0, 0}, {5, 90}, {100, 100}, {199, 3}} {
		for _, radius := range []int{0, 15, 16, 33, 60} {
			got, want := map[uint16]bool{}, map[uint16]bool{}
			for cell := range cellsNear(cells, center[0], center[1], radius) {
				for _, m := range cell {
					if chebyshev(center[0], center[1], m.X, m.Y) <= radius {
						if got[m.ID] {
							t.Fatalf("mob %d was visited twice", m.ID)
						}
						got[m.ID] = true
					}
				}
			}
			for _, m := range mobs {
				if chebyshev(center[0], center[1], m.X, m.Y) <= radius {
					want[m.ID] = true
				}
			}
			if len(got) != len(want) {
				t.Fatalf("center=%v radius=%d found %d mobs, want %d", center, radius, len(got), len(want))
			}
		}
	}
}
