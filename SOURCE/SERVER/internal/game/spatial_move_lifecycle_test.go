package game

import (
	"bytes"
	"testing"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestSpatial40CellUnion(t *testing.T) {
	w := testSpatialWorld(nil)
	coords := []uint16{0, 1, 15, 16, 31, 32, 33, 39, 40, 41, 47, 48, 55, 56, 57, 63, 64, 65, 65494, 65495, 65496, 65502, 65503, 65504, 65519, 65520, 65535}
	var ps []*Player
	for _, x := range coords {
		for _, y := range coords {
			p := &Player{ID: uint16(len(ps) + 1), X: x, Y: y, InWorld: true, Char: &model.Char{}}
			w.updatePlayerSpatial(p)
			ps = append(ps, p)
		}
	}
	for _, a := range coords {
		for _, b := range coords {
			seen := map[*Player]int{}
			w.visitMoveObservers(a, a, b, a, func(p *Player) { seen[p]++ })
			for _, p := range ps {
				want := 0
				if chebyshev(p.X, p.Y, a, a) <= viewHalfX || chebyshev(p.X, p.Y, b, a) <= viewHalfX {
					want = 1
				}
				if seen[p] != want {
					t.Fatalf("move %d to %d observer %d,%d got %d want %d", a, b, p.X, p.Y, seen[p], want)
				}
			}
		}
	}
	for _, p := range ps {
		p.X, p.Y = 17, 17
		w.updatePlayerSpatial(p)
		w.updatePlayerSpatial(p)
		if p.ID%2 == 0 {
			w.unregisterPlayerSpatial(p)
		}
	}
	count := 0
	w.visitMoveObservers(0, 0, 32, 32, func(p *Player) {
		count++
		if p.ID%2 == 0 {
			t.Fatal("removed observer")
		}
	})
	if count != (len(ps)+1)/2 {
		t.Fatal(count)
	}
}

func TestSpatial40MoveOrder(t *testing.T) {
	w, ps := l11Directory(3, 2)
	for i, key := range []string{"room-0", "room-1"} {
		r := w.itemInstances[key]
		r.Config = model.VolatileInstance{X: 2100, Y: 2100, AreaRadius: 20}
		r.MemberIDs = []uint16{ps[i].ID}
	}
	m := spatialCostActor(3571, 2095, 2100)
	m.InstanceID = "room-0"
	w.registerMobSpatial(m)
	for _, p := range ps {
		p.show(m.ID)
	}
	for i := 0; i < ps[0].Session.QueueCapacity(); i++ {
		ps[0].Session.SendTransition(wire.RemoveMob(4000, 0))
	}
	for x := uint16(2096); x <= 2099; x++ {
		m.X = x
		w.publishMobMove(m, x-1, m.Y, 4)
	}
	for i, p := range ps {
		frames := readPvPTestPackets(t, p)
		if i != 0 {
			if len(frames) != 1 || p.hasVisible(m.ID) {
				t.Fatal("space", i, len(frames))
			}
			continue
		}
		if len(frames) != p.Session.QueueCapacity()+4 || p.Session.IsClosed() {
			t.Fatal(len(frames))
		}
		for j, frame := range frames[len(frames)-4:] {
			x := uint16(2096 + j)
			expected := wire.MobMove(m.ID, x-1, m.Y, x, m.Y, 4)
			if !bytes.Equal(frame[4:8], expected[4:8]) || !bytes.Equal(frame[12:], expected[12:]) {
				t.Fatal("order", j)
			}
		}
	}
	m.InstanceID = ""
	ps[0].Visible = nil
	for _, p := range ps[2:] {
		p.show(m.ID)
	}
	m.X++
	w.publishMobMove(m, m.X-1, m.Y, 4)
	for _, p := range ps[2:] {
		frames := readPvPTestPackets(t, p)
		if len(frames) != 1 {
			t.Fatal("missing public observer")
		}
		clear(frames[0])
	}
}

func TestSpatial40HatchlingOwnership(t *testing.T) {
	w, ps := l11Directory(1, 0)
	owner := ps[0]
	pet := func(id uint16) *Mob {
		m := spatialCostActor(id, 2100, 2100)
		m.SummonerID = owner.ID
		m.SummonKind = summonKindMount
		m.Def.Equip.Rosto.Index = criaPetFaceBase
		w.appendMobInstance(m)
		w.registerMobSpatial(m)
		return m
	}
	first := pet(3100)
	current := pet(3101)
	w.despawnMob(first)
	current.InstanceID = "private"
	if w.findCriaPet(owner.ID) != current || w.findCriaPet(ps[1].ID) != nil {
		t.Fatal("replacement")
	}
	current.Dead = true
	if w.findCriaPet(owner.ID) != nil {
		t.Fatal("dead")
	}
	current.Dead = false
	current.SummonerID++
	if w.findCriaPet(owner.ID) != nil {
		t.Fatal("owner mismatch")
	}
	current.SummonerID--
	delete(w.summons, current.ID)
	if w.findCriaPet(owner.ID) != nil {
		t.Fatal("unregistered summon")
	}
	w.registerMobSpatial(current)
	owner.show(current.ID)
	w.removePlayerSummons(owner.ID)
	if len(w.hatchlings) != 0 || owner.hasVisible(current.ID) || len(readPvPTestPackets(t, owner)) != 1 {
		t.Fatal("participant removal")
	}
	replacement := pet(3101)
	w.unregisterMobSpatial(current)
	if w.findCriaPet(owner.ID) != replacement {
		t.Fatal("stale removal")
	}
	release, _ := holdCriticalCombatParticipant(t, w, owner)
	defer release()
	w.syncCriaPet(owner)
	if w.findCriaPet(owner.ID) != replacement || replacement.Dead {
		t.Fatal("reserved owner")
	}
}

func TestSpatial40WallLifecycle(t *testing.T) {
	for _, n := range []int{12, 23, 24, 48} {
		for _, local := range []int{0, 16, 64} {
			w := testSpatialWorld(nil)
			spatialCostWalls(w, n-1, local)
			m := spatialCostActor(3500, 2100, 2100)
			m.SummonKind = summonKindThornWall
			m.InstanceID = "private"
			w.appendMobInstance(m)
			w.registerMobSpatial(m)
			if w.thornWallAt(2100, 2100, "") || !w.thornWallAt(2100, 2100, "private") || w.thornWallAt(2101, 2101, "private") {
				t.Fatal(n, local)
			}
			m.HP = 0
			if w.thornWallAt(2100, 2100, "private") {
				t.Fatal("zero HP")
			}
			m.HP = 40
			if local == 0 {
				w.destroyPlayerSummon(m, 0)
			} else {
				m.ExpiresAt = w.now()
				w.tickSephiraObjects(m.ExpiresAt)
			}
			if !m.Dead || w.thornWallAt(2100, 2100, "private") || w.sephiraObjects[m.ID] != nil {
				t.Fatal("not removed", n, local)
			}
		}
	}
}

func TestSpatial40RuntimeAndExpiry(t *testing.T) {
	w, ps := l11Directory(1, 1)
	w.nextMobID = 3000
	p, observer := ps[0], ps[1]
	// A peer must already see the owner before it can receive a follower.
	observer.show(p.ID)
	p.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
	p.Char.Equip[mountSlot].SetMountHP(60)
	w.tickPlayerMounts(w.now())
	pet := w.findCriaPet(p.ID)
	if pet == nil || !observer.hasVisible(pet.ID) || len(readPvPTestPackets(t, observer)) != 1 {
		t.Fatal("public spawn")
	}
	r := w.itemInstances["room-0"]
	r.Config = model.VolatileInstance{X: 2100, Y: 2100, AreaRadius: 16}
	r.MemberIDs = []uint16{p.ID}
	w.tickPlayerMounts(w.now())
	if pet.InstanceID != r.RuntimeID || w.findCriaPet(p.ID) != pet || observer.hasVisible(pet.ID) || len(readPvPTestPackets(t, observer)) != 1 {
		t.Fatal("private transition")
	}
	delete(w.itemInstances, r.RuntimeID)
	w.tickPlayerMounts(w.now())
	if pet.InstanceID != "" || w.findCriaPet(p.ID) != pet || !observer.hasVisible(pet.ID) || len(readPvPTestPackets(t, observer)) != 1 {
		t.Fatal("public return")
	}
	p.Char.Equip[mountSlot].SetMountHP(0)
	w.tickPlayerMounts(w.now())
	if !pet.Dead || len(w.hatchlings) != 0 || len(w.summons) != 0 || observer.hasVisible(pet.ID) || len(readPvPTestPackets(t, observer)) != 1 {
		t.Fatal("expired follower")
	}
}

func TestSpatial40TeleportVisibility(t *testing.T) {
	old, _ := networkedTestPlayer(1, "Origin", 100, 100)
	near, _ := networkedTestPlayer(2, "New", 62000, 62000)
	deferred, _ := networkedTestPlayer(3, "Deferred", 62001, 62000)
	w := worldWithNetworkedPlayers(old, near, deferred)
	m := spatialCostActor(3300, 101, 101)
	w.registerMobSpatial(m)
	old.show(m.ID)
	deferred.sceneIncomplete = true
	m.X, m.Y = 62000, 62000
	w.publishMobMove(m, 101, 101, 3)
	if old.hasVisible(m.ID) || !near.hasVisible(m.ID) || deferred.hasVisible(m.ID) || len(readPvPTestPackets(t, old)) != 1 || len(readPvPTestPackets(t, near)) != 1 || deferred.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("teleport ownership")
	}
}
