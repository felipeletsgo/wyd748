package game

import (
	"encoding/binary"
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

func TestCrowdedTeleportPublishesHatchlingBeforeDestinationScene(t *testing.T) {
	const mobs, peers, queue = 120, 16, 64
	w, p, _ := crowdedArrivalWorld(t, mobs, queue)
	w.store = &craftStore{}
	p.X, p.Y = 2000, 2000
	w.updatePlayerSpatial(p)
	originPeer, _ := networkedTestPlayer(2, "OriginPeer", 2001, 2000)
	w.players[originPeer.Session], w.playersByID[originPeer.ID] = originPeer, originPeer
	w.updatePlayerSpatial(originPeer)
	w.showPlayerPair(p, originPeer)
	for i := range peers {
		peer, _ := networkedTestPlayer(uint16(i+3), "DestinationPeer", uint16(2092+i), 2101)
		w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
		w.updatePlayerSpatial(peer)
	}
	p.Char.Equip[mountSlot] = model.Item{Index: 2330}
	p.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(p)
	hatchling := w.findCriaPet(p.ID)
	if hatchling == nil || !p.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the hatchling at the origin")
	}
	drainPackets(p)

	if !w.teleportPlayer(p, 2100, 2100) || p.Session.IsClosed() || !p.sceneIncomplete {
		t.Fatal("crowded teleport must succeed and defer excess scene creations")
	}
	if w.findCriaPet(p.ID) != hatchling || hatchling.HP != 81 || !p.hasVisible(hatchling.ID) ||
		chebyshev(p.X, p.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
		t.Fatal("the warp failed to publish the same hatchling at the destination")
	}
	if originPeer.hasVisible(p.ID) || originPeer.hasVisible(hatchling.ID) || p.hasVisible(originPeer.ID) {
		t.Fatal("the warp retained an actor in the origin view")
	}
	if p.Session.QueueFree() < sceneQueueReserve(queue) {
		t.Fatal("destination creation used the reserved control capacity")
	}
	warped, removed, created := false, false, false
	for _, packet := range readPvPTestPackets(t, p) {
		header := wire.ParseHeader(packet)
		switch header.Type {
		case wire.OpAction:
			warped = header.ID == p.ID && binary.LittleEndian.Uint16(packet[24:26]) == p.X &&
				binary.LittleEndian.Uint16(packet[26:28]) == p.Y
		case wire.OpRemoveMob:
			removed = removed || header.ID == hatchling.ID
		case wire.OpCreateMob:
			if binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
				if !warped || !removed || created || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
					binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
					t.Fatal("expected one destination hatchling snapshot after its removal and the warp")
				}
				created = true
			} else if !created {
				t.Fatal("a destination actor used the hatchling's place in the queue")
			}
		}
	}
	if !created {
		t.Fatal("hatchling was deferred")
	}
	observer := w.playersByID[3]
	warped, created = false, false
	for _, packet := range readPvPTestPackets(t, observer) {
		header := wire.ParseHeader(packet)
		if header.Type == wire.OpAction && header.ID == p.ID {
			warped = true
		}
		if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
			if !warped || created {
				t.Fatal("the destination observer must receive one hatchling after the rider warp")
			}
			created = true
		}
	}
	if !created || !observer.hasVisible(p.ID) {
		t.Fatal("the destination observer did not receive the rider and hatchling")
	}
	for range 4 {
		w.continueIncompleteScenes()
		drainPackets(p)
	}
	if p.Session.IsClosed() || p.sceneIncomplete || len(p.Visible) != mobs+peers+1 {
		t.Fatal("deferred destination actors did not complete")
	}
}

