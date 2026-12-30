package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestRuneTrackRetriesBlockedObjectiveSpawns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		room  int
		spawn int
	}{
		{name: "Lich", room: 0, spawn: 5662},
		{name: "Shadow", room: 4, spawn: 5858},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _, _, clock := runeTrackTestWorld(t)
			inst := enterRuneTrack(t, w, p, clock, tc.room)
			clock.Advance(31 * time.Second)
			w.tickItemInstances(clock.Now())
			if inst.State != "combat" {
				t.Fatal("fixture did not start combat")
			}
			var anchor model.GenerSegment
			for _, g := range inst.Config.Uxmal.Generators {
				if g.Label == tc.spawn {
					anchor = g.Segments[0]
					break
				}
			}
			if anchor.X == 0 || anchor.Y == 0 {
				t.Fatal("objective generator has no anchor")
			}
			original := w.terrain
			w.terrain = model.TerrainMap{Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells)}
			radius := max(4, int(anchor.Range))
			for dy := -radius; dy <= radius; dy++ {
				for dx := -radius; dx <= radius; dx++ {
					w.terrain.Height[(int(anchor.Y)+dy)*model.TerrainWidth+int(anchor.X)+dx] = model.TerrainBlockedByte
				}
			}
			killed := tc.spawn
			if tc.room == 4 {
				killed = inst.RuneTrack.HiddenGenerator
			}
			w.rng = fixedRNG{value: 1} // Force the unsuccessful Lich roll.
			finishRuneMob(t, w, inst, p, killed, clock.Now())
			if w.runeGeneratorCount(inst, tc.spawn) != 0 || inst.RuneTrack.Parties[0].Destination != [2]uint16{} {
				t.Fatal("blocked spawn installed an objective or opened a passage")
			}
			clock.Advance(time.Second)
			w.tickItemInstances(clock.Now())
			if w.runeGeneratorCount(inst, tc.spawn) != 0 || inst.RuneTrack.Parties[0].Destination != [2]uint16{} {
				t.Fatal("blocked retry installed an objective or opened a passage")
			}
			w.terrain = original
			clock.Advance(time.Second)
			w.tickItemInstances(clock.Now())
			count := w.runeGeneratorCount(inst, tc.spawn)
			if count == 0 || tc.room == 4 && inst.RuneTrack.Parties[0].Destination != [2]uint16{3351, 1335} {
				t.Fatal("cleared terrain did not restore the objective and its passage")
			}
			clock.Advance(time.Second)
			w.tickItemInstances(clock.Now())
			settleWrites(w)
			if w.runeGeneratorCount(inst, tc.spawn) != count {
				t.Fatal("successful retry left a duplicate objective spawn pending")
			}
		})
	}
}
