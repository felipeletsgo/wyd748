package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

func loadFollowerBoundaryTerrain(t *testing.T) model.TerrainMap {
	t.Helper()
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	return terrain
}

func TestBlockedHatchlingPublishesAcknowledgedEquipmentOnRetry(t *testing.T) {
	for _, action := range []string{"swap", "feed"} {
		t.Run(action, func(t *testing.T) {
			owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
			observer, _ := networkedTestPlayer(2, "Observer", 2100, 2096)
			w := worldWithNetworkedPlayers(owner, observer)
			claimCriticalTestPlayers(t, w, owner)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			queue := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			seedCriticalEquipment(w, owner)

			original := criticalBabyMount()
			original.UID = "original-hatchling"
			owner.Char.Equip[mountSlot] = original
			w.showPlayerPair(owner, observer)
			w.syncCriaPet(owner)
			pet := w.findCriaPet(owner.ID)
			if pet == nil || !observer.hasVisible(pet.ID) {
				t.Fatal("initial hatchling was not visible to its observer")
			}
			blocker := &Player{}
			w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
			for x := owner.X - summonFollowDistance; x <= owner.X+summonFollowDistance; x++ {
				for y := owner.Y - summonFollowDistance; y <= owner.Y+summonFollowDistance; y++ {
					w.criticalTeleportTiles[criticalTile(x, y, "")] = blocker
				}
			}
			w.relocateOwnerSummons(owner)
			if !pet.waitingForTile || observer.hasVisible(pet.ID) {
				t.Fatal("hatchling was visible after placement failed")
			}
			drainPlayerPackets(observer)

			wantFace := uint16(criaPetFaceBase)
			wantHP := uint32(5100)
			if action == "swap" {
				replacement := criticalBabyMount()
				replacement.Index++
				replacement.UID = "replacement-hatchling"
				replacement.SetMountHP(170)
				w.items[replacement.Index] = premiumTestDef(replacement.Index, mountSlot)
				owner.Char.Inv[4] = replacement
				w.onSwapItem(owner.Session, criticalCargoSwapRequest(owner, placeInv, 4, placeEquip, mountSlot))
				wantFace++
				wantHP = 170
			} else {
				owner.Char.Inv[4] = model.Item{Index: 2420, UID: "hatchling-feed"}
				if err := w.queueMountConsumable(owner, 4, model.VolatileRule{MountAction: "feed", Consume: true}, useItemRequest{}, false); err != nil {
					t.Fatal(err)
				}
			}
			awaitCriticalWrite(t, backend.entered)
			release()
			awaitReadyCriticalResults(t, queue, 1)
			if owner.Char.Equip[mountSlot] != original || pet.HP != uint32(original.MountHP()) ||
				pet.Def.Equip.Rosto.Index != criaPetFaceBase || observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("completed store write changed the item or follower before world acknowledgement")
			}
			w.processCriticalCompletions(1)
			if uint32(owner.Char.Equip[mountSlot].MountHP()) != wantHP || !pet.waitingForTile || observer.hasVisible(pet.ID) {
				t.Fatal("world did not apply the item update while the follower stayed hidden")
			}
			drainPlayerPackets(observer)

			delete(w.criticalTeleportTiles, criticalTile(owner.X+1, owner.Y, ""))
			w.tickSummonCombat(w.now())
			if w.findCriaPet(owner.ID) != pet || pet.waitingForTile || !observer.hasVisible(pet.ID) {
				t.Fatal("placement retry did not restore the original actor")
			}
			assertHatchlingCreation(t, observer, pet.ID, wantFace, wantHP)
		})
	}
}

func assertHatchlingCreation(t *testing.T, observer *Player, actorID, wantFace uint16, wantHP uint32) {
	t.Helper()
	creates := 0
	for packet, ok := observer.Session.DequeuePacketForTest(); ok; packet, ok = observer.Session.DequeuePacketForTest() {
		if !wire.Decrypt(packet) {
			t.Fatal("cannot decode observer packet")
		}
		if wire.ParseHeader(packet).Type != wire.OpCreateMob || binary.LittleEndian.Uint16(packet[16:18]) != actorID {
			continue
		}
		creates++
		face := binary.LittleEndian.Uint16(packet[34:36])
		maxHP := binary.LittleEndian.Uint32(packet[160:164])
		currentHP := binary.LittleEndian.Uint32(packet[168:172])
		if face != wantFace || maxHP != wantHP || currentHP != wantHP {
			t.Fatalf("published face %d and HP %d/%d, want face %d and HP %d/%d", face, currentHP, maxHP, wantFace, wantHP, wantHP)
		}
	}
	if creates != 1 {
		t.Fatalf("got %d creation packets for hatchling %d, want one", creates, actorID)
	}
}

