package game

import (
	"bytes"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL5PublicScheduleBoundaries(t *testing.T) {
	start := time.Date(2026, 10, 21, 18, 0, 0, 0, time.UTC)
	due, crossings := advanceScheduledBoundary(time.Time{}, start, time.Second)
	if crossings != 1 || !due.Equal(start.Add(time.Second)) {
		t.Fatalf("first boundary = %v, crossings = %d", due, crossings)
	}
	due, crossings = advanceScheduledBoundary(due, start.Add(3500*time.Millisecond), time.Second)
	if crossings != 3 || !due.Equal(start.Add(4*time.Second)) {
		t.Fatalf("stalled boundary = %v, crossings = %d", due, crossings)
	}
	same, crossings := advanceScheduledBoundary(due, start.Add(3900*time.Millisecond), time.Second)
	if crossings != 0 || !same.Equal(due) {
		t.Fatalf("early boundary = %v, crossings = %d", same, crossings)
	}
}

func TestL5PublicColosseumPrivateOverlap(t *testing.T) {
	start := time.Date(2026, 10, 21, 18, 5, 0, 0, time.UTC)
	w, clock := colosseumWorld(t, start)
	public := addZonePlayer(w, 1, 2630, 1726, 500)
	private := addZonePlayer(w, 2, 2631, 1726, 500)
	private.Char.Evolution = archEvolution
	w.itemInstances = map[string]*ItemInstance{"test-room": {RuntimeID: "test-room", MemberIDs: []uint16{private.ID}}}
	w.tickColosseum(start)
	if w.publicWorldPlayer(private) || !w.publicWorldPlayer(public) ||
		len(w.colosseumPlayers(colosseumArea)) != 1 {
		t.Fatal("private room was counted in public admission")
	}
	clock.Advance(time.Minute)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 2 {
		t.Fatal("private Arch blocked public combat")
	}
	clock.Advance(11 * time.Minute)
	w.tickColosseum(clock.Now())
	settleWrites(w)
	if public.X == 2630 && public.Y == 1726 {
		t.Fatal("public player did not exit")
	}
	if private.X != 2631 || private.Y != 1726 || w.gameplaySpaceForPlayer(private) != "test-room" {
		t.Fatal("public exit moved a private member")
	}
}

func overlappingEventRoom(t *testing.T) (*World, *Player, *Player, *criticalTestStore, func()) {
	t.Helper()
	w, entrant, public, _, _ := instanceTestWorld()
	entrant.Party, public.Party = nil, nil
	entrant.X, entrant.Y, entrant.Char.X, entrant.Char.Y = 2630, 1726, 2630, 1726
	public.X, public.Y, public.Char.X, public.Char.Y = 2620, 1726, 2620, 1726
	w.updatePlayerSpatial(entrant)
	settleWrites(w)
	w.updatePlayerSpatial(public)
	settleWrites(w)
	rule := instanceTestRule()
	rule.PartyMode = "solo"
	rule.Instance.X, rule.Instance.Y = 2632, 1726
	rule.Instance.SpawnX, rule.Instance.SpawnY = 2633, 1727
	w.volatiles.Items[100] = rule
	claimCriticalTestPlayers(t, w, entrant, public)
	settleWrites(w)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
	queue := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	return w, entrant, public, backend, func() {
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		settleWrites(w)
	}
}

func TestColosseumDeferredExitRechecksCommittedRoomEntry(t *testing.T) {
	for _, outcome := range []string{"committed-entry", "rejected-entry"} {
		t.Run(outcome, func(t *testing.T) {
			w, entrant, _, backend, settle := overlappingEventRoom(t)
			w.colosseum = &colosseumRuntime{stage: 7}
			rejected := outcome == "rejected-entry"
			if rejected {
				backend.failure = criticalCertifiedRejection(t)
			}
			w.onUseItem(entrant.Session, useItemPacket(0, 0))
			entry := awaitCriticalWrite(t, backend.entered)
			if entry.instances == nil || !w.criticalPlayerReserved(entrant) || !w.publicWorldPlayer(entrant) {
				t.Fatal("fixture did not stage a private entry from the public arena")
			}
			w.finishColosseum()
			queue := w.criticalWrites.queue
			if !w.colosseum.exits[entrant] || len(queue.pending) != 1 {
				t.Fatal("arena exit did not wait for the outstanding room write")
			}
			settle()
			drainPackets(entrant)
			x, y := entrant.X, entrant.Y
			runtime := w.gameplaySpaceForPlayer(entrant)
			if !colosseumExitArea.contains(x, y) || (runtime == "") != rejected {
				t.Fatal("entry outcome did not preserve coordinate overlap with the arena")
			}
			if rejected {
				if entrant.Char.Inv[0].Index != 100 {
					t.Fatal("a rejected entry consumed the ticket")
				}
				backend.failure = nil
				w.retryColosseumExits()
				awaitCriticalWrite(t, backend.entered)
				settle()
				want := wire.ActionStop(entrant.ID, entrant.X, entrant.Y)
				warps := 0
				for _, packet := range readPvPTestPackets(t, entrant) {
					if bytes.Equal(packet[4:8], want[4:8]) && bytes.Equal(packet[12:], want[12:]) {
						warps++
					}
				}
				if w.colosseum.exits[entrant] || colosseumExitArea.contains(entrant.X, entrant.Y) || warps != 1 {
					t.Fatal("the public entrant did not complete the deferred exit once")
				}
				return
			}
			room := w.itemInstances[runtime]
			w.retryColosseumExits()
			w.retryColosseumExits()
			if room == nil || w.itemInstances[runtime] != room || !itemInstanceHasMember(room, entrant.ID) ||
				w.colosseum.exits[entrant] || len(queue.pending) != 0 || entrant.X != x || entrant.Y != y ||
				entrant.Char.Inv[0].Index != 0 || entrant.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("the deferred exit changed the committed private room or published a warp")
			}
		})
	}
}

