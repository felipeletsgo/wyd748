package game

import (
	"bytes"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestContractSummonLandingAndStagePostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	owner, _ := networkedTestPlayer(1, "ContractOwner", 2100, 2100)
	walker, _ := networkedTestPlayer(2, "RoomWalker", 2105, 2100)
	public, _ := networkedTestPlayer(3, "PublicWalker", walker.X, walker.Y)
	w := worldWithNetworkedPlayers(owner, walker, public)
	w.terrain = loadFollowerBoundaryTerrain(t)
	clock := newFakeClock(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	stages := []model.VolatileInstanceStage{
		{X: 2100, Y: 2100, AreaRadius: 8, DurationSeconds: 90},
		{X: 2140, Y: 2100, AreaRadius: 8, DurationSeconds: 90},
	}
	room := &ItemInstance{RuntimeID: "contract:stage", LeaderID: owner.ID, State: "combat",
		Config: model.VolatileInstance{ID: "contract", Stages: stages}, MemberIDs: []uint16{owner.ID, walker.ID}}
	w.itemInstances = map[string]*ItemInstance{room.RuntimeID: room}
	w.rebuildPlayerInstanceIndex()
	owner.Char.Inv[0] = model.Item{Index: 900}
	for _, p := range []*Player{owner, walker} {
		w.unindexPlayerCharacter(p)
		p.Char.UID = ""
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	claimCriticalTestPlayers(t, w, owner, walker)
	gate, release := criticalGate(t)
	backend := &criticalHeldPostgresStore{PostgresStore: pg, entered: make(chan criticalWrite, 2), release: gate}
	queue := newCriticalTestQueue(t, backend, 2, 4)
	t.Cleanup(release)
	w.store, w.criticalWrites = backend, newCriticalPersistenceOwner(queue)
	rule := model.VolatileRule{Consume: true,
		Summon: &model.VolatileSummon{Name: "Test Guardian", Face: 206, HP: 400}}
	if err := w.queueContractSummon(owner, 0, rule); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	if len(w.criticalSummonTiles) != 1 {
		t.Fatal("the detached summon must reserve one tile")
	}
	var landing criticalTeleportTile
	var summon *Mob
	for landing, summon = range w.criticalSummonTiles {
	}
	x, y := landing.xy()
	if landing.space != room.RuntimeID || w.mobsByID[summon.ID] != nil {
		t.Fatal("the detached summon was published or held the wrong runtime")
	}
	start := [2]uint16{x, y - 1}
	beyond := [2]uint16{x, y + 1}
	if owner.X == x {
		start, beyond = [2]uint16{x - 1, y}, [2]uint16{x + 1, y}
	}
	if !w.terrain.RouteStepAllowed(start[0], start[1], x, y) ||
		!w.terrain.RouteStepAllowed(x, y, beyond[0], beyond[1]) {
		t.Fatalf("fixture requires a walkable route through the summon at (%d,%d)", x, y)
	}
	for _, p := range []*Player{walker, public} {
		p.X, p.Y, p.Char.X, p.Char.Y = start[0], start[1], start[0], start[1]
		w.updatePlayerSpatial(p)
	}
	if !w.showPlayerTo(walker, owner) {
		t.Fatal("the room member must see the owner before the summon")
	}
	step := func(p *Player, target [2]uint16) {
		route := directMovementRoute(p.X, p.Y, target[0], target[1])
		w.beginPlayerMovement(p, p.X, p.Y, target[0], target[1], route, route, 0, clock.Now())
		clock.Advance(movementStepInterval(p))
		w.advancePlayerMovement(p, clock.Now())
	}
	for _, target := range [][2]uint16{beyond, {x, y}} {
		drainPlayerPackets(walker)
		step(walker, target)
		if [2]uint16{walker.X, walker.Y} != start {
			t.Fatalf("route to %v entered the held summon cell at (%d,%d)", target, walker.X, walker.Y)
		}
		packet := nextCubeQuestionPacket(t, walker, wire.OpAction)
		want := wire.ActionRouteCorrection(walker.ID, start[0], start[1])
		if !bytes.Equal(packet[4:8], want[4:8]) || !bytes.Equal(packet[12:], want[12:]) {
			t.Fatal("the moving player did not receive its retained coordinates")
		}
	}
	step(public, [2]uint16{x, y})
	if public.X != x || public.Y != y || public.hasVisible(summon.ID) {
		t.Fatal("the private reservation affected the same public coordinates")
	}
	if ok, retry := w.spawnItemInstanceStage(room, 1, clock.Now(), true, true); ok || !retry ||
		room.CurrentStage != 0 || owner.X != 2100 || owner.Y != 2100 ||
		[2]uint16{walker.X, walker.Y} != start || w.criticalSummonTiles[landing] != summon {
		t.Fatal("stage changed or lost the summon hold before acknowledgement")
	}
	release()
	result := awaitCriticalResult(t, queue)
	if result.err != nil || owner.Char.Inv[0].Index != 900 || w.mobsByID[summon.ID] != nil {
		t.Fatalf("contract was rejected or published before actor acknowledgement: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	stored, err := pg.LoadAccount(owner.Account.Name)
	if err != nil || stored == nil || stored.Chars[0].Inv[0].Index != 0 || owner.Char.Inv[0].Index != 0 ||
		w.summons[summon.ID] != summon || !owner.hasVisible(summon.ID) || !walker.hasVisible(summon.ID) ||
		public.hasVisible(summon.ID) || w.criticalSummonTiles[landing] != nil {
		t.Fatalf("actor did not publish the durable contract only inside its room: %v", err)
	}
	if ok, retry := w.spawnItemInstanceStage(room, 1, clock.Now(), true, true); !ok || retry || room.CurrentStage != 0 {
		t.Fatal("stage did not queue after the contract settled or changed before acknowledgement")
	}
	result = awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	if room.CurrentStage != 1 || !instanceStageContains(stages[1], owner.X, owner.Y) ||
		!instanceStageContains(stages[1], walker.X, walker.Y) || !instanceStageContains(stages[1], summon.X, summon.Y) ||
		w.summons[summon.ID] != summon || summon.HP != 400 || summon.InstanceID != room.RuntimeID ||
		!walker.hasVisible(summon.ID) || public.hasVisible(summon.ID) {
		t.Fatal("stage did not move the players and the same summon to the next private room")
	}
}
