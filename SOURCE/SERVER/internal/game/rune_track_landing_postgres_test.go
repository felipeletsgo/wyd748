package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

var errRuneShadowLostReceipt = errors.New("Rune Track Shadow acknowledgement lost")

func TestRuneTrackRegistrationKeepsRouteAndAdmitsOnlyCompletePartyPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	w, leader, member, _, clock := runeTrackTestWorld(t)
	incomplete, _ := networkedTestPlayer(3, "IncompleteLeader", 3282, 1680)
	departed, _ := networkedTestPlayer(4, "DepartedMember", 3283, 1680)
	observer, _ := networkedTestPlayer(5, "EntranceObserver", 3284, 1680)
	incomplete.Party = &Party{Members: []*Player{incomplete, departed}}
	departed.Party = incomplete.Party
	for _, p := range []*Player{incomplete, departed, observer} {
		w.players[p.Session], w.playersByID[p.ID] = p, p
		w.updatePlayerSpatial(p)
	}
	participants := []*Player{leader, member, incomplete, departed}
	for _, p := range participants {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		p.Char.UID = uid
		w.indexPlayerCharacter(p)
	}
	for _, p := range []*Player{incomplete, leader} {
		p.Char.Inv[0] = model.Item{Index: 5134}
		if !setItemSanc(&p.Char.Inv[0], 2) {
			t.Fatal("cannot set Amon ticket refinement")
		}
	}
	claimCriticalTestPlayers(t, w, participants...)
	for _, p := range participants {
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	queue := newCriticalTestQueue(t, pg, 2, 4)
	w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(queue)
	acknowledge := func() {
		t.Helper()
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			t.Fatal(result.err)
		}
		w.applyCriticalCompletion(result)
	}
	w.startUxmal(incomplete.Session, incomplete)
	acknowledge()
	inst := w.itemInstances["uxmal:2"]
	if inst == nil || len(inst.RuneTrack.Parties) != 1 || inst.RuneTrack.Parties[0].Leader != runeTrackRef(incomplete) {
		t.Fatal("the incomplete party must be registered in the first slot before losing a member")
	}
	w.showPlayerTo(observer, leader)
	route := directMovementRoute(leader.X, leader.Y, leader.X, leader.Y+2)
	w.beginPlayerMovement(leader, leader.X, leader.Y, leader.X, leader.Y+2, route, route, 0, clock.Now())
	if !leader.MovePublished || !observer.hasVisible(leader.ID) {
		t.Fatal("registration requires an active route visible to a public observer")
	}
	drainPlayerPackets(leader)
	drainPlayerPackets(observer)
	w.startUxmal(leader.Session, leader)
	if leader.Char.Inv[0].Index != 5134 || leader.Session.QueuedPacketsForTest() != 0 ||
		observer.Session.QueuedPacketsForTest() != 0 || len(inst.RuneTrack.Parties) != 1 {
		t.Fatal("registration published before acknowledgement")
	}
	acknowledge()
	if len(inst.RuneTrack.Parties) != 2 || !leader.MovePublished || !slices.Equal(leader.MoveAuthorityRoute, route) ||
		observer.Session.QueuedPacketsForTest() != 0 || leader.Session.QueuedPacketsForTest() != 2 {
		t.Fatal("registration changed movement or sent a frame beyond the two ticket confirmations")
	}
	if wire.ParseHeader(nextPacket(t, leader)).Type != wire.OpSendItem ||
		wire.ParseHeader(nextPacket(t, leader)).Type != wire.OpMessagePanel || leader.Char.Inv[0].Index != 0 {
		t.Fatal("registration did not acknowledge ticket consumption")
	}
	departed.X, departed.Y, departed.Char.X, departed.Char.Y = 3270, 1660, 3270, 1660
	w.updatePlayerSpatial(departed)
	if uxmalInsideEntry(w.uxmal, departed.X, departed.Y) {
		t.Fatal("the departed party member must be outside the entrance")
	}
	leaderStart, incompleteStart := [2]uint16{leader.X, leader.Y}, [2]uint16{incomplete.X, incomplete.Y}
	clock.Advance(4 * time.Minute)
	w.tickItemInstances(clock.Now())
	if len(queue.pending) != 1 || inst.State != "entry" || !leader.MovePublished ||
		leader.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("entry changed the room, route or observer before acknowledgement")
	}
	acknowledge()
	if inst.State != "preparation" || !slices.Equal(inst.MemberIDs, []uint16{leader.ID, member.ID}) ||
		len(inst.RuneTrack.Parties[0].Members) != 0 || leader.MovePublished ||
		[2]uint16{leader.X, leader.Y} == leaderStart || [2]uint16{incomplete.X, incomplete.Y} != incompleteStart ||
		w.playerRuntimeInstanceID(incomplete.ID) != "" || observer.hasVisible(leader.ID) {
		t.Fatal("entry failed to isolate the complete party and clear its public movement")
	}
	saved, err := pg.LoadAccount(leader.Account.Name)
	if err != nil || saved == nil || saved.Chars[0].Inv[0].Index != 0 ||
		saved.Chars[0].X != playerEntryX || saved.Chars[0].Y != playerEntryY {
		t.Fatalf("PostgreSQL did not retain the ticket debit and neutral entry point: %v", err)
	}
}