func TestAcknowledgedHatchlingSwapsAcrossInstalledCatalog(t *testing.T) {
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	var hatchlings []uint16
	for index := uint16(model.MountBabyBase); model.IsMountBaby(index); index++ {
		if _, exists := catalog.Items[index]; exists {
			hatchlings = append(hatchlings, index)
		}
	}
	if len(hatchlings) == 0 {
		t.Fatal("installed catalog has no hatchlings")
	}
	owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
	observer, _ := networkedTestPlayer(2, "ArrivingObserver", 2100, 2096)
	owner.Char.Score.Level = 399
	applyScore(owner.Char)
	w := worldWithNetworkedPlayers(owner, observer)
	w.items = catalog.Items
	claimCriticalTestPlayers(t, w, owner)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
	queue := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	left, right := criticalBabyMount(), criticalBabyMount()
	left.UID, right.UID = "equipped-hatchling", "carried-hatchling"
	right.SetMountHP(170)

	for i, first := range hatchlings {
		for j, second := range hatchlings {
			left.Index, right.Index = first, second
			owner.Char.Equip[mountSlot], owner.Char.Inv[4] = left, right
			observer.InWorld = false
			clear(observer.Visible)
			w.syncCriaPet(owner)
			pet := w.findCriaPet(owner.ID)
			if pet == nil {
				t.Fatalf("%d -> %d: missing original hatchling", first, second)
			}
			drainPlayerPackets(owner)
			request := criticalCargoSwapRequest(owner, placeInv, 4, placeEquip, mountSlot)
			if j < i {
				request = criticalCargoSwapRequest(owner, placeEquip, mountSlot, placeInv, 4)
			}
			w.onSwapItem(owner.Session, request)
			if !w.criticalPlayerReserved(owner) {
				t.Fatalf("%d -> %d: swap was not admitted", first, second)
			}
			awaitCriticalWrite(t, backend.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			wantFace := uint16(criaPetFaceBase + model.MountType(second))
			wantHP := uint32(right.MountHP())
			if owner.Char.Equip[mountSlot].UID != right.UID || owner.Char.Inv[4].UID != left.UID ||
				w.findCriaPet(owner.ID) != pet || pet.HP != wantHP || pet.Def.Equip.Rosto.Index != wantFace {
				t.Fatalf("%d -> %d: equipment or actor changed incorrectly", first, second)
			}
			observer.InWorld = true
			w.refreshScenePeers(observer)
			w.refreshSceneMobsAndShops(observer)
			if !observer.hasVisible(pet.ID) {
				t.Fatalf("%d -> %d: arriving observer did not see follower", first, second)
			}
			assertHatchlingCreation(t, observer, pet.ID, wantFace, wantHP)
		}
	}
	t.Logf("verified %d ordered catalog pairs", len(hatchlings)*len(hatchlings))
}

func TestVisibleHatchlingPublicationAfterEquipmentSettlement(t *testing.T) {
	for _, scenario := range []string{"feed", "feed-at-cap", "rejected-swap", "unknown-swap"} {
		t.Run(scenario, func(t *testing.T) {
			owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
			observer, _ := networkedTestPlayer(2, "Observer", 2100, 2096)
			w := worldWithNetworkedPlayers(owner, observer)
			claimCriticalTestPlayers(t, w, owner)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
			queue := newCriticalTestQueue(t, backend, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			seedCriticalEquipment(w, owner)
			original := criticalBabyMount()
			original.UID = "equipped-hatchling"
			if scenario == "feed-at-cap" {
				original.SetMountHP(model.MountMaxHP)
			}
			owner.Char.Equip[mountSlot] = original
			w.showPlayerPair(owner, observer)
			w.syncCriaPet(owner)
			pet := w.findCriaPet(owner.ID)
			if pet == nil || !observer.hasVisible(pet.ID) {
				t.Fatal("fixture did not create a visible hatchling")
			}
			drainPlayerPackets(observer)

			if scenario == "rejected-swap" || scenario == "unknown-swap" {
				backend.failure = criticalCertifiedRejection(t)
				if scenario == "unknown-swap" {
					backend.failure = errors.New("commit acknowledgement lost")
				}
				replacement := criticalBabyMount()
				replacement.Index++
				replacement.UID = "carried-hatchling"
				w.items[replacement.Index] = premiumTestDef(replacement.Index, mountSlot)
				owner.Char.Inv[4] = replacement
				w.onSwapItem(owner.Session, criticalCargoSwapRequest(owner, placeInv, 4, placeEquip, mountSlot))
			} else {
				owner.Char.Inv[4] = model.Item{Index: 2420, UID: "hatchling-feed"}
				if err := w.queueMountConsumable(owner, 4, model.VolatileRule{MountAction: "feed", Consume: true}, useItemRequest{}, false); err != nil {
					t.Fatal(err)
				}
			}
			beforeCarry := owner.Char.Inv[4]
			awaitCriticalWrite(t, backend.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)

			wantItem := original
			wantCarry := beforeCarry
			if backend.failure == nil {
				wantItem.SetMountFood(original.MountFood() + 2)
				wantItem.SetMountHP(min(original.MountHP()+5000, model.MountMaxHP))
				wantCarry = model.Item{}
			}
			wantHP := uint32(wantItem.MountHP())
			if owner.Char.Equip[mountSlot] != wantItem || owner.Char.Inv[4] != wantCarry ||
				w.findCriaPet(owner.ID) != pet || !observer.hasVisible(pet.ID) ||
				pet.Def.Equip.Rosto.Index != criaPetFaceBase || pet.HP != wantHP {
				t.Fatal("settlement changed the wrong item or actor projection")
			}
			unknown := scenario == "unknown-swap"
			if w.criticalPlayerReserved(owner) != unknown || owner.PersistencePoisoned != unknown || owner.Session.IsClosed() != unknown {
				t.Fatal("settlement did not match the expected account ownership and session state")
			}

			updates := 0
			for packet, ok := observer.Session.DequeuePacketForTest(); ok; packet, ok = observer.Session.DequeuePacketForTest() {
				if !wire.Decrypt(packet) {
					t.Fatal("cannot decode observer packet")
				}
				header := wire.ParseHeader(packet)
				if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == pet.ID {
					t.Fatal("settlement unexpectedly recreated the visible hatchling")
				}
				if header.ID != pet.ID {
					continue
				}
				if header.Type != wire.OpUpdateScore {
					t.Fatalf("unexpected hatchling packet %#x", header.Type)
				}
				updates++
				if maxHP, currentHP := binary.LittleEndian.Uint32(packet[32:36]), binary.LittleEndian.Uint32(packet[40:44]); maxHP != wantHP || currentHP != wantHP {
					t.Fatalf("observer received %d/%d HP, want %d/%d", currentHP, maxHP, wantHP, wantHP)
				}
			}
			wantUpdates := 0
			if scenario == "feed" {
				wantUpdates = 1
			}
			if updates != wantUpdates {
				t.Fatalf("observer received %d hatchling score updates, want %d", updates, wantUpdates)
			}
		})
	}
}

func TestPassiveHatchlingAcrossInstalledGuildBorders(t *testing.T) {
	terrain := loadFollowerBoundaryTerrain(t)
	type tile = [2]uint16
	for city, border := range []struct {
		name                              string
		anchor, restricted, landing, walk tile
	}{
		{"Armia", tile{2088, 2135}, tile{2088, 2136}, tile{2088, 2134}, tile{2092, 2135}},
		{"Azran", tile{2540, 1712}, tile{2540, 1711}, tile{2539, 1713}, tile{2544, 1712}},
		{"Erion", tile{2460, 1984}, tile{2460, 1983}, tile{2459, 1985}, tile{2464, 1984}},
		{"Nippleheim", tile{3632, 3122}, tile{3631, 3122}, tile{3632, 3123}, tile{3636, 3122}},
		{"Noatum", tile{1058, 1751}, tile{1058, 1752}, tile{1058, 1750}, tile{1055, 1751}},
	} {
		t.Run(border.name, func(t *testing.T) {
			x, y := border.anchor[0], border.anchor[1]
			owner, _ := networkedTestPlayer(1, "HatchlingOwner", x, y)
			observer, _ := networkedTestPlayer(2, "HatchlingObserver", x, y-5)
			w := worldWithNetworkedPlayers(owner, observer)
			clock := newFakeClock(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
			w.clock, w.terrain = clock, terrain
			w.store = &guildFlowStore{}
			setGuildCityOwner(w, city, 17)
			rx, ry := border.restricted[0], border.restricted[1]
			if !w.guildCityAreaAllowed(owner.Char, x, y) || !terrain.GuildArea(rx, ry) ||
				w.guildCityAreaAllowed(owner.Char, rx, ry) || !terrain.RouteHeightCompatible(x, y, rx, ry) ||
				!w.showPlayerTo(observer, owner) {
				t.Fatal("fixture requires a walkable guild boundary and a visible owner")
			}
			mount := &owner.Char.Equip[mountSlot]
			mount.Index = model.MountBabyBase
			mount.SetMountHP(81)
			item := *mount

			blocker := &Player{}
			w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
			for tx := x - 3; tx <= x+3; tx++ {
				for ty := y - 3; ty <= y+3; ty++ {
					if w.guildCityAreaAllowed(owner.Char, tx, ty) {
						w.criticalTeleportTiles[criticalTile(tx, ty, "")] = blocker
					}
				}
			}
			w.tickPlayerMounts(clock.Now())
			if w.findCriaPet(owner.ID) != nil || *mount != item {
				t.Fatal("crowded public terrain spawned a hatchling or changed its item")
			}
			landing := criticalTile(border.landing[0], border.landing[1], "")
			delete(w.criticalTeleportTiles, landing)
			w.tickPlayerMounts(clock.Now())
			pet := w.findCriaPet(owner.ID)
			if pet == nil || (tile{pet.X, pet.Y}) != border.landing || pet.InstanceID != "" ||
				!owner.hasVisible(pet.ID) || !observer.hasVisible(pet.ID) {
				t.Fatal("the hatchling did not spawn on the opened public tile")
			}
			if !w.mobStepBlockedFrom(pet, x, y, rx, ry) {
				t.Fatal("a hatchling step entered the neighboring guild area")
			}

			w.criticalTeleportTiles[landing] = blocker
			w.relocateOwnerSummons(owner)
			if !pet.waitingForTile || owner.hasVisible(pet.ID) || observer.hasVisible(pet.ID) {
				t.Fatal("the existing hatchling remained on-scene with no permitted landing")
			}
			delete(w.criticalTeleportTiles, landing)
			w.tickSummonCombat(clock.Now())
			if w.findCriaPet(owner.ID) != pet || pet.waitingForTile || (tile{pet.X, pet.Y}) != border.landing ||
				!owner.hasVisible(pet.ID) || !observer.hasVisible(pet.ID) || pet.HP != 81 || *mount != item {
				t.Fatal("reopening the tile lost the actor, visibility or equipped item")
			}

			clear(w.criticalTeleportTiles)
			tx, ty := border.walk[0], border.walk[1]
			route := directMovementRoute(x, y, tx, ty)
			w.beginPlayerMovement(owner, x, y, tx, ty, route, route, 0, clock.Now())
			for range route {
				clock.Advance(movementStepInterval(owner))
				w.advancePlayerMovement(owner, clock.Now())
				settleWrites(w)
			}
			if owner.X != tx || owner.Y != ty {
				t.Fatal("the owner could not complete the public route")
			}
			drainPlayerPackets(observer)
			w.tickSummonCombat(clock.Now())
			if (tile{pet.X, pet.Y}) == border.landing || chebyshev(pet.X, pet.Y, tx, ty) > summonFollowDistance ||
				!w.guildCityAreaAllowed(owner.Char, pet.X, pet.Y) || pet.InstanceID != "" ||
				!observer.hasVisible(pet.ID) || w.findCriaPet(owner.ID) != pet || *mount != item {
				t.Fatal("idle movement crossed the boundary or lost the hatchling")
			}
			assertCriticalPickupPacket(t, observer, wire.MobMove(pet.ID, border.landing[0], border.landing[1], pet.X, pet.Y, 4))
		})
	}
}

func TestChallengeHatchlingsDeferAtBothArenaWalls(t *testing.T) {
	const wallY = 4036
	west, _ := networkedTestPlayer(1, "West", 2100, 2100)
	east, _ := networkedTestPlayer(2, "East", 2101, 2100)
	origin, _ := networkedTestPlayer(3, "OriginView", 2102, 2100)
	public, _ := networkedTestPlayer(4, "ArenaPublicView", 143, wallY)
	w := worldWithNetworkedPlayers(west, east, origin, public)
	w.terrain = loadFollowerBoundaryTerrain(t)
	clock := newFakeClock(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	type side struct {
		owner                *Player
		publicX              uint16
		wall, inset, outside uint16
		pet                  *Mob
	}
	sides := []side{{owner: west, publicX: 2100, wall: 142, inset: 143, outside: 141},
		{owner: east, publicX: 2101, wall: 195, inset: 194, outside: 196}}
	for i := range sides {
		s := &sides[i]
		if !w.showPlayerTo(origin, s.owner) || !w.terrain.PvPZone(s.wall, wallY) ||
			!w.terrain.RouteHeightCompatible(s.wall, wallY, s.outside, wallY) {
			t.Fatal("fixture requires a visible owner and walkable terrain on both sides of each wall")
		}
		mount := &s.owner.Char.Equip[mountSlot]
		mount.Index = model.MountBabyBase
		mount.SetMountHP(81)
		w.syncCriaPet(s.owner)
		s.pet = w.findCriaPet(s.owner.ID)
		if s.pet == nil || !origin.hasVisible(s.pet.ID) {
			t.Fatal("public observer did not receive the hatchling before admission")
		}
	}
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	blocker := &Player{}
	for x := uint16(142); x <= 195; x++ {
		for y := uint16(4025); y <= 4065; y++ {
			if (x != 142 && x != 195) || y != wallY {
				w.criticalTeleportTiles[criticalTile(x, y, challengeSpace)] = blocker
			}
		}
	}
	if reason := w.startPlayerChallenge(&challengeDecision{target: west, inviter: east, deadline: clock.Now().Add(time.Minute)}); reason != "" {
		t.Fatal(reason)
	}
	for _, s := range sides {
		if s.owner.X != s.wall || s.owner.Y != wallY || !s.pet.waitingForTile ||
			origin.hasVisible(s.pet.ID) || public.hasVisible(s.pet.ID) || s.owner.hasVisible(s.pet.ID) {
			t.Fatal("crowded entry published a hatchling instead of holding it off-scene")
		}
		delete(w.criticalTeleportTiles, criticalTile(s.inset, wallY, challengeSpace))
	}
	w.tickSummonCombat(clock.Now())
	for _, s := range sides {
		if s.pet.waitingForTile || s.pet.X != s.inset || s.pet.Y != wallY || s.pet.HP != 81 ||
			s.pet.InstanceID != challengeSpace || !s.owner.hasVisible(s.pet.ID) || public.hasVisible(s.pet.ID) {
			t.Fatal("the hatchling did not occupy the open interior cell in its arena only")
		}
		if !w.mobStepBlockedFrom(s.pet, s.wall, wallY, s.outside, wallY) {
			t.Fatal("follower movement can cross the arena wall on walkable terrain")
		}
		delete(w.criticalTeleportTiles, criticalTile(s.wall, wallY+1, challengeSpace))
		delete(w.criticalTeleportTiles, criticalTile(s.inset, wallY+1, challengeSpace))
		route := directMovementRoute(s.wall, wallY, s.wall, wallY+1)
		w.beginPlayerMovement(s.owner, s.wall, wallY, s.wall, wallY+1, route, route, 0, clock.Now())
		clock.Advance(movementStepInterval(s.owner))
		w.advancePlayerMovement(s.owner, clock.Now())
		if s.owner.X != s.wall || s.owner.Y != wallY+1 {
			t.Fatal("owner could not walk along the arena wall")
		}
		w.criticalTeleportTiles[criticalTile(s.inset, wallY, challengeSpace)] = blocker
		w.relocateOwnerSummons(s.owner)
		if s.pet.waitingForTile || !challengeArena.contains(s.pet.X, s.pet.Y) || s.pet.HP != 81 ||
			!s.owner.hasVisible(s.pet.ID) || public.hasVisible(s.pet.ID) {
			t.Fatal("relocation after movement lost the hatchling or crossed the arena wall")
		}
	}
	setPlayerCurHP(east.Char, 0)
	clock.Advance(challengeScoreInterval)
	w.tickPlayerChallenge(clock.Now())
	if w.playerChallenge != nil {
		t.Fatal("the duel did not finish")
	}
	for _, s := range sides {
		if chebyshev(s.owner.X, s.owner.Y, s.publicX, 2100) > 3 ||
			w.positionOccupiedInGameplaySpace(s.owner.X, s.owner.Y, "", nil, s.owner, nil) ||
			w.findCriaPet(s.owner.ID) != s.pet || s.pet.InstanceID != "" || s.pet.HP != 81 ||
			!origin.hasVisible(s.pet.ID) || public.hasVisible(s.pet.ID) {
			t.Fatalf("%s returned to (%d,%d), hatchling space=%q HP=%d original=%t public views origin=%t arena=%t",
				s.owner.Char.Name, s.owner.X, s.owner.Y, s.pet.InstanceID, s.pet.HP,
				w.findCriaPet(s.owner.ID) == s.pet, origin.hasVisible(s.pet.ID), public.hasVisible(s.pet.ID))
		}
	}
}

func TestBigCubeHatchlingUsesOnlyInteriorAtRoomEdge(t *testing.T) {
	const edgeX, insideX, outsideX, y = 1362, 1361, 1363, 1447
	owner, _ := networkedTestPlayer(1, "CubeOwner", edgeX, y)
	member, _ := networkedTestPlayer(2, "CubeMember", insideX-1, y)
	public, _ := networkedTestPlayer(3, "CubePublic", insideX, y)
	w := worldWithNetworkedPlayers(owner, member, public)
	w.terrain = loadFollowerBoundaryTerrain(t)
	cfg := shippedBigCubeConfig(t)
	const runtime = "big-cube-follower-edge"
	inst := &ItemInstance{Config: cfg, RuntimeID: runtime, MemberIDs: []uint16{owner.ID, member.ID}}
	w.itemInstances = map[string]*ItemInstance{runtime: inst}
	w.rebuildPlayerInstanceIndex()
	stage := cfg.Stages[0]
	if !instanceStageContains(stage, edgeX, y) || instanceStageContains(stage, outsideX, y) ||
		!w.terrain.RouteHeightCompatible(edgeX, y, outsideX, y) || !w.showPlayerTo(member, owner) {
		t.Fatal("fixture requires a room boundary with walkable terrain beyond it")
	}
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	for x := uint16(edgeX - 3); x <= edgeX+3; x++ {
		for yy := uint16(y - 3); yy <= y+3; yy++ {
			if instanceStageContains(stage, x, yy) {
				w.criticalTeleportTiles[criticalTile(x, yy, runtime)] = owner
			}
		}
	}
	mount := &owner.Char.Equip[mountSlot]
	mount.Index = model.MountBabyBase
	mount.SetMountHP(81)
	w.syncCriaPet(owner)
	if len(w.summons) != 0 {
		t.Fatal("a full Big Cube room spawned a follower on its owner or beyond the room boundary")
	}
	delete(w.criticalTeleportTiles, criticalTile(insideX, y, runtime))
	w.syncCriaPet(owner)
	pet := w.findCriaPet(owner.ID)
	if pet == nil || pet.InstanceID != runtime || pet.X != insideX || pet.Y != y ||
		!owner.hasVisible(pet.ID) || !member.hasVisible(pet.ID) || public.hasVisible(pet.ID) {
		t.Fatal("the Big Cube follower did not appear on the opened private tile")
	}
	if !w.mobStepBlockedFrom(pet, edgeX, y, outsideX, y) {
		t.Fatal("follower movement can cross the Big Cube stage boundary")
	}
	w.syncCriaPet(owner)
	if len(w.summons) != 1 || w.findCriaPet(owner.ID) != pet || pet.HP != 81 {
		t.Fatal("reconciling the hatchling replaced or duplicated it")
	}
}

func TestBMSummonRecastRelocatesOnlyDisplacedCreature(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "BM", 2100, 2100)
	observer, _ := networkedTestPlayer(2, "Observer", 2104, 2100)
	w := worldWithNetworkedPlayers(owner, observer)
	w.terrain = loadFollowerBoundaryTerrain(t)
	w.showPlayerTo(observer, owner)
	owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8|1<<12|1<<15
	skill := model.SkillDef{Index: firstBMSummonSkill, InstanceValue: 1}
	if !w.castSummon(owner, skill, 20) || len(w.summons) != 3 {
		t.Fatal("three learned types must exist before the recast")
	}
	positions := make(map[*Mob][2]uint16)
	var displaced *Mob
	for _, m := range w.summons {
		positions[m] = [2]uint16{m.X, m.Y}
		if m.X == owner.X+1 && m.Y == owner.Y {
			displaced = m
		}
	}
	if displaced == nil {
		t.Fatal("the east cell must hold the creature that the owner will displace")
	}
	displaced.HP--
	beforeHP := displaced.HP
	beforeAffect := model.Affect{Type: 20, ExpiresAt: w.now().Add(time.Minute)}
	displaced.Affects[0] = beforeAffect
	owner.X, owner.Y, owner.Char.X, owner.Char.Y = displaced.X, displaced.Y, displaced.X, displaced.Y
	w.updatePlayerSpatial(owner)
	drainPlayerPackets(observer)
	w.castSummon(owner, skill, 20)
	if len(w.summons) != len(positions) || displaced.HP != beforeHP || displaced.Affects[0] != beforeAffect {
		t.Fatal("recast duplicated a creature or reset the displaced creature's combat state")
	}
	for m, before := range positions {
		after := [2]uint16{m.X, m.Y}
		if w.summons[m.ID] != m || (after != before) != (m == displaced) ||
			w.positionOccupiedInGameplaySpace(m.X, m.Y, "", m, nil, nil) || !observer.hasVisible(m.ID) {
			t.Fatalf("unexpected recast state for creature %d at %v", m.ID, after)
		}
	}
	packets := readPvPTestPackets(t, observer)
	if len(packets) != 2 || wire.ParseHeader(packets[0]).Type != wire.OpRemoveMob ||
		wire.ParseHeader(packets[0]).ID != displaced.ID || wire.ParseHeader(packets[1]).Type != wire.OpCreateMob ||
		binary.LittleEndian.Uint16(packets[1][16:18]) != displaced.ID {
		t.Fatal("observer did not receive exactly one replacement of the displaced creature")
	}
}

func TestBMSummonRecastRecoversOneDeferredActor(t *testing.T) {
	const capacity = 16
	owner, _ := networkedTestPlayer(1, "BM", 2100, 2100)
	observer, _ := networkedTestPlayer(2, "Observer", 2103, 2100)
	observer.Session = gameNet.NewTestSession(int64(observer.ID), capacity)
	w := worldWithNetworkedPlayers(owner, observer)
	w.showPlayerTo(observer, owner)
	owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8|1<<9
	skill := model.SkillDef{Index: firstBMSummonSkill, InstanceValue: 1}
	if !w.castSummon(owner, skill, 20) || len(w.summons) != 2 {
		t.Fatal("fixture needs both learned summons")
	}
	var displaced, retained *Mob
	for _, summon := range w.summons {
		if summon.X == owner.X+1 && summon.Y == owner.Y {
			displaced = summon
		} else {
			retained = summon
		}
	}
	if displaced == nil || retained == nil || !observer.hasVisible(displaced.ID) || !observer.hasVisible(retained.ID) {
		t.Fatal("fixture needs two visible creatures on separate cells")
	}
	oldX, oldY := displaced.X, displaced.Y
	retainedX, retainedY := retained.X, retained.Y
	displaced.HP--
	hp := displaced.HP
	affect := model.Affect{Type: 20, ExpiresAt: w.now().Add(time.Minute)}
	displaced.Affects[0] = affect
	owner.X, owner.Y, owner.Char.X, owner.Char.Y = oldX, oldY, oldX, oldY
	w.updatePlayerSpatial(owner)
	drainPackets(observer)
	for observer.Session.QueueFree() > sceneQueueReserve(capacity) {
		observer.Session.Send(wire.MessagePanel("queued before recast"))
	}
	w.castSummon(owner, skill, 20)
	if !observer.sceneIncomplete || observer.hasVisible(displaced.ID) || !observer.hasVisible(retained.ID) ||
		(displaced.X == oldX && displaced.Y == oldY) || retained.X != retainedX || retained.Y != retainedY {
		t.Fatal("pressure did not defer exactly the relocated creature")
	}
	settledX, settledY := displaced.X, displaced.Y
	pending := observer.Session.QueuedPacketsForTest()
	w.castSummon(owner, skill, 20)
	w.continueIncompleteScenes()
	if observer.Session.QueuedPacketsForTest() != pending || displaced.X != settledX || displaced.Y != settledY ||
		observer.Session.IsClosed() || !observer.sceneIncomplete {
		t.Fatal("recast or retry repeated work before the queue had room")
	}
	var retirements int
	for _, pkt := range readPvPTestPackets(t, observer) {
		header := wire.ParseHeader(pkt)
		if header.Type == wire.OpRemoveMob && header.ID == displaced.ID {
			retirements++
		} else if header.Type != wire.OpMessagePanel {
			t.Fatalf("unexpected observer frame %#x before capacity recovered", header.Type)
		}
	}
	if retirements != 1 {
		t.Fatalf("received %d retirements before retry", retirements)
	}
	w.continueIncompleteScenes()
	packets := readPvPTestPackets(t, observer)
	if observer.sceneIncomplete || len(w.summons) != 2 || w.summons[displaced.ID] != displaced ||
		w.summons[retained.ID] != retained || displaced.HP != hp || displaced.Affects[0] != affect ||
		len(packets) != 1 || wire.ParseHeader(packets[0]).Type != wire.OpCreateMob ||
		binary.LittleEndian.Uint16(packets[0][16:18]) != displaced.ID || binary.LittleEndian.Uint32(packets[0][168:172]) != hp {
		t.Fatal("recovery did not publish exactly one snapshot of the original relocated actor")
	}
}

func TestL5FollowerReservedContract(t *testing.T) {
	w, p, backend, q, release := criticalCelestialQueueFixture(t, 399)
	p.Char.Inv[0] = model.Item{Index: 900, UID: "l5-guard"}
	rule := model.VolatileRule{Consume: true, Summon: &model.VolatileSummon{Name: "Guard", Face: 206, HP: 1200, Defense: 70, MoveSpeed: 8, Attack: 240, AttackRange: 3}}
	if err := w.queueContractSummon(p, 0, rule); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	if len(w.criticalSummonTiles) != 1 {
		t.Fatal("reservation missing")
	}
	var planned *Mob
	for _, m := range w.criticalSummonTiles {
		planned = m
	}
	x, y := planned.X, planned.Y
	if !w.positionOccupiedExcept(x, y, nil, p) || w.positionOccupiedInGameplaySpace(x, y, "other", nil, nil, nil) {
		t.Fatal("wrong reservation scope")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if w.shuttingDown || len(w.criticalSummonTiles) != 0 || w.mobsByID[planned.ID] != planned || planned.X != x || planned.Y != y {
		t.Fatal("lost reserved placement")
	}
}

func TestL5FollowerHatchlingRecovery(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 500)
	item := &p.Char.Equip[mountSlot]
	item.Index = model.MountBabyBase
	item.SetMountHP(70)
	w.criticalTeleportTiles = map[criticalTeleportTile]*Player{}
	for x := 2197; x <= 2203; x++ {
		for y := 2197; y <= 2203; y++ {
			if x != 2200 || y != 2200 {
				w.criticalTeleportTiles[criticalTile(uint16(x), uint16(y), "")] = &Player{}
			}
		}
	}
	w.syncCriaPet(p)
	if w.findCriaPet(p.ID) != nil {
		t.Fatal("overlapped owner")
	}
	delete(w.criticalTeleportTiles, criticalTile(2201, 2200, ""))
	w.syncCriaPet(p)
	pet := w.findCriaPet(p.ID)
	if pet == nil || pet.X != 2201 || pet.Y != 2200 {
		t.Fatal("missed free cell")
	}
	oldFace := pet.Def.Equip.Rosto.Index
	count := p.Session.QueuedPacketsForTest()
	item.SetMountHP(85)
	w.syncCriaPet(p)
	if pet.HP != 85 || p.Session.QueuedPacketsForTest() != count+1 {
		t.Fatal("HP update missing")
	}
	item.Index++
	w.syncCriaPet(p)
	if w.findCriaPet(p.ID) != pet || pet.Def.Equip.Rosto.Index == oldFace || p.Session.QueuedPacketsForTest() != count+3 {
		t.Fatal("appearance change lost actor")
	}
	w.syncCriaPet(p)
	if p.Session.QueuedPacketsForTest() != count+3 {
		t.Fatal("unchanged projection repeated")
	}
}

func TestL5FollowerRoomWall(t *testing.T) {
	w := newZoneTestWorld()
	owner := addZonePlayer(w, 1, 2200, 2200, 500)
	wall := &Mob{ID: 1200, InstanceID: "room", SummonerID: 1, SummonKind: summonKindThornWall, X: 2201, Y: 2200, HP: 10}
	w.appendMobInstance(wall)
	w.registerMobSpatial(wall)
	owner.show(wall.ID)
	w.rebindSummonGameplaySpace(wall, "")
	if wall.InstanceID != "room" || w.mobVisibleToPlayer(owner, wall) || w.positionOccupied(wall.X, wall.Y, nil) {
		t.Fatal("wall followed its owner")
	}
	w.retireItemInstanceEntities(&ItemInstance{RuntimeID: "room"})
	if w.mobsByID[wall.ID] != nil || owner.hasVisible(wall.ID) || owner.Session.QueuedPacketsForTest() != 1 {
		t.Fatal("wall survived room teardown")
	}
}
func TestL5FollowerStableRecast(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 500)
	p.Char.Class = 2
	p.Char.LearnedSkill = 1 << 8
	skill := model.SkillDef{Index: firstBMSummonSkill, InstanceValue: 1}
	if !w.castSummon(p, skill, 20) || len(w.summons) != 1 {
		t.Fatal("initial summon")
	}
	var pet *Mob
	for _, m := range w.summons {
		pet = m
	}
	x, y := pet.X, pet.Y
	pet.TargetID = 1023
	n := p.Session.QueuedPacketsForTest()
	w.castSummon(p, skill, 20)
	if pet.X != x || pet.Y != y || pet.TargetID != 0 || len(w.summons) != 1 || p.Session.QueuedPacketsForTest() != n {
		t.Fatal("unnecessary relocation")
	}
}
