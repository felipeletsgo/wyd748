package game

import (
	"testing"

	"wydgo/internal/model"
)

// BUG-126: a mob that a player can see must be awake. The approach covers each
// tile, so it also checks moves inside a cell and across cell borders.
func TestVisibleMobIsAwakeOnApproachAndDeparture(t *testing.T) {
	const mobX, mobY = 500, 500
	for _, dir := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, 1}} {
		at := func(distance int) (uint16, uint16) {
			return uint16(mobX + dir[0]*distance), uint16(mobY + dir[1]*distance)
		}
		const far = viewHalfX + 40
		p, _ := networkedTestPlayer(1, "Walker", 0, 0)
		p.X, p.Y = at(far)
		w := worldWithNetworkedPlayers(p)
		m := combatMob(1000, mobX, mobY)
		w.registerMobSpatial(m)
		w.updatePlayerSpatial(p)
		if m.Awake {
			t.Fatalf("direction %v: mob is awake %d tiles from the only player", dir, far)
		}
		path := make([]int, 0, 2*far)
		for distance := far; distance > 0; distance-- {
			path = append(path, distance)
		}
		for distance := 1; distance <= far; distance++ {
			path = append(path, distance)
		}
		for _, distance := range path {
			p.X, p.Y = at(distance)
			w.updatePlayerSpatial(p)
			if inView(p.X, p.Y, m.X, m.Y) && !m.Awake {
				t.Fatalf("direction %v: visible mob sleeps at %d tiles", dir, distance)
			}
			if awake := distance <= mobActivationRange; m.Awake != awake || (w.activeMobs[m.ID] == m) != awake {
				t.Fatalf("direction %v: awake=%t at %d tiles, want %t", dir, m.Awake, distance, awake)
			}
		}
	}
}

func TestMobPatrolsAtTheViewLimitWithoutAggro(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Observer", 500+viewHalfX, 500)
	w := worldWithNetworkedPlayers(p)
	m := combatMob(1000, 500, 500)
	m.RouteType = 2
	m.Segments[1] = model.GenerSegment{X: 500, Y: 504}
	w.registerMobSpatial(m)
	w.updatePlayerSpatial(p)

	now := w.now()
	w.tickMobCombat(now, 0, 1, true)
	w.tickMobRoutes(now, 0, 1)
	w.tickActiveMobActions(now)
	if m.X != 500 || m.Y <= 500 {
		t.Fatalf("visible mob did not patrol: position=(%d,%d)", m.X, m.Y)
	}
	if m.TargetID != 0 || !m.NextAttack.IsZero() {
		t.Fatal("wider activation extended the aggro or attack range")
	}
}