func TestRuneTrackAmonArenaAndIntruderContentionPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	w, leader, held, _, clock := runeTrackTestWorld(t)
	second, _ := networkedTestPlayer(3, "AmonSecond", 3282, 1680)
	third, _ := networkedTestPlayer(4, "AmonThird", 3283, 1680)
	for _, p := range []*Player{second, third} {
		p.Party = leader.Party
		p.Party.Members = append(p.Party.Members, p)
		w.players[p.Session], w.playersByID[p.ID] = p, p
		w.updatePlayerSpatial(p)
	}
	participants := leader.Party.Members
	for _, p := range participants {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		p.Char.UID = uid
		w.indexPlayerCharacter(p)
	}
	inst := enterRuneTrack(t, w, leader, clock, 2)
	if len(inst.MemberIDs) != len(participants) {
		t.Fatalf("room admitted %d of %d members", len(inst.MemberIDs), len(participants))
	}
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	w.terrain = terrain
	place := func(p *Player, x, y uint16) {
		p.X, p.Y, p.Char.X, p.Char.Y = x, y, x, y
		w.updatePlayerSpatial(p)
	}
	for i, p := range participants {
		place(p, 3400+uint16(i), 1437)
	}
	boss := runeMob(t, w, inst, 5798)
	const escapedX, escapedY = 3395, 1437
	oldX, oldY := boss.X, boss.Y
	boss.X, boss.Y = escapedX, escapedY
	w.moveMobSpatial(boss, oldX, oldY)

	oldOnly, _ := networkedTestPlayer(5, "AmonOldView", escapedX+viewHalfX, escapedY)
	public, _ := networkedTestPlayer(6, "AmonPublicView", leader.X, leader.Y)
	inst.MemberIDs = append(inst.MemberIDs, oldOnly.ID)
	for _, p := range []*Player{oldOnly, public} {
		w.players[p.Session], w.playersByID[p.ID] = p, p
		w.updatePlayerSpatial(p)
	}
	w.rebuildPlayerInstanceIndex()
	w.publishRegisteredMobSpawn(boss)
	for _, p := range []*Player{leader, oldOnly, public} {
		drainPlayerPackets(p)
	}
	if !leader.hasVisible(boss.ID) || !oldOnly.hasVisible(boss.ID) || public.hasVisible(boss.ID) {
		t.Fatal("escaped Amon was not visible to exactly the same-room observers")
	}

	area := [4]uint16{3384, 1428, 3392, 1464}
	x, y, found := w.searchLanding(3389, 1437, 4, func(x, y uint16) bool {
		return (x != 3389 || y != 1437) && runeInside(x, y, area) &&
			!w.positionOccupiedInGameplaySpace(x, y, inst.RuntimeID, boss, nil, nil)
	})
	if !found || inView(oldOnly.X, oldOnly.Y, x, y) {
		t.Fatal("test requires a free non-anchor tile outside the old observer's view")
	}
	reservation := &Player{}
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	for yy := area[1]; yy <= area[3]; yy++ {
		for xx := area[0]; xx <= area[2]; xx++ {
			w.criticalTeleportTiles[criticalTile(xx, yy, inst.RuntimeID)] = reservation
		}
	}
	w.restrictRuneBossAccess(inst)
	if boss.X != escapedX || boss.Y != escapedY || leader.Session.QueuedPacketsForTest() != 0 ||
		oldOnly.Session.QueuedPacketsForTest() != 0 || public.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("a full Amon arena changed the boss position or published a transition")
	}

	for i, p := range participants[1:] {
		place(p, 3383, 1430+uint16(i))
	}
	claimCriticalTestPlayers(t, w, participants...)
	for _, p := range participants {
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	queue := newCriticalTestQueue(t, pg, 2, 4)
	w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(queue)
	if _, err := w.submitCriticalWrite(
		criticalWrite{accounts: []*model.Account{accountStateSnapshot(held.Account)}},
		[]*Player{held}, func(result criticalPersistenceResult) error { return result.err },
	); err != nil {
		t.Fatal(err)
	}
	completion := func() criticalPersistenceResult {
		t.Helper()
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			t.Fatal(result.err)
		}
		return result
	}
	heldResult := completion()
	if !w.criticalPlayerReserved(held) {
		t.Fatal("the held participant lost its fence before acknowledgement")
	}

	delete(w.criticalTeleportTiles, criticalTile(x, y, inst.RuntimeID))
	w.criticalTeleportTiles[criticalTile(x, y, "")] = reservation
	w.restrictRuneBossAccess(inst)
	if boss.X != x || boss.Y != y {
		t.Fatalf("Amon landed at (%d,%d), want (%d,%d)", boss.X, boss.Y, x, y)
	}
	for _, p := range []*Player{oldOnly, leader} {
		if p.Session.QueuedPacketsForTest() == 0 {
			t.Fatalf("%s retained the old Amon because removal was not published", p.Char.Name)
		}
		removed := wire.ParseHeader(nextPacket(t, p))
		if removed.Type != wire.OpRemoveMob || removed.ID != boss.ID {
			t.Fatalf("%s received %#v instead of Amon removal", p.Char.Name, removed)
		}
	}
	spawn := nextPacket(t, leader)
	if wire.ParseHeader(spawn).Type != wire.OpCreateMob ||
		binary.LittleEndian.Uint16(spawn[12:14]) != x || binary.LittleEndian.Uint16(spawn[14:16]) != y ||
		binary.LittleEndian.Uint16(spawn[16:18]) != boss.ID {
		t.Fatal("the common observer did not receive Amon at the selected tile")
	}
	if oldOnly.hasVisible(boss.ID) || !leader.hasVisible(boss.ID) || public.hasVisible(boss.ID) ||
		leader.Session.QueuedPacketsForTest() != 0 || oldOnly.Session.QueuedPacketsForTest() != 0 ||
		public.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("Amon visibility did not settle once in the private room")
	}

	assertRelocation := func(p *Player, pending int) {
		t.Helper()
		bounds := [4]uint16{3382, 1426, 3394, 1466}
		if len(queue.pending) != pending || !runeInside(p.X, p.Y, bounds) || !w.criticalPlayerReserved(p) {
			t.Fatalf("%s did not hold the only new relocation until acknowledgement", p.Char.Name)
		}
		w.applyCriticalCompletion(completion())
		if runeInside(p.X, p.Y, bounds) || p.X != p.Char.X || p.Y != p.Char.Y || len(queue.pending) != pending-1 {
			t.Fatalf("%s did not move on acknowledgement", p.Char.Name)
		}
		saved, err := pg.LoadAccount(p.Account.Name)
		if err != nil || saved == nil || saved.Chars[0].X != playerEntryX || saved.Chars[0].Y != playerEntryY {
			t.Fatalf("%s durable entry point changed during the session relocation: %v", p.Char.Name, err)
		}
	}
	assertRelocation(second, 2)
	w.restrictRuneBossAccess(inst)
	assertRelocation(third, 2)
	if !w.criticalPlayerReserved(held) || held.X != 3383 || held.Y != 1430 {
		t.Fatal("another member's acknowledgement moved the held player")
	}
	w.applyCriticalCompletion(heldResult)
	w.restrictRuneBossAccess(inst)
	assertRelocation(held, 1)
	for _, owner := range w.criticalTeleportTiles {
		if owner != reservation {
			t.Fatal("an acknowledged relocation leaked a landing reservation")
		}
	}
}