func TestPublicBossNoticesFollowAcknowledgedRoomMembership(t *testing.T) {
	w, entrant, public, backend, settle := overlappingEventRoom(t)
	outside, _ := networkedTestPlayer(3, "OutOfRange", 2653, 1726)
	w.players[outside.Session], w.playersByID[outside.ID] = outside, outside
	claimPlayers(w)
	w.updatePlayerSpatial(outside)
	cfg := testBossConfig()
	cfg.Spawn.X, cfg.Spawn.Y = 2635, 1726
	cfg.SpawnMessage, cfg.DeathMessage = "The public boss arrived.", "The public boss has fallen."
	state := &bossSpawnState{config: cfg, profile: testBossProfile(t), def: bossTestNPC("Public Boss", 100)}
	w.bossSpawns = append(w.bossSpawns, state)
	check := func(message string, entrantCount int) {
		t.Helper()
		for _, audience := range []struct {
			player *Player
			want   int
		}{{entrant, entrantCount}, {public, 1}, {outside, 0}} {
			want := wire.MessagePanel(w.trFor(audience.player, message))
			count := 0
			for _, packet := range readPvPTestPackets(t, audience.player) {
				if wire.ParseHeader(packet).Type == wire.OpMessagePanel && bytes.Equal(packet[12:], want[12:]) {
					count++
				}
			}
			if count != audience.want {
				t.Fatalf("%s received %d copies of %q, want %d", audience.player.Char.Name, count, message, audience.want)
			}
		}
	}
	w.onUseItem(entrant.Session, useItemPacket(0, 0))
	awaitCriticalWrite(t, backend.entered)
	if !w.publicWorldPlayer(entrant) {
		t.Fatal("unacknowledged entry changed the announcement audience")
	}
	if err := w.spawnBoss(state); err != nil {
		t.Fatal(err)
	}
	check(cfg.SpawnMessage, 1)
	settle()
	mob := w.mobsByID[state.mobID]
	oldX, oldY := mob.X, mob.Y
	mob.X++
	w.moveMobSpatial(mob, oldX, oldY)
	if w.publicWorldPlayer(entrant) || chebyshev(entrant.X, entrant.Y, mob.X, mob.Y) > bossAnnounceRadius ||
		chebyshev(public.X, public.Y, mob.X, mob.Y) != bossAnnounceRadius ||
		chebyshev(outside.X, outside.Y, mob.X, mob.Y) != bossAnnounceRadius+1 {
		t.Fatal("fixture lost private overlap or the public notice boundary")
	}
	if w.onBossMobKilled(mob) != state {
		t.Fatal("boss death did not use the tracked notice producer")
	}
	check(cfg.DeathMessage, 0)
}