func TestTeleportSceneRetryPublishesOwnedFollowersFirst(t *testing.T) {
	const mobs, queue = 24, 64
	w, owner, destinationMobs := crowdedArrivalWorld(t, mobs, queue)
	w.store = &craftStore{}
	owner.X, owner.Y = 2000, 2000
	owner.Char.X, owner.Char.Y = owner.X, owner.Y
	w.updatePlayerSpatial(owner)
	owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8
	if !w.castSummon(owner, model.SkillDef{Index: 56, InstanceValue: 1}, 100) {
		t.Fatal("could not summon the condor")
	}
	owner.Char.Equip[mountSlot] = model.Item{Index: 2330}
	owner.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(owner)
	hatchling := w.findCriaPet(owner.ID)
	if hatchling == nil || len(w.summons) != 2 || len(owner.Visible) != 2 {
		t.Fatal("fixture must publish both followers at the origin")
	}
	drainPackets(owner)
	for owner.Session.QueueFree() > sceneQueueReserve(queue) {
		owner.Session.Send(wire.MessagePanel("pending"))
	}

	if !w.teleportPlayer(owner, 2100, 2110) || owner.Session.IsClosed() || !owner.sceneIncomplete {
		t.Fatal("the warp must commit while the scene queue is occupied")
	}
	for id, follower := range w.summons {
		if owner.hasVisible(id) || chebyshev(owner.X, owner.Y, follower.X, follower.Y) > summonFollowDistance {
			t.Fatal("followers must already be at the destination while their snapshots wait")
		}
	}

	for owner.Session.QueueFree() < sceneQueueReserve(queue)+2 {
		if _, ok := owner.Session.DequeuePacketForTest(); !ok {
			t.Fatal("could not drain the network queue")
		}
	}
	w.continueIncompleteScenes()
	if owner.Session.IsClosed() || !owner.sceneIncomplete || len(owner.Visible) != 2 ||
		w.findCriaPet(owner.ID) != hatchling || hatchling.HP != 81 {
		t.Fatal("the first two available scene slots must deliver the same followers")
	}
	warped := false
	created := make(map[uint16]bool)
	for _, packet := range readPvPTestPackets(t, owner) {
		header := wire.ParseHeader(packet)
		if header.Type == wire.OpAction && header.ID == owner.ID {
			warped = true
		}
		if header.Type != wire.OpCreateMob {
			continue
		}
		id := binary.LittleEndian.Uint16(packet[16:18])
		follower := w.summons[id]
		if follower == nil || !warped || created[id] ||
			binary.LittleEndian.Uint16(packet[12:14]) != follower.X || binary.LittleEndian.Uint16(packet[14:16]) != follower.Y {
			t.Fatal("the first creations must be distinct destination followers after the rider warp")
		}
		created[id] = true
	}
	if len(created) != 2 || owner.Session.QueueFree() != queue {
		t.Fatal("both followers must arrive at the first retry")
	}
	w.continueIncompleteScenes()
	if owner.sceneIncomplete || len(owner.Visible) != len(destinationMobs)+2 {
		t.Fatal("remaining destination actors did not complete")
	}
}

func TestGroupWarpPublishesHatchlingBeforeNewPeers(t *testing.T) {
	// Leave 30 scene slots for 16 two-packet peers, so the last peers must wait.
	const members, queue = 16, 40
	travelers := make([]*Player, 0, members)
	for i := range members {
		p, _ := networkedTestPlayer(uint16(i+1), "Traveler", uint16(1800+70*i), 2000)
		travelers = append(travelers, p)
	}
	owner := travelers[0]
	owner.Session = gameNet.NewTestSession(int64(owner.ID), queue)
	observer, _ := networkedTestPlayer(members+1, "Observer", 2100, 2101)
	w := worldWithNetworkedPlayers(append(travelers, observer)...)
	owner.Char.Equip[mountSlot] = model.Item{Index: 2330}
	owner.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(owner)
	hatchling := w.findCriaPet(owner.ID)
	if hatchling == nil || !owner.hasVisible(hatchling.ID) || observer.hasVisible(hatchling.ID) {
		t.Fatal("fixture must publish the hatchling only at the origin")
	}
	drainPackets(owner)
	for i, p := range travelers {
		p.X, p.Y = uint16(2092+i), 2100
		p.Char.X, p.Char.Y = p.X, p.Y
	}
	w.publishInstanceMemberRelocation(travelers)

	if owner.Session.IsClosed() || !owner.sceneIncomplete || !owner.hasVisible(hatchling.ID) ||
		!observer.hasVisible(hatchling.ID) || w.findCriaPet(owner.ID) != hatchling || hatchling.HP != 81 ||
		chebyshev(owner.X, owner.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
		t.Fatal("group warp must publish the same hatchling immediately and defer excess peers")
	}
	for _, viewer := range []*Player{owner, observer} {
		warpCount, hatchlingCount := 0, 0
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			if header.Type == wire.OpAction && header.ID == owner.ID {
				warpCount++
			}
			if header.Type != wire.OpCreateMob {
				continue
			}
			id := binary.LittleEndian.Uint16(packet[16:18])
			if id == hatchling.ID {
				if warpCount == 0 || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
					binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
					t.Fatal("hatchling creation must follow the rider's destination warp")
				}
				hatchlingCount++
			} else if viewer == owner && hatchlingCount == 0 {
				t.Fatal("a new peer was created before the rider's hatchling")
			}
		}
		if warpCount != 1 || hatchlingCount != 1 {
			t.Fatalf("%s received %d rider warps and %d hatchling snapshots", viewer.Char.Name, warpCount, hatchlingCount)
		}
	}
	w.continueIncompleteScenes()
	if owner.sceneIncomplete || len(owner.Visible) != members+1 {
		t.Fatal("the remaining peers did not appear on scene retry")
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
			for range 4 { // Two slots remain above the reserve. A moving player needs three.
				observer.Session.Send(wire.ActionStop(observer.ID, observer.X, observer.Y))
			}
			w := worldWithNetworkedPlayers(arrival, observer)
			w.store = &criticalTestStore{entered: make(chan criticalWrite, 1)}
			w.refreshPlayerVisibility(arrival)
			if observer.Session.IsClosed() || !observer.sceneIncomplete || observer.hasVisible(arrival.ID) ||
				observer.Session.QueuedPacketsForTest() != 4 || !arrival.hasVisible(observer.ID) {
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
				want = []uint16{wire.OpCreateMob, wire.OpSetHpMp, wire.OpAction}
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