type runeShadowLostReceiptStore struct {
	*store.PostgresStore
	room      store.InstanceParticipant
	committed chan struct{}
	release   <-chan struct{}
}

func (s runeShadowLostReceiptStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if err := s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...); err != nil {
		return err
	}
	if slices.Contains(keys, s.room) {
		s.committed <- struct{}{}
		<-s.release
		return errRuneShadowLostReceipt
	}
	return nil
}

func TestRuneTrackShadowLandingAndIndependentBalrogPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	w, leader, member, _, clock := runeTrackTestWorld(t)
	portalLeader, _ := networkedTestPlayer(3, "BalrogLeader", 3363, 1224)
	portalMember, _ := networkedTestPlayer(4, "BalrogMember", 3364, 1224)
	participants := []*Player{leader, member, portalLeader, portalMember}
	for _, p := range participants {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		p.Char.UID = uid
		w.indexPlayerCharacter(p)
	}
	maze := enterRuneTrack(t, w, leader, clock, 4)
	clock.Advance(31 * time.Second)
	now := clock.Now()
	maze.State, maze.RuneTrack.NextTick = "combat", now.Add(time.Minute)
	maze.RuneTrack.ShadowSpawnParty = 1
	w.spawnRuneShadow(maze)
	destination := maze.RuneTrack.Parties[0].Destination
	if destination == [2]uint16{} {
		t.Fatal("Shadow did not make a maze passage available")
	}

	walker, _ := networkedTestPlayer(5, "MazeWalker", destination[0]-2, destination[1])
	publicWalker, _ := networkedTestPlayer(6, "PublicWalker", walker.X, walker.Y)
	portal := &ItemInstance{RuntimeID: "uxmal:5", UxmalRoom: 5, State: "combat", Config: maze.Config,
		LeaderID: portalLeader.ID, MemberIDs: []uint16{portalLeader.ID, portalMember.ID}, RuneTrack: &runeTrackRuntime{Start: maze.RuneTrack.Start}}
	portalLeader.Char.Inv[59] = model.Item{Index: 4032}
	portal.RuneTrack.Parties = []runeTrackParty{{Leader: runeTrackRef(portalLeader), Members: []runeTrackMember{runeTrackRef(portalLeader), runeTrackRef(portalMember)}}}
	maze.MemberIDs = append(maze.MemberIDs, walker.ID)
	w.itemInstances[portal.RuntimeID] = portal
	for _, p := range []*Player{portalLeader, portalMember, walker, publicWalker} {
		w.players[p.Session], w.playersByID[p.ID] = p, p
		w.updatePlayerSpatial(p)
	}
	w.rebuildPlayerInstanceIndex()
	claimCriticalTestPlayers(t, w, participants...)
	for _, p := range participants {
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	gate, release := criticalGate(t)
	backend := runeShadowLostReceiptStore{PostgresStore: pg, room: store.InstanceParticipant{Channel: w.instanceRowChannel(), RuntimeID: maze.RuntimeID},
		committed: make(chan struct{}, 1), release: gate}
	queue := newCriticalTestQueue(t, backend, 2, 4)
	t.Cleanup(release)
	w.store, w.criticalWrites, w.rng = backend, newCriticalPersistenceOwner(queue), zeroRNG{}
	w.criticalAccountContainment = true
	before := [2]uint16{leader.X, leader.Y}
	w.tickRuneTrack(maze, now)
	select {
	case <-backend.committed:
	case <-time.After(2 * time.Second):
		if result, ok := queue.poll(); ok {
			t.Fatalf("Shadow write failed before the hold: %v", result.err)
		}
		t.Fatal("Shadow did not reach the PostgreSQL commit hold")
	}
	var landing criticalTeleportTile
	for tile, owner := range w.criticalTeleportTiles {
		if owner == leader {
			landing = tile
			break
		}
	}
	if len(w.criticalTeleportTiles) != 2 || landing.space != maze.RuntimeID ||
		[2]uint16{leader.X, leader.Y} != before || !w.criticalInstanceRuntimeReserved(maze.RuntimeID) {
		t.Fatalf("Shadow pending state: landing=%v, tiles=%d, position=(%d,%d), reserved=%t",
			landing, len(w.criticalTeleportTiles), leader.X, leader.Y, w.criticalInstanceRuntimeReserved(maze.RuntimeID))
	}
	x, y := landing.xy()
	startX, beyondX := x-1, x+1
	if w.positionOccupiedInGameplaySpace(startX, y, maze.RuntimeID, nil, walker, nil) {
		startX, beyondX = beyondX, startX
	}
	for _, p := range []*Player{walker, publicWalker} {
		p.X, p.Y, p.Char.X, p.Char.Y = startX, y, startX, y
		w.updatePlayerSpatial(p)
	}
	for _, targetX := range []uint16{x, beyondX} {
		drainPlayerPackets(walker)
		route := directMovementRoute(walker.X, walker.Y, targetX, walker.Y)
		w.beginPlayerMovement(walker, walker.X, walker.Y, targetX, walker.Y, route, route, 0, clock.Now())
		clock.Advance(movementStepInterval(walker))
		w.advancePlayerMovement(walker, clock.Now())
		if walker.X != startX {
			t.Fatalf("route to X=%d stepped onto the reserved landing at X=%d", targetX, walker.X)
		}
		packet := nextCubeQuestionPacket(t, walker, wire.OpAction)
		want := wire.ActionRouteCorrection(walker.ID, startX, y)
		if !bytes.Equal(packet[4:8], want[4:8]) || !bytes.Equal(packet[12:], want[12:]) {
			t.Fatal("client did not receive the corrected movement coordinates")
		}
	}
	publicRoute := directMovementRoute(publicWalker.X, publicWalker.Y, x, y)
	w.beginPlayerMovement(publicWalker, publicWalker.X, publicWalker.Y, x, y, publicRoute, publicRoute, 0, clock.Now())
	clock.Advance(movementStepInterval(publicWalker))
	w.advancePlayerMovement(publicWalker, clock.Now())
	if publicWalker.X != x || publicWalker.Y != y {
		t.Fatal("a private landing blocked movement at the public coordinates")
	}

	w.tickRunePortals(portal)
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatalf("independent Balrog room could not commit: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	saved, err := pg.LoadAccount(portalLeader.Account.Name)
	if err != nil || saved == nil || saved.Chars[0].Inv[59].Index != 0 || portalLeader.Char.Inv[59].Index != 0 ||
		portalLeader.X != 3390 || portalLeader.Y != 1250 || portalMember.X == portalLeader.X && portalMember.Y == portalLeader.Y ||
		len(w.criticalTeleportTiles) != 2 || w.criticalTeleportTiles[landing] != leader {
		t.Fatalf("the Balrog move did not settle independently of the Shadow landing: %v", err)
	}
	release()
	result = awaitCriticalResult(t, queue)
	w.applyCriticalCompletion(result)
	if !errors.Is(result.err, errRuneShadowLostReceipt) || w.shuttingDown || !w.criticalInstanceRuntimeReserved(maze.RuntimeID) ||
		w.criticalInstanceRuntimeReserved(portal.RuntimeID) || w.releaseVerifiedQuarantine(result.id, "committed") ||
		[2]uint16{leader.X, leader.Y} != before || w.criticalTeleportTiles[landing] != leader || len(w.criticalTeleportTiles) != 2 ||
		!leader.PersistencePoisoned || !member.PersistencePoisoned || walker.Session.IsClosed() || portalLeader.Session.IsClosed() {
		t.Fatal("unknown Shadow settlement released a landing or isolated an unrelated player")
	}
}

func TestRuneTrackConvergingPortalLandingsPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	const runtimeID, powderSlot = "uxmal:5", 59
	const targetX, targetY = 3390, 1250
	room := &ItemInstance{RuntimeID: runtimeID, UxmalRoom: 5, State: "combat", RuneTrack: &runeTrackRuntime{}}
	var players, leaders []*Player
	for party := range 3 {
		id := uint16(2*party + 1)
		rect := runeTrackPortals[3+party]
		leader, _ := networkedTestPlayer(id, fmt.Sprintf("Leader%d", party), rect[0]+1, rect[1]+1)
		member, _ := networkedTestPlayer(id+1, fmt.Sprintf("Member%d", party), rect[0]+1, rect[1]-1)
		leader.Char.Inv[powderSlot] = model.Item{Index: 4032}
		for _, p := range []*Player{leader, member} {
			uid, err := model.NewCharacterUID()
			if err != nil {
				t.Fatal(err)
			}
			p.Char.UID = uid
			if err := pg.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
		}
		leaders = append(leaders, leader)
		players = append(players, leader, member)
		room.MemberIDs = append(room.MemberIDs, leader.ID, member.ID)
		room.RuneTrack.Parties = append(room.RuneTrack.Parties, runeTrackParty{Slot: party, Leader: runeTrackRef(leader),
			Members: []runeTrackMember{runeTrackRef(leader), runeTrackRef(member)}})
	}
	room.LeaderID = leaders[0].ID
	w := worldWithNetworkedPlayers(players...)
	w.terrain, w.rng = terrain, zeroRNG{}
	w.itemInstances = map[string]*ItemInstance{runtimeID: room}
	w.rebuildPlayerInstanceIndex()
	claimCriticalTestPlayers(t, w, players...)
	gate, release := criticalGate(t)
	backend := &instanceIsolationStore{PostgresStore: pg, entered: make(chan []store.InstanceParticipant, len(leaders)), release: gate}
	queue := newCriticalTestQueue(t, backend, len(leaders), len(leaders))
	t.Cleanup(release)
	w.store, w.criticalWrites = backend, newCriticalPersistenceOwner(queue)
	before := make(map[*Player][2]uint16, len(players))
	for _, p := range players {
		before[p] = [2]uint16{p.X, p.Y}
	}
	checkHeld := func() {
		t.Helper()
		for _, p := range players {
			if [2]uint16{p.X, p.Y} != before[p] || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatalf("player %d moved before acknowledgement", p.ID)
			}
		}
		for _, p := range leaders {
			if p.Char.Inv[powderSlot].Index != 4032 {
				t.Fatalf("party %d lost its powder before acknowledgement", p.ID)
			}
		}
	}

	// Leave one walkable tile. A party of two must decline without a partial hold.
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	blocker := &Player{}
	walkable := 0
	for x := uint16(targetX - 4); x <= targetX+4; x++ {
		for y := uint16(targetY - 4); y <= targetY+4; y++ {
			if terrain.Walkable(x, y) {
				walkable++
				if walkable > 1 {
					w.criticalTeleportTiles[criticalTile(x, y, runtimeID)] = blocker
				}
			}
		}
	}
	if walkable < len(players) {
		t.Fatalf("portal fixture has only %d walkable tiles", walkable)
	}
	w.tickRunePortals(room)
	checkHeld()
	if len(queue.pending) != 0 || len(w.criticalTeleportTiles) != walkable-1 {
		t.Fatal("capacity refusal admitted a write or left a partial reservation")
	}
	clear(w.criticalTeleportTiles)
	w.tickRunePortals(room)
	for range leaders {
		select {
		case <-backend.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("three parties did not reach persistence before acknowledgement")
		}
	}
	checkHeld()
	assigned := make(map[*Player]criticalTeleportTile, len(players))
	for tile, owner := range w.criticalTeleportTiles {
		x, y := tile.xy()
		if _, participant := before[owner]; !participant || tile.space != runtimeID || !terrain.Walkable(x, y) ||
			chebyshev(x, y, targetX, targetY) > 4 {
			t.Fatalf("unexpected or blocked landing %v", tile)
		}
		assigned[owner] = tile
	}
	if len(assigned) != len(players) || len(w.criticalTeleportTiles) != len(players) {
		t.Fatal("three parties did not hold six distinct landings")
	}
	release()
	for range leaders {
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			t.Fatalf("portal commit failed: %v", result.err)
		}
		w.applyCriticalCompletion(result)
	}
	for _, p := range players {
		if assigned[p] != criticalTile(p.X, p.Y, runtimeID) || p.X != p.Char.X || p.Y != p.Char.Y || p.PersistencePoisoned {
			t.Fatalf("player %d did not keep the confirmed landing", p.ID)
		}
	}
	for _, p := range leaders {
		saved, err := pg.LoadAccount(p.Account.Name)
		if err != nil || saved == nil || saved.Chars[0].Inv[powderSlot].Index != 0 || p.Char.Inv[powderSlot].Index != 0 {
			t.Fatalf("confirmed powder consumption for party %d failed: %v", p.ID, err)
		}
	}
	if len(w.criticalTeleportTiles) != 0 || len(queue.pending) != 0 || w.shuttingDown {
		t.Fatal("successful portal moves left reservations or entered maintenance")
	}
}
