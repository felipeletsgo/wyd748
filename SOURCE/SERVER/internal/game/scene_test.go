package game

import (
	"testing"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

// W3/D3: an arrival among more entities than the output queue holds must not
// overflow. Creations wait for room, the scene completes on later ticks and
// no update reaches an entity the client has not created yet.
func crowdedArrivalWorld(t *testing.T, mobs, queue int) (*World, *Player, []*Mob) {
	t.Helper()
	list := make([]*Mob, 0, mobs)
	for i := range mobs {
		list = append(list, &Mob{ID: uint16(1000 + i), X: uint16(2090 + i%20), Y: uint16(2090 + i/20),
			Def: testNPCDef(model.Score{AttackRun: 1})})
	}
	w := testSpatialWorld(list)
	p, _ := networkedTestPlayer(1, "Arrival", 2100, 2100)
	p.Session = gameNet.NewTestSession(1, queue)
	w.players[p.Session], w.playersByID[p.ID] = p, p
	return w, p, list
}

func TestCrowdedArrivalDefersCreationsInsteadOfOverflowing(t *testing.T) {
	const mobs, queue = 120, 64
	w, p, list := crowdedArrivalWorld(t, mobs, queue)
	w.refreshPlayerVisibility(p)
	if p.Session.IsClosed() || !p.sceneIncomplete || len(p.Visible) == 0 || len(p.Visible) >= mobs {
		t.Fatalf("closed=%t incomplete=%t visible=%d", p.Session.IsClosed(), p.sceneIncomplete, len(p.Visible))
	}
	if free := p.Session.QueueFree(); free < sceneQueueReserve(queue) {
		t.Fatalf("scene publication used the control reserve: free=%d", free)
	}
	var hidden *Mob
	for _, m := range list {
		if !p.hasVisible(m.ID) {
			hidden = m
			break
		}
	}
	queued := p.Session.QueuedPacketsForTest()
	w.sendToMobView(hidden, func() []byte { return wire.ActionStop(hidden.ID, hidden.X, hidden.Y) })
	if p.Session.QueuedPacketsForTest() != queued {
		t.Fatal("an update reached an entity that was not created yet")
	}
	for tick := 0; p.sceneIncomplete || tick == 0; tick++ {
		if tick > mobs {
			t.Fatal("the deferred scene never completed")
		}
		drainPackets(p) // the writer empties the queue between ticks
		w.continueIncompleteScenes()
	}
	if p.Session.IsClosed() || len(p.Visible) != mobs {
		t.Fatalf("completed scene closed=%t visible=%d of %d", p.Session.IsClosed(), len(p.Visible), mobs)
	}
}

func TestDeferredSceneDropsCreationsAfterTeleport(t *testing.T) {
	w, p, _ := crowdedArrivalWorld(t, 120, 64)
	w.refreshPlayerVisibility(p)
	if !p.sceneIncomplete {
		t.Fatal("fixture did not defer creations")
	}
	drainPackets(p)
	p.X, p.Y = 3000, 3000 // a teleport away before the scene completes
	w.continueIncompleteScenes()
	if p.sceneIncomplete || len(p.Visible) != 0 || p.Session.IsClosed() {
		t.Fatalf("teleport kept stale creations: incomplete=%t visible=%d", p.sceneIncomplete, len(p.Visible))
	}
	removals := 0
	for {
		pkt, ok := p.Session.DequeuePacketForTest()
		if !ok {
			break
		}
		if wire.Decrypt(pkt) && wire.ParseHeader(pkt).Type == wire.ParseHeader(wire.RemoveMob(1, 0)).Type {
			removals++
		}
	}
	if removals == 0 {
		t.Fatal("published entities were not removed after the teleport")
	}
}

func TestDeferredReciprocalViewRetiresOldObserver(t *testing.T) {
	for _, scenario := range []string{"teleport", "runtime", "overlap"} {
		t.Run(scenario, func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "Arrival", 2111, 2100)
			observer, _ := networkedTestPlayer(2, "Observer", p.X+viewHalfX, p.Y)
			p.Session = gameNet.NewTestSession(1, 8)
			for range 7 {
				p.Session.Send(wire.ActionStop(p.ID, p.X, p.Y))
			}
			w := worldWithNetworkedPlayers(p, observer)
			w.store = &criticalTestStore{entered: make(chan criticalWrite, 1)}
			w.refreshPlayerVisibility(p)
			if !p.sceneIncomplete || p.hasVisible(observer.ID) || !observer.hasVisible(p.ID) {
				t.Fatal("fixture did not defer only the reciprocal creation")
			}
			drainPackets(observer)
			drainPackets(p)
			switch scenario {
			case "teleport":
				if !w.teleportPlayerResolved(p, 3000, 3000, true) {
					t.Fatal("teleport did not finish")
				}
			case "runtime":
				w.itemInstances = map[string]*ItemInstance{"scene-room": privateTestInstance("scene-room", p.ID)}
				w.rebuildPlayerInstanceIndex()
				w.refreshPlayerVisibility(p)
			case "overlap":
				if !w.teleportPlayerResolved(p, p.X+1, p.Y, true) {
					t.Fatal("nearby teleport did not finish")
				}
			}
			w.continueIncompleteScenes()
			wantVisible := scenario == "overlap"
			if observer.hasVisible(p.ID) != wantVisible || p.hasVisible(observer.ID) != wantVisible {
				t.Fatal("relocation left inconsistent player visibility")
			}
			removals := 0
			for packet, ok := observer.Session.DequeuePacketForTest(); ok; packet, ok = observer.Session.DequeuePacketForTest() {
				if wire.Decrypt(packet) {
					header := wire.ParseHeader(packet)
					if header.Type == wire.OpRemoveMob && header.ID == p.ID {
						removals++
					}
				}
			}
			if wantVisible && removals != 0 || !wantVisible && removals != 1 {
				t.Fatalf("observer received %d removals", removals)
			}
		})
	}
}

