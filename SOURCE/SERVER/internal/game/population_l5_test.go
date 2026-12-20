package game

import (
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL5PopulationFormation(t *testing.T) {
	for _, gap := range []time.Duration{0, time.Second} {
		w := newZoneTestWorld()
		clock := newFakeClock(time.Unix(100, 0))
		w.clock, w.rng = clock, fixedRNG{}
		leader := &model.NPCDef{Name: "Root", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 100}}
		follower := &model.NPCDef{Name: "Wing", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 200}}
		g := &generState{def: model.NPCGener{Index: 5, Enabled: true, MinuteGenerate: 20, RespawnSeconds: 5, MaxNumMob: 6, MinGroup: 2, MaxGroup: 2, Segments: [model.MaxGenerSegments]model.GenerSegment{{X: 2100, Y: 2100}}}, leader: leader, follower: follower}
		w.spawnGroup(g)
		w.spawnGroup(g)
		if len(w.mobs) != 6 {
			t.Fatal("initial size")
		}
		first, second := w.mobs[0].formation, w.mobs[3].formation
		original := first.live[0].ID
		w.killMobWithoutPlayer(first.live[1])
		clock.Advance(gap)
		w.killMobWithoutPlayer(first.live[0])
		w.killMobWithoutPlayer(second.live[0])
		w.nextMobID = original
		clock.Advance(5*time.Second - gap)
		w.tickGeneratorRespawns(g, w.now())
		clock.Advance(gap)
		w.tickGeneratorRespawns(g, w.now())
		for _, group := range []*generatorFormation{first, second} {
			if group.leaderID() == 0 || group.live[0].LeaderID != 0 {
				t.Fatal("missing root")
			}
			for _, m := range group.live[1:] {
				if m == nil || m.Def != follower || m.LeaderID != group.leaderID() {
					t.Fatal("orphan")
				}
			}
		}
	}
}

func TestL5PopulationCounter(t *testing.T) {
	w, inst, _, _ := hellGateDefense759(t)
	p := addZonePlayer(w, 99, 2100, 2100, 1000)
	inst.MemberIDs = []uint16{p.ID}
	for id := range inst.MobIDs {
		killHellGateTestMob(t, w, inst, id)
		if len(inst.HellGateReplacements) >= 2 {
			break
		}
	}
	drainPackets(p)
	w.replenishHellGateAttackers(inst)
	w.replenishHellGateAttackers(inst)
	n := 0
	for pkt, ok := p.Session.DequeuePacketForTest(); ok; pkt, ok = p.Session.DequeuePacketForTest() {
		if !wire.Decrypt(pkt) {
			t.Fatal("bad packet")
		}
		if wire.ParseHeader(pkt).Type == wire.OpInstanceMobs {
			n++
			if int(binary.LittleEndian.Uint32(pkt[12:])) != len(inst.MobIDs) {
				t.Fatal("stale count")
			}
		}
	}
	if n != 1 {
		t.Fatalf("got %d counters", n)
	}
}

func TestHellGatePartialReplacementCounter(t *testing.T) {
	w, inst, clock, _ := hellGateDefense759(t)
	first := w.playersByID[inst.MemberIDs[0]]
	second := addPvPTestPlayer(w, 99, "Member", first.X, first.Y)
	outsider := addPvPTestPlayer(w, 100, "Outsider", first.X, first.Y)
	inst.MemberIDs = append(inst.MemberIDs, second.ID)
	w.rebuildPlayerInstanceIndex()

	ids := hellGatePopulationIDs(inst)
	slices.Sort(ids)
	blocked := inst.HellGateDefenseSpawns[ids[0]]
	radius := instanceSpawnRadius(blocked, max(1, inst.Config.AreaRadius))
	var unblockedID uint16
	for _, id := range ids[1:] {
		spawn := inst.HellGateDefenseSpawns[id]
		otherRadius := instanceSpawnRadius(spawn, max(1, inst.Config.AreaRadius))
		if chebyshev(blocked.X, blocked.Y, spawn.X, spawn.Y) > radius+otherRadius {
			unblockedID = id
			break
		}
	}
	if unblockedID == 0 {
		t.Fatal("fixture needs two disjoint replacement areas")
	}
	initialCount := len(ids)
	killHellGateTestMob(t, w, inst, ids[0])
	killHellGateTestMob(t, w, inst, unblockedID)
	if len(inst.HellGateReplacements) != 2 || inst.Remaining != initialCount-2 {
		t.Fatal("fixture did not queue both replacements")
	}
	players := []*Player{first, second, outsider}
	for _, p := range players {
		drainPackets(p)
	}
	reservePopulationTiles(w, first, blocked.X, blocked.Y, radius, inst.RuntimeID)

	checkTick := func(count, notifications int) {
		t.Helper()
		if !w.tickHellGate(inst, clock.Now()) || inst.Remaining != count || len(inst.MobIDs) != count {
			t.Fatalf("active=%d count=%d, want both %d", len(inst.MobIDs), inst.Remaining, count)
		}
		for _, p := range players {
			var sent int
			for _, pkt := range readPvPTestPackets(t, p) {
				header := wire.ParseHeader(pkt)
				if header.Type != wire.OpInstanceMobs {
					continue
				}
				sent++
				if len(pkt) != 16 || header.ID != instanceSignalID || int(binary.LittleEndian.Uint32(pkt[12:])) != count {
					t.Fatalf("player %d received an invalid counter: %x", p.ID, pkt)
				}
			}
			want := notifications
			if p == outsider {
				want = 0
			}
			if sent != want {
				t.Fatalf("player %d received %d counters, want %d", p.ID, sent, want)
			}
		}
		clock.Advance(worldTickInterval)
	}
	checkTick(initialCount-1, 1)
	checkTick(initialCount-1, 0)
	if len(inst.HellGateReplacements) != 1 || inst.HellGateReplacements[0] != blocked {
		t.Fatal("blocked replacement lost its original generator data")
	}
	clear(w.criticalTeleportTiles)
	checkTick(initialCount, 1)
	if len(inst.HellGateReplacements) != 0 {
		t.Fatal("successful retry remained queued")
	}
}

