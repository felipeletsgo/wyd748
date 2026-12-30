package game

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"wydgo/internal/control"
	"wydgo/internal/model"
)

func mapFixtureL23(players, mobs int, reverse bool) *World {
	w := testSpatialWorld(nil)
	w.channel = 2
	key := spatialKey(2100, 2100)
	w.playerCells[key] = make(map[uint16]*Player)
	w.mobCells[key] = make(map[uint16]*Mob)
	for i := 1; i <= players; i++ {
		id := uint16(i)
		if reverse {
			id = uint16(players + 1 - i)
		}
		p := &Player{ID: id, X: 2100, Y: 2100, InWorld: true, Char: &model.Char{UID: fmt.Sprintf("id%04d", players+1-int(id))}, Account: &model.Account{Name: "Account"}}
		w.playersByID[id] = p
		w.playerCells[key][id] = p
	}
	def := &model.NPCDef{Name: "Test", Tipo: model.TipoMonstro}
	for i := 1; i <= mobs; i++ {
		id := uint16(i)
		if reverse {
			id = uint16(mobs + 1 - i)
		}
		w.mobCells[key][id] = &Mob{ID: id, X: 2100, Y: 2100, Def: def}
	}
	return w
}

func TestL23MapGroupsAndAdmission(t *testing.T) {
	w := mapFixtureL23(3, 3, false)
	w.commands = make(chan command, 4)
	w.controlPending.Store(true)
	if _, err := w.MapSnapshot(context.Background(), 2100, 2100, 16); err != control.ErrBusy {
		t.Fatal(err)
	}
	w.controlPending.Store(false)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); runStaffQueue(w, stop); settleWrites(w) }()
	defer func() { close(stop); <-done }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	spaces := []string{"", "private-alpha", "private-beta"}
	w.itemInstances = map[string]*ItemInstance{
		spaces[1]: {RuntimeID: spaces[1], MemberIDs: []uint16{2}},
		spaces[2]: {RuntimeID: spaces[2], MemberIDs: []uint16{3}},
	}
	w.playerInstance = map[uint16]string{1: spaces[2], 2: spaces[2]}
	seen := map[[3]uint16]bool{}
	for _, perm := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for i, space := range perm {
			w.mobCells[spatialKey(2100, 2100)][uint16(i+1)].InstanceID = spaces[space]
		}
		s, err := w.MapSnapshot(ctx, 2100, 2100, 16)
		if err != nil || len(s.Players) != 3 || len(s.Mobs) != 3 || s.Truncated {
			t.Fatal(err, s)
		}
		groups := [3]uint16{s.Players[2].Group, s.Players[1].Group, s.Players[0].Group}
		if groups[0] != 0 || groups[1] == 0 || groups[2] == 0 || groups[1] == groups[2] {
			t.Fatal(groups)
		}
		var got [3]uint16
		for i, m := range s.Mobs {
			got[i] = m.Group
			if m.Group != groups[perm[i]] {
				t.Fatal(perm, groups, m)
			}
		}
		seen[got] = true
		raw, err := json.Marshal(s)
		if err != nil || bytes.Contains(raw, []byte("private-")) || bytes.Count(raw, []byte("\"group\"")) != 6 {
			t.Fatal(string(raw), err)
		}
	}
	if len(seen) != 6 {
		t.Fatal(seen)
	}
}

func TestL23CellBoundary(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		w := mapFixtureL23(247, 513, reverse)
		early := spatialKey(2079, 2100)
		w.playerCells[early] = map[uint16]*Player{800: {ID: 800, X: 2079, Y: 2100, InWorld: true, Char: &model.Char{UID: "zzz"}, Account: &model.Account{}}}
		w.mobCells[early] = map[uint16]*Mob{801: {ID: 801, X: 2079, Y: 2100, Def: &model.NPCDef{}}}
		w.playersByID[247].InWorld = false
		w.mobCells[spatialKey(2100, 2100)][2].Dead = true
		for pass := 0; pass < 12; pass++ {
			s := w.mapSnapshot(2100, 2100, 32)
			if len(s.Players) != 200 || len(s.Mobs) != 400 || !s.Truncated || s.Players[199].UID != "zzz" || s.Mobs[399].ID != 801 {
				t.Fatal("earlier cell displaced")
			}
			for i, p := range s.Players[:199] {
				if p.UID != fmt.Sprintf("id%04d", i+2) {
					t.Fatal(i, p.UID)
				}
			}
			for i, m := range s.Mobs[:399] {
				want := i + 2
				if i == 0 {
					want = 1
				}
				if int(m.ID) != want {
					t.Fatal(i, m.ID)
				}
			}
		}
	}
	if mapFixtureL23(200, 400, true).mapSnapshot(2100, 2100, 32).Truncated {
		t.Fatal("exact cap")
	}
}

func BenchmarkL23Map(b *testing.B) {
	for _, n := range []int{12, 220} {
		w := mapFixtureL23(n, 2*n, false)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s := w.mapSnapshot(2100, 2100, 32)
				settleWrites(w)
				if len(s.Players) != min(n, control.MaxMapPlayers) {
					b.Fatal(s.Truncated)
				}
			}
		})
	}
}