func TestCongestedObserverDefersWholePlayerCreation(t *testing.T) {
	for _, leaves := range []bool{false, true} {
		name := "retry in view"
		if leaves {
			name = "subject leaves before retry"
		}
		t.Run(name, func(t *testing.T) {
			arrival, _ := networkedTestPlayer(1, "Arrival", 2100, 2100)
			arrival.MovePublished = true
			arrival.MoveAuthorityRoute = []byte{1, 2}
			arrival.MovePublishedTargetX, arrival.MovePublishedTargetY = 2102, 2100
			observer, _ := networkedTestPlayer(2, "Observer", 2100, 2101)
			observer.Session = gameNet.NewTestSession(2, 8)
			for range 5 { // Three slots remain, but a moving player needs four.
				observer.Session.Send(wire.ActionStop(observer.ID, observer.X, observer.Y))
			}
			w := worldWithNetworkedPlayers(arrival, observer)
			w.store = &criticalTestStore{entered: make(chan criticalWrite, 1)}
			w.refreshPlayerVisibility(arrival)
			if observer.Session.IsClosed() || !observer.sceneIncomplete || observer.hasVisible(arrival.ID) ||
				observer.Session.QueuedPacketsForTest() != 5 || !arrival.hasVisible(observer.ID) {
				t.Fatal("congested observer did not defer the entire creation independently")
			}
			if leaves && !w.teleportPlayerResolved(arrival, 3000, 3000, true) {
				t.Fatal("teleport did not finish")
			}
			drainPackets(observer)
			w.continueIncompleteScenes()
			if observer.Session.IsClosed() || observer.sceneIncomplete || observer.hasVisible(arrival.ID) == leaves ||
				arrival.hasVisible(observer.ID) == leaves {
				t.Fatal("scene retry kept the wrong visibility state")
			}
			var want []uint16
			if !leaves {
				want = []uint16{wire.OpCreateMob, wire.OpSetHpMp, wire.OpAction, wire.OpAction}
			}
			for _, opcode := range want {
				packet, ok := observer.Session.DequeuePacketForTest()
				if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != opcode {
					t.Fatalf("expected scene packet %#x in sequence", opcode)
				}
			}
			if observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("scene retry sent an obsolete or duplicate packet")
			}
		})
	}
}

func TestSpawnWaveDefersUnpublishedActorsAndDrops(t *testing.T) {
	observer, _ := networkedTestPlayer(1, "Observer", 2100, 2100)
	observer.Session = gameNet.NewTestSession(1, 8)
	for range 7 {
		observer.Session.Send(wire.ActionStop(observer.ID, observer.X, observer.Y))
	}
	w := worldWithNetworkedPlayers(observer)
	mob := &Mob{ID: 1000, X: 2101, Y: 2101, Def: testNPCDef(model.Score{MaxHP: 100})}
	shop := &GhostShop{ID: 2000, X: 2101, Y: 2101, Name: "Shop"}
	item := &GroundItem{ID: 10000, X: 2101, Y: 2101, Item: model.Item{Index: 500}}
	w.registerGhostShop(shop)
	w.registerGroundItem(item)
	w.publishMobSpawn(mob)
	w.publishGhostShopSpawn(shop)
	w.publishItemSpawn(item)
	if observer.Session.IsClosed() || !observer.sceneIncomplete || len(observer.Visible) != 0 ||
		observer.Session.QueuedPacketsForTest() != 7 {
		t.Fatal("spawn wave used the required-packet reserve or published deferred entities")
	}
	w.publishItemRemove(item)
	w.unregisterGroundItem(item)
	if observer.Session.QueuedPacketsForTest() != 7 {
		t.Fatal("an observer received a removal for an unpublished drop")
	}
	drainPackets(observer)
	w.continueIncompleteScenes()
	if observer.Session.IsClosed() || observer.sceneIncomplete || len(observer.Visible) != 2 ||
		!observer.hasVisible(mob.ID) || !observer.hasVisible(shop.ID) || observer.hasVisible(item.ID) {
		t.Fatal("spawn retry did not use the live scene")
	}
}