func TestPublicBossRespawnReachesPlayerAfterRoomExit(t *testing.T) {
	w, entrant, public, backend, settle := overlappingEventRoom(t)
	rule := w.volatiles.Items[100]
	rule.Instance.ExitX, rule.Instance.ExitY = 2631, 1726
	w.onUseItem(entrant.Session, useItemPacket(0, 0))
	awaitCriticalWrite(t, backend.entered)
	settle()
	runtime := w.gameplaySpaceForPlayer(entrant)
	room := w.itemInstances[runtime]
	if room == nil || entrant.Session.IsClosed() {
		t.Fatal("fixture did not install the room and retain its member")
	}
	clock := w.clock.(*fakeClock)
	clock.Advance(room.CombatDeadline.Sub(clock.Now()))
	w.tickItemInstances(clock.Now())
	exit := awaitCriticalWrite(t, backend.entered)
	if exit.instances == nil || w.gameplaySpaceForPlayer(entrant) != runtime || w.publicWorldPlayer(entrant) {
		t.Fatal("the private member joined the public audience before exit acknowledgement")
	}
	settle()
	if w.itemInstances[runtime] != nil || !w.publicWorldPlayer(entrant) {
		t.Fatal("the acknowledged exit did not return the member to the public space")
	}
	drainPackets(entrant)
	drainPackets(public)
	cfg := testBossConfig()
	cfg.Spawn.X, cfg.Spawn.Y = 2635, 1726
	cfg.SpawnMessage = "The public boss returned."
	state := &bossSpawnState{config: cfg, profile: testBossProfile(t), def: bossTestNPC("Public Boss", 100), respawnAt: clock.Now()}
	w.bossSpawns = append(w.bossSpawns, state)
	w.tickBossRespawns(clock.Now())
	for _, viewer := range []*Player{entrant, public} {
		want := wire.MessagePanel(w.trFor(viewer, cfg.SpawnMessage))
		notices := 0
		for _, packet := range readPvPTestPackets(t, viewer) {
			if wire.ParseHeader(packet).Type == wire.OpMessagePanel && bytes.Equal(packet[12:], want[12:]) {
				notices++
			}
		}
		if notices != 1 {
			t.Fatalf("%s received %d respawn notices, want 1", viewer.Char.Name, notices)
		}
	}
}

func TestL5PublicColosseumHeldClassAtDeadline(t *testing.T) {
	w, p, backend, finish := colosseumCriticalWorld(t, false)
	clock := w.clock.(*fakeClock)
	w.warConfig.Timezone = "UTC"
	w.colosseum.config = model.DefaultColosseumConfig()
	p.Char.Evolution = archEvolution
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	w.startColosseum(model.ColosseumTierN, clock.Now())
	awaitCriticalWrite(t, backend.entered)
	if w.colosseum.openingClassChecks[p] != p.Char {
		t.Fatal("blocked class recall was absent from the opening barrier")
	}
	clock.Advance(time.Minute)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 2 || !w.criticalPlayerReserved(p) {
		t.Fatal("a held recall cancelled the run or let the restricted player act")
	}
	finish()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 2 || colosseumArea.contains(p.X, p.Y) {
		t.Fatal("the late recall did not remove the restricted player")
	}
}

func TestL5PublicColosseumLateSettlement(t *testing.T) {
	w, p, backend, finish := colosseumCriticalWorld(t, false)
	clock := w.clock.(*fakeClock)
	w.warConfig.Timezone = "UTC"
	w.colosseum.config = model.DefaultColosseumConfig()
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	p.Char.ColosseumElixirCredit = true
	w.startColosseum(model.ColosseumTierA, clock.Now())
	clock.Advance(59 * time.Second)
	w.tickColosseum(clock.Now())
	awaitCriticalWrite(t, backend.entered)
	clock.Advance(2 * time.Second)
	finish()
	if w.colosseum.stage != 1 {
		t.Fatal("credit callback opened the waves")
	}
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 8 || len(w.colosseum.publishedCredits) != 0 || colosseumMobs(w) != 0 {
		t.Fatal("late acknowledged credit was used to open the waves")
	}
	key := colosseumCharacterKey(p, p.Char)
	if w.colosseum.refunds[key] == nil && !p.Char.ColosseumElixirCredit {
		t.Fatal("unused credit was lost")
	}
}

func TestL5PublicColosseumRetiredRunCapacity(t *testing.T) {
	start := time.Date(2026, 10, 21, 18, 5, 0, 0, time.UTC)
	w, clock := colosseumWorld(t, start)
	tier := model.ColosseumTierN
	w.startColosseum(tier, start)
	clock.Advance(time.Minute)
	w.tickColosseum(clock.Now())
	var pending *Mob
	for mob := range w.colosseum.runMobs {
		pending = mob
		break
	}
	if pending == nil {
		t.Fatal("first run spawned no wave")
	}
	pending.pendingDefeat = true
	pending.Dead = true
	previous := pending.generator
	clock.Advance(11 * time.Minute)
	w.tickColosseum(clock.Now())
	if !pending.colosseumRetiring || w.mobsByID[pending.ID] != pending || previous.current != 1 {
		t.Fatal("the expired run dropped a pending death or kept a live wave")
	}
	if _, occupied := w.mobCell[pending.ID]; occupied {
		t.Fatal("the retired death still occupied a tile")
	}
	clock.Advance(24*time.Hour - 12*time.Minute)
	w.startColosseum(tier, clock.Now())
	current := w.colosseum.generators[tier][previous.def.Label]
	if current == previous || current.current != 0 || len(current.respawns) != 0 {
		t.Fatal("the previous run occupied the new population")
	}
	clock.Advance(time.Minute)
	w.tickColosseum(clock.Now())
	before := current.current
	w.retireColosseumMob(pending)
	if before == 0 || current.current != before || previous.current != 0 || w.mobsByID[pending.ID] != nil {
		t.Fatal("settlement changed the new generation")
	}
}