func TestGeneratorFormationWaitsForCommittedKillsAndFreePlacement(t *testing.T) {
	w, p, fixture, _ := killRewardTestWorld(t, nil)
	w.removeMobInstance(fixture)
	start := time.Unix(100, 0)
	clock := newFakeClock(start)
	w.clock = clock
	rootDef := bossTestNPC("FormationRoot", 100)
	followerDef := bossTestNPC("FormationFollower", 200)
	rootDef.Gold, followerDef.Gold = 100, 100
	const x, y = 2110, 2110
	g := &generState{def: model.NPCGener{Index: 5, Enabled: true, MinuteGenerate: 20,
		RespawnSeconds: 5, MaxNumMob: 3, MinGroup: 2, MaxGroup: 2,
		Segments: [model.MaxGenerSegments]model.GenerSegment{{X: x, Y: y}}}, leader: rootDef, follower: followerDef}
	w.spawnGroup(g)
	if g.current != 3 || len(w.mobs) != 3 || w.mobs[0].formation == nil {
		t.Fatal("fixture did not create a three-member formation")
	}
	formation := w.mobs[0].formation
	root, follower, survivor := formation.live[0], formation.live[1], formation.live[2]
	claimCriticalTestPlayers(t, w, p)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
	queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)

	w.killMobState(p, follower, follower.HP, follower.HP)
	awaitCriticalWrite(t, backend.entered)
	clock.Advance(time.Second)
	if g.current != 3 || len(g.respawns) != 0 || formation.live[1] != follower {
		t.Fatal("unsettled death changed the formation")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	w.killMobState(p, root, root.HP, root.HP)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if g.current != 1 || len(g.respawns) != 2 ||
		g.respawns[0].readyAt != start.Add(5*time.Second) || g.respawns[1].readyAt != start.Add(6*time.Second) ||
		formation.live[0] != nil || formation.live[1] != nil || formation.live[2] != survivor || survivor.LeaderID != 0 {
		t.Fatal("committed deaths did not retain independent deadlines and the surviving slot")
	}

	w.nextMobID = root.ID
	unrelated := &Mob{ID: w.allocMobID(), X: x + 10, Y: y, HP: followerDef.Score.MaxHP, Def: followerDef}
	w.appendMobInstance(unrelated)
	w.registerMobSpatial(unrelated)
	if unrelated.ID != root.ID {
		t.Fatal("fixture did not reuse the former root ID")
	}
	reservePopulationTiles(w, p, x, y, 6, "")
	clock.Advance(5 * time.Second)
	w.tickGeneratorRespawns(g, clock.Now())
	if g.current != 1 || len(g.respawns) != 2 {
		t.Fatal("blocked placement changed the live count or dropped a replacement")
	}
	delete(w.criticalTeleportTiles, criticalTile(root.X, root.Y, ""))
	w.tickGeneratorRespawns(g, clock.Now())
	returned := formation.live[1]
	if g.current != 2 || len(g.respawns) != 1 || formation.live[0] != nil || returned == nil || returned == follower ||
		returned.Def != followerDef || returned.HP != followerDef.Score.MaxHP || returned.LeaderID != 0 {
		t.Fatal("follower failed to reclaim its own slot or attached to the reused ID")
	}
	delete(w.criticalTeleportTiles, criticalTile(follower.X, follower.Y, ""))
	w.tickGeneratorRespawns(g, clock.Now())
	newRoot := formation.live[0]
	if g.current != 3 || len(g.respawns) != 0 || newRoot == nil || newRoot == root || newRoot.ID == root.ID ||
		newRoot.LeaderID != 0 || newRoot.Def != rootDef || newRoot.HP != rootDef.Score.MaxHP ||
		formation.live[1] != returned || formation.live[2] != survivor ||
		returned.LeaderID != newRoot.ID || survivor.LeaderID != newRoot.ID || w.mobsByID[root.ID] != unrelated {
		t.Fatal("returning root did not reunite both followers without disturbing the reused ID")
	}
}

func reservePopulationTiles(w *World, p *Player, x, y uint16, radius int, space string) {
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			w.criticalTeleportTiles[criticalTile(uint16(int(x)+dx), uint16(int(y)+dy), space)] = p
		}
	}
}
