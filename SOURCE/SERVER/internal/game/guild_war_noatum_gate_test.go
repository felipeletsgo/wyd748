package game

import (
	"path/filepath"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

// noatumGateWorld starts an assault on the shipped map with the shipped gates.
func noatumGateWorld(t *testing.T) (*World, *Player, *fakeClock) {
	t.Helper()
	w, _, attacker, _, clock := scheduledWarWorld(t, "2026-11-29 20:00")
	root := filepath.Join("..", "..", "data")
	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if w.initItems, err = data.LoadInitItems(filepath.Join(root, "world", "init_items.csv"), catalog.Items); err != nil {
		t.Fatal(err)
	}
	if w.terrain, err = data.LoadTerrain(filepath.Join(root, "world", "maps", "HeightMap.dat"),
		filepath.Join(root, "world", "maps", "AttributeMap.dat")); err != nil {
		t.Fatal(err)
	}
	w.items = catalog.Items
	w.groundItems = make(map[uint16]*GroundItem)
	if err := w.spawnInitItems(); err != nil {
		t.Fatal(err)
	}
	w.warConfig.CastleHour = 20
	w.npcRoles.NoatumTowers = []warNPCSpawn{
		{"ConfiguredTower", 1051, 1690}, {"ConfiguredTower", 1046, 1690},
		{"ConfiguredTower", 1124, 1708}, {"ConfiguredTower", 1106, 1718},
	}
	w.npcRoles.NoatumGate = "ConfiguredBreach"
	w.npcs = append(w.npcs,
		model.NPCDef{Name: "ConfiguredTower", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 300}},
		model.NPCDef{Name: "ConfiguredBreach", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 150}})
	w.guilds.Wars.Castle.Owner = 2
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	return w, attacker, clock
}

func startNoatumAssault(t *testing.T, w *World, clock *fakeClock) {
	t.Helper()
	for _, d := range []time.Duration{0, 5 * time.Minute, time.Minute} {
		clock.Advance(d)
		if err := settled(w, w.tickNoatum(clock.Now())); err != nil {
			t.Fatal(err)
		}
	}
}

// A closed gate raises its cells to height 16. The client and the server both
// reject an attack across a height step of 8, so the actor must stand outside.
func TestNoatumGateActorsAreAttackableFromOutside(t *testing.T) {
	w, _, clock := noatumGateWorld(t)
	startNoatumAssault(t, w, clock)
	for i, pos := range noatumGates[:3] {
		m := w.noatumActors[4+i]
		if m == nil || w.noatumGateAt(pos).State != gateClosed {
			t.Fatalf("gate %d is not closed with an actor", i)
		}
		for _, dx := range []uint16{3, 5} {
			if !w.combatLineOfSight(pos[0]+dx, pos[1], m.X, m.Y) {
				t.Errorf("gate %d actor at (%d,%d) is out of sight from %d cells outside", i, m.X, m.Y, dx)
			}
		}
		if w.combatLineOfSight(pos[0]-3, pos[1], pos[0]+3, pos[1]) {
			t.Errorf("gate %d does not close the passage", i)
		}
	}
}

func TestNoatumGateActorAppearsBesideAPlayer(t *testing.T) {
	w, attacker, clock := noatumGateWorld(t)
	attacker.InWorld = true
	attacker.X, attacker.Y = noatumGates[0][0]+1, noatumGates[0][1]
	w.updatePlayerSpatial(attacker)
	startNoatumAssault(t, w, clock)
	attacker.X, attacker.Y = noatumGates[0][0]+1, noatumGates[0][1]
	w.updatePlayerSpatial(attacker)
	m := w.noatumActors[4]
	if m != nil {
		w.killMobWithoutPlayer(m)
		w.noatumActors[4] = nil
		w.syncNoatumActors(clock.Now())
		m = w.noatumActors[4]
	}
	if m == nil || m.X == attacker.X && m.Y == attacker.Y ||
		!w.combatLineOfSight(noatumGates[0][0]+4, noatumGates[0][1], m.X, m.Y) {
		t.Fatalf("a player on the usual cell blocked the gate actor: %+v", m)
	}
}

