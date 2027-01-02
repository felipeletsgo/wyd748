package game

import (
	"encoding/binary"
	"slices"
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
	claimPlayers(w)
	w.players[p.Session], w.playersByID[p.ID] = p, p
	claimPlayers(w)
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
	claimPlayers(w)
	w.updatePlayerSpatial(originPeer)
	w.showPlayerPair(p, originPeer)
	for i := range peers {
		peer, _ := networkedTestPlayer(uint16(i+3), "DestinationPeer", uint16(2092+i), 2101)
		w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
		claimPlayers(w)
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

	if !teleportNow(w, p, 2100, 2100) || p.Session.IsClosed() || !p.sceneIncomplete {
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

	if !teleportNow(w, owner, 2100, 2110) || owner.Session.IsClosed() || !owner.sceneIncomplete {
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

func TestGroupWarpOrdersMixedObserverQueues(t *testing.T) {
	first, _ := networkedTestPlayer(1, "First", 2098, 2100)
	second, _ := networkedTestPlayer(2, "Second", 2070, 2100)
	third, _ := networkedTestPlayer(3, "Third", 1850, 2100)
	last, _ := networkedTestPlayer(4, "Last", 1750, 2100)
	retained, _ := networkedTestPlayer(5, "Retained", 2100, 2101)
	fresh, _ := networkedTestPlayer(6, "Fresh", 2101+viewHalfX, 2100)
	fresh.Session = gameNet.NewTestSession(int64(fresh.ID), 12)
	travelers := []*Player{first, second, third, last}
	w := worldWithNetworkedPlayers(first, second, third, last, retained, fresh)
	w.showPlayerTo(retained, first)
	w.showPlayerPair(first, second)
	oldMob := &Mob{ID: 1100, X: 2095 - viewHalfX, Y: 2100, HP: 100, Def: testNPCDef(model.Score{MaxHP: 100})}
	w.registerMobSpatial(oldMob)
	w.showMob(second, oldMob)
	if !retained.hasVisible(first.ID) || !second.hasVisible(first.ID) || !second.hasVisible(oldMob.ID) || len(fresh.Visible) != 0 {
		t.Fatal("fixture must start with a retained actor, a stale mob, and a fresh observer")
	}
	for _, player := range []*Player{first, second, retained} {
		drainPackets(player)
	}
	fresh.Session.Send(wire.MessagePanel("queued before group warp"))
	for i, player := range travelers {
		player.X = uint16(2101 + i)
		player.Char.X = player.X
	}
	w.publishInstanceMemberRelocation(travelers)

	type frame struct{ opcode, actor uint16 }
	read := func(p *Player) []frame {
		t.Helper()
		var frames []frame
		for _, packet := range readPvPTestPackets(t, p) {
			h := wire.ParseHeader(packet)
			switch h.Type {
			case wire.OpCreateMob:
				h.ID = binary.LittleEndian.Uint16(packet[16:18])
			case wire.OpAction, wire.OpSetHpMp, wire.OpRemoveMob:
			default:
				continue
			}
			if h.ID <= last.ID || h.ID == oldMob.ID {
				frames = append(frames, frame{h.Type, h.ID})
			}
		}
		return frames
	}
	arrival := func(id uint16) []frame {
		return []frame{{wire.OpCreateMob, id}, {wire.OpSetHpMp, id}, {wire.OpAction, id}}
	}
	retainedWant := []frame{{wire.OpAction, first.ID}}
	for _, player := range travelers[1:] {
		retainedWant = append(retainedWant, arrival(player.ID)...)
	}
	freshWant := []frame{}
	for _, player := range travelers[:3] {
		freshWant = append(freshWant, arrival(player.ID)...)
	}
	if got := read(retained); !slices.Equal(got, retainedWant) {
		t.Errorf("retained observer frames = %v, want %v", got, retainedWant)
	}
	if got := read(fresh); !slices.Equal(got, freshWant) || fresh.Session.IsClosed() || !fresh.sceneIncomplete || fresh.hasVisible(last.ID) {
		t.Errorf("fresh observer frames = %v, want %v with the last snapshot deferred", got, freshWant)
	}
	secondFrames := read(second)
	retirement := slices.Index(secondFrames, frame{wire.OpRemoveMob, oldMob.ID})
	firstWarp := slices.Index(secondFrames, frame{wire.OpAction, first.ID})
	if retirement < 0 || firstWarp <= retirement {
		t.Errorf("co-arrival must retire its stale mob before seeing the first warp: %v", secondFrames)
	}
	w.continueIncompleteScenes()
	if got := read(fresh); !slices.Equal(got, arrival(last.ID)[:2]) || fresh.sceneIncomplete || !fresh.hasVisible(last.ID) {
		t.Errorf("scene retry must create the deferred traveler without replaying any warp: %v", got)
	}
}

func TestPrivateGroupFollowersRecoverAcrossPartialSceneRetries(t *testing.T) {
	for _, leavesBeforeFollower := range []bool{false, true} {
		name := "confirmed-swap"
		if leavesBeforeFollower {
			name = "room-change"
		}
		t.Run(name, func(t *testing.T) {
			const capacity = 12
			first, _ := networkedTestPlayer(1, "First", 2000, 2000)
			second, _ := networkedTestPlayer(2, "Second", 2070, 2070)
			public, _ := networkedTestPlayer(3, "Public", 2201, 2200)
			other, _ := networkedTestPlayer(4, "OtherRoom", 2201, 2200)
			first.Session = gameNet.NewTestSession(int64(first.ID), capacity)
			w := worldWithNetworkedPlayers(first, second, public, other)
			for _, p := range []*Player{first, second} {
				item := criticalBabyMount()
				item.UID = p.Char.Name + "-hatchling"
				p.Char.Equip[mountSlot] = item
				w.syncCriaPet(p)
				drainPackets(p)
			}
			ownPet, peerPet := w.findCriaPet(first.ID), w.findCriaPet(second.ID)
			if ownPet == nil || peerPet == nil || !first.hasVisible(ownPet.ID) || first.hasVisible(peerPet.ID) {
				t.Fatal("fixture did not start with separate public followers")
			}
			reserve := sceneQueueReserve(capacity)
			for first.Session.QueueFree() > reserve {
				first.Session.Send(wire.MessagePanel("queued before warp"))
			}
			room := privateTestInstance("first-room", first.ID)
			room.MemberIDs = append(room.MemberIDs, second.ID)
			otherRoom := privateTestInstance("other-room", other.ID)
			w.itemInstances = map[string]*ItemInstance{room.RuntimeID: room, otherRoom.RuntimeID: otherRoom}
			w.rebuildPlayerInstanceIndex()
			for i, p := range []*Player{first, second} {
				p.X, p.Y = uint16(2200+i), 2200
				p.Char.X, p.Char.Y = p.X, p.Y
			}
			w.publishInstanceMemberRelocation([]*Player{first, second})
			if !first.sceneIncomplete || first.hasVisible(ownPet.ID) || first.hasVisible(peerPet.ID) ||
				ownPet.InstanceID != room.RuntimeID || peerPet.InstanceID != room.RuntimeID {
				t.Fatal("arrival did not stage both private followers behind the occupied queue")
			}
			open := func(slots int) {
				t.Helper()
				for first.Session.QueueFree() < reserve+slots {
					pkt, ok := first.Session.DequeuePacketForTest()
					if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel {
						t.Fatal("could not open room without consuming group frames")
					}
				}
			}
			open(1)
			w.continueIncompleteScenes()
			w.continueIncompleteScenes()
			if !first.sceneIncomplete || !first.hasVisible(ownPet.ID) || first.hasVisible(second.ID) || first.hasVisible(peerPet.ID) {
				t.Fatal("one scene slot did not prioritize the observing traveler's own hatchling")
			}

			claimCriticalTestPlayers(t, w, second)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
			queue := newCriticalTestQueue(t, backend, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			replacement := criticalBabyMount()
			replacement.Index++
			replacement.UID = "replacement-hatchling"
			replacement.SetMountHP(175)
			w.items = map[uint16]model.ItemDef{replacement.Index: premiumTestDef(replacement.Index, mountSlot)}
			second.Char.Inv[4] = replacement
			w.onSwapItem(second.Session, criticalCargoSwapRequest(second, placeInv, 4, placeEquip, mountSlot))
			awaitCriticalWrite(t, backend.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if w.findCriaPet(second.ID) != peerPet || peerPet.HP != 175 || first.hasVisible(peerPet.ID) {
				t.Fatal("acknowledged swap failed to update the deferred follower in place")
			}

			open(2)
			w.continueIncompleteScenes()
			if !first.sceneIncomplete || !first.hasVisible(second.ID) || first.hasVisible(peerPet.ID) {
				t.Fatal("two slots must admit only the peer's creation and vitals")
			}
			if leavesBeforeFollower {
				room.MemberIDs = []uint16{first.ID}
				otherRoom.MemberIDs = append(otherRoom.MemberIDs, second.ID)
				w.rebuildPlayerInstanceIndex()
				w.publishInstanceMemberRelocation([]*Player{second})
			}
			open(1)
			w.continueIncompleteScenes()
			w.continueIncompleteScenes()
			if first.Session.IsClosed() || first.sceneIncomplete || !first.hasVisible(ownPet.ID) ||
				first.hasVisible(second.ID) != !leavesBeforeFollower || first.hasVisible(peerPet.ID) != !leavesBeforeFollower {
				t.Fatal("final retry did not converge on the current private scene")
			}
			if public.hasVisible(peerPet.ID) || other.hasVisible(peerPet.ID) != leavesBeforeFollower {
				t.Fatal("follower publication did not respect the destination runtime")
			}

			var order []uint16
			var removals, warps int
			for _, pkt := range readPvPTestPackets(t, first) {
				header := wire.ParseHeader(pkt)
				switch header.Type {
				case wire.OpAction:
					if header.ID == first.ID {
						warps++
					}
				case wire.OpRemoveMob:
					if header.ID == second.ID {
						removals++
					}
				case wire.OpCreateMob:
					id := binary.LittleEndian.Uint16(pkt[16:18])
					order = append(order, id)
					if id == peerPet.ID && (binary.LittleEndian.Uint16(pkt[34:36]) != criaPetFaceBase+1 ||
						binary.LittleEndian.Uint32(pkt[168:172]) != 175) {
						t.Fatal("the first peer hatchling snapshot carried obsolete equipment")
					}
				}
			}
			wantOrder := []uint16{ownPet.ID, second.ID, peerPet.ID}
			wantRemovals := 0
			if leavesBeforeFollower {
				wantOrder = wantOrder[:2]
				wantRemovals = 1
			}
			if !slices.Equal(order, wantOrder) || removals != wantRemovals || warps != 1 {
				t.Fatalf("creations %v, peer removals %d, own warps %d, want %v, %d, 1", order, removals, warps, wantOrder, wantRemovals)
			}
		})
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
				if !teleportNow(w, p, 3000, 3000) {
					t.Fatal("teleport did not finish")
				}
			case "runtime":
				w.itemInstances = map[string]*ItemInstance{"scene-room": privateTestInstance("scene-room", p.ID)}
				w.rebuildPlayerInstanceIndex()
				w.refreshPlayerVisibility(p)
			case "overlap":
				if !teleportNow(w, p, p.X+1, p.Y) {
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
			if leaves && !teleportNow(w, arrival, 3000, 3000) {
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

// The native client plays the birth sound of a spider or a worm only for
// CreateType 3. An actor that merely enters the view keeps type 0.
func TestMobAppearanceMarksOnlyANewMob(t *testing.T) {
	observer, _ := networkedTestPlayer(1, "Observer", 2100, 2100)
	observer.Session = gameNet.NewTestSession(1, 16)
	w := worldWithNetworkedPlayers(observer)
	mob := &Mob{ID: 1000, X: 2101, Y: 2101, Def: testNPCDef(model.Score{MaxHP: 100})}
	createType := func() uint16 {
		t.Helper()
		packet, ok := observer.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != wire.OpCreateMob {
			t.Fatal("expected a mob creation packet")
		}
		drainPackets(observer)
		return binary.LittleEndian.Uint16(packet[280:])
	}
	w.publishMobSpawn(mob)
	if got := createType(); got != 3 {
		t.Fatalf("a new mob sends type %d, want 3", got)
	}
	observer.hide(mob.ID)
	w.showMob(observer, mob)
	if got := createType(); got != 0 {
		t.Fatalf("a mob that enters the view sends type %d, want 0", got)
	}
}

// The client shows the entry light only for CreateType 2. A player that merely
// enters the view, and a later metadata refresh, keep type 0.
func TestPlayerEntryMarksOnlyAnEnteringPlayer(t *testing.T) {
	observer, _ := networkedTestPlayer(1, "Observer", 2100, 2100)
	subject, _ := networkedTestPlayer(2, "Subject", 2101, 2101)
	observer.Session = gameNet.NewTestSession(1, 16)
	subject.Session = gameNet.NewTestSession(2, 16)
	w := worldWithNetworkedPlayers(observer, subject)
	createType := func(p *Player) uint16 {
		t.Helper()
		defer drainPackets(p)
		for {
			packet, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(packet) {
				t.Fatal("expected a player creation packet")
			}
			if wire.ParseHeader(packet).Type == wire.OpCreateMob {
				return binary.LittleEndian.Uint16(packet[280:])
			}
		}
	}
	w.publishPlayerEntry(subject)
	if got := createType(observer); got != 2 {
		t.Fatalf("an entering player sends type %d, want 2", got)
	}
	if got := createType(subject); got != 0 {
		t.Fatalf("a player already in the world sends type %d, want 0", got)
	}
	w.syncPlayerChaos(subject)
	if got := createType(observer); got != 0 {
		t.Fatalf("a metadata refresh sends type %d, want 0", got)
	}
	observer.hide(subject.ID)
	w.refreshPlayerVisibility(subject)
	if got := createType(observer); got != 0 {
		t.Fatalf("a player that enters the view sends type %d, want 0", got)
	}
}