func TestNoatumActorsNeverMove(t *testing.T) {
	w, attacker, clock := noatumGateWorld(t)
	startNoatumAssault(t, w, clock)
	attacker.X, attacker.Y = noatumGates[0][0]+7, noatumGates[0][1]
	w.updatePlayerSpatial(attacker)
	for i, m := range w.noatumActors {
		x, y := m.X, m.Y
		if steps := w.moveMobToward(m, x+6, y, 1, clock.Now().Add(time.Minute)); steps != 0 || m.X != x || m.Y != y {
			t.Errorf("actor %d moved from (%d,%d) to (%d,%d)", i+1, x, y, m.X, m.Y)
		}
	}
}

// The shipped gates have three classes: a key opens some, only an event moves
// others, and attackers can break three of the four Noatum castle gates.
func TestShippedGateClasses(t *testing.T) {
	w, attacker, clock := noatumGateWorld(t)
	startNoatumAssault(t, w, clock)
	const keyed, event, castle = "key", "event", "castle"
	want := map[uint16]string{
		457: keyed, 458: keyed, 459: keyed, 461: keyed, // Armia field castle
		462: keyed, 463: keyed, 464: keyed, 468: keyed, // Orc castle
		757: keyed, 758: keyed, 759: keyed, 760: keyed, 761: keyed, // Two castle
		471: event, 472: event, // city arenas, Colosseum
		773: castle, 800: castle, // Noatum
	}
	seen := map[uint16]bool{}
	attacker.InWorld = true
	for _, gate := range w.groundItems {
		class, ok := want[gate.Item.Index]
		if !ok {
			continue
		}
		seen[gate.Item.Index] = true
		if w.keyedGate(gate) != (class == keyed) {
			t.Errorf("gate %d has the wrong key class", gate.Item.Index)
		}
		before := gate.State
		attacker.X, attacker.Y = gate.X, gate.Y
		attacker.show(gate.ID)
		w.onUpdateGroundItem(attacker.Session, updateGroundItemPacket(gate.ID, uint32(gateOpen)))
		settleWrites(w)
		if gate.State != before {
			t.Errorf("gate %d opened without a key", gate.Item.Index)
		}
		breakable := false
		for _, m := range w.noatumActors[4:] {
			breakable = breakable || m != nil && chebyshev(m.X, m.Y, gate.X, gate.Y) <= 3
		}
		if breakable != (gate.Item.Index == 773) {
			t.Errorf("gate %d at (%d,%d): breakable=%v", gate.Item.Index, gate.X, gate.Y, breakable)
		}
	}
	if len(seen) != len(want) {
		t.Fatalf("found %d of %d gate items", len(seen), len(want))
	}
	if state := w.security[attacker.Session]; state != nil && state.violations != 0 {
		t.Fatalf("gate clicks recorded %d violations", state.violations)
	}
}

// A click on a siege gate is a normal action. It must not count as an anomaly
// and disconnect the player.
func TestNoatumGateClickIsNotASecurityViolation(t *testing.T) {
	w, attacker, clock := noatumGateWorld(t)
	startNoatumAssault(t, w, clock)
	gate := w.noatumGateAt(noatumGates[0])
	attacker.InWorld = true
	attacker.X, attacker.Y = gate.X+2, gate.Y
	w.updatePlayerSpatial(attacker)
	attacker.show(gate.ID)
	for range securityViolationLimit {
		w.onUpdateGroundItem(attacker.Session, updateGroundItemPacket(gate.ID, uint32(gateOpen)))
	}
	if state := w.security[attacker.Session]; state != nil && state.violations != 0 {
		t.Fatalf("gate clicks recorded %d violations", state.violations)
	}
	if gate.State != gateClosed {
		t.Fatal("a click opened the siege gate")
	}
}
