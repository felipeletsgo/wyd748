package game

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestL10ArenaGroupPressure(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	for _, procs := range []int{1, 4} {
		t.Run(fmt.Sprint(procs), func(t *testing.T) {
			old := runtime.GOMAXPROCS(procs)
			defer runtime.GOMAXPROCS(old)
			const travelers = 150
			const observers = 50
			players := make([]*Player, travelers+observers)
			for i := range players {
				p, _ := networkedTestPlayer(uint16(i+1), fmt.Sprintf("Group%d", i), uint16(2090+i%20), uint16(2090+i/20))
				p.Session = gameNet.NewTestSession(int64(p.ID), 256)
				players[i] = p
			}
			w := worldWithNetworkedPlayers(players...)
			w.terrain = terrain
			for side := range 2 {
				guild := model.Guild{ID: uint16(side + 1), Name: fmt.Sprintf("Team%d", side)}
				for i, p := range players[side*75 : (side+1)*75] {
					m := model.GuildMember{Character: p.Char.Name, Account: p.Account.Name, Rank: model.GuildRankMember}
					if i == 0 {
						m.Rank = model.GuildRankLeader
					}
					guild.Members = append(guild.Members, m)
				}
				w.guilds.Guilds = append(w.guilds.Guilds, guild)
			}
			for _, observer := range players[travelers:] {
				for _, p := range players[:travelers] {
					observer.show(p.ID)
				}
			}
			owner := players[0]
			w.ghostShops = map[uint16]*GhostShop{9000: {ID: 9000, X: owner.X, Y: owner.Y}}
			owner.show(9000)
			for i := range 300 {
				id := uint16(10000 + i)
				w.registerGroundItem(&GroundItem{ID: id, X: owner.X, Y: owner.Y, Permanent: true, Item: model.Item{Index: 4011}})
				owner.show(id)
			}
			blocked := players[travelers]
			for blocked.Session.CanQueueTransition(travelers, 16*travelers) {
				blocked.Session.SendTransition(wire.RemoveItem(88))
			}
			if msg := w.startPlayerChallenge(&challengeDecision{target: owner, inviter: players[75], mode: 3}); msg != "_WG_Player_Challenge_Busy" || w.playerChallenge != nil {
				t.Fatalf("preflight %q", msg)
			}
			for _, p := range players {
				if p.X != p.Char.X || p.Y != p.Char.Y || p.Session.IsClosed() || p != blocked && p.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("partial group", p.ID)
				}
			}
			drainPackets(blocked)
			if msg := w.startPlayerChallenge(&challengeDecision{target: owner, inviter: players[75], mode: 3}); msg != "" {
				t.Fatal(msg)
			}
			if len(w.playerChallenge.seats) != travelers {
				t.Fatal("missing travelers", len(w.playerChallenge.seats))
			}
			for _, observer := range players[travelers:] {
				seen := map[uint16]bool{}
				for _, packet := range readPvPTestPackets(t, observer) {
					h := wire.ParseHeader(packet)
					if h.Type != wire.OpRemoveMob || seen[h.ID] || h.ID == 0 || h.ID > travelers {
						t.Fatal("wrong observer removal", h)
					}
					seen[h.ID] = true
				}
				if len(seen) != travelers || len(observer.Visible) != 0 || observer.Session.IsClosed() {
					t.Fatal("stale observer", observer.ID, len(seen))
				}
			}
			retired := map[uint32]bool{}
			warped := false
			for _, packet := range readPvPTestPackets(t, owner) {
				h := wire.ParseHeader(packet)
				switch h.Type {
				case wire.OpRemoveItem:
					id := binary.LittleEndian.Uint32(packet[12:])
					if id < 10000 || id >= 10300 || warped || retired[id] {
						t.Fatal("incorrect ground retirement", id)
					}
					retired[id] = true
				case wire.OpRemoveMob:
					if h.ID != 9000 || retired[9000] || warped {
						t.Fatal("incorrect shop retirement")
					}
					retired[9000] = true
				case wire.OpAction:
					if h.ID == owner.ID {
						if warped || len(retired) != 301 {
							t.Fatal("early warp", len(retired))
						}
						warped = true
					}
				}
			}
			if !warped {
				t.Fatal("missing warp")
			}
			for tick := range 6 {
				pending := false
				for _, p := range players[:travelers] {
					if p.Session.IsClosed() {
						t.Fatal("closed", p.ID, tick, p.Session.CloseCause())
					}
					drainPackets(p)
					pending = pending || p.sceneIncomplete
				}
				if !pending {
					break
				}
				w.continueIncompleteScenes()
			}
			for _, p := range players[:travelers] {
				if p.sceneIncomplete || !challengeArena.contains(p.X, p.Y) {
					t.Fatal("destination incomplete", p.ID)
				}
				for _, other := range players {
					if p.hasVisible(other.ID) != (other != p && inView(p.X, p.Y, other.X, other.Y) && w.playersVisibleTogether(p, other)) {
						t.Fatal("wrong destination", p.ID, other.ID)
					}
				}
			}
		})
	}
}

func TestL10QuestArrivalPatrol(t *testing.T) {
	zones, err := data.LoadQuestZones("../../data/content/quest_zones.json")
	if err != nil || len(zones.Zones) != 7 {
		t.Fatal("quest zones", err)
	}
	gens, err := data.LoadNPCGener("../../data/spawns/areas/quests/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, zone := range zones.Zones {
		t.Run(zone.Name, func(t *testing.T) {
			x, y := (zone.X1+zone.X2)/2, (zone.Y1+zone.Y2)/2
			p, _ := networkedTestPlayer(1, "Arrive", x, y)
			p.Session = gameNet.NewTestSession(1, 64)
			w := worldWithNetworkedPlayers(p)
			seedL10Quest(t, w, zone, gens)
			w.refreshPlayerVisibility(p)
			known := map[uint16]bool{}
			moves := 0
			for tick := range 40 {
				w.tickMobRoutes(time.Unix(100+int64(10*tick), 0), 0, 1)
				if p.Session.IsClosed() {
					t.Fatalf("overflow tick %d actors %d visible %d", tick, len(w.mobs), len(p.Visible))
				}
				for _, packet := range readPvPTestPackets(t, p) {
					h := wire.ParseHeader(packet)
					switch h.Type {
					case wire.OpCreateMob:
						id := binary.LittleEndian.Uint16(packet[16:])
						if known[id] {
							t.Fatal("duplicate create", id)
						}
						known[id] = true
					case wire.OpAction:
						if !known[h.ID] {
							t.Fatal("premature action", h.ID)
						}
						moves++
					case wire.OpRemoveMob:
						delete(known, h.ID)
					}
				}
				if !p.sceneIncomplete {
					break
				}
				w.continueIncompleteScenes()
			}
			if p.sceneIncomplete || p.sceneFollowups != 0 {
				t.Fatal("deferred work did not finish")
			}
			for _, m := range w.mobs {
				if inView(x, y, m.X, m.Y) != known[m.ID] {
					t.Fatal("wrong roster", m.ID)
				}
			}
			t.Logf("actors=%d moves=%d", len(known), moves)
			p.X, p.Y = 3100, 3300
			w.publishPlayerTeleport(p)
			if len(p.Visible) != 0 || p.sceneFollowups != 0 || p.Session.IsClosed() {
				t.Fatal("stale view after travel")
			}
		})
	}
}

func seedL10Quest(t *testing.T, w *World, zone model.QuestZone, gens []model.NPCGener) {
	t.Helper()
	for _, gen := range gens {
		origin := gen.Segments[0]
		if !gen.Enabled || !zone.Contains(origin.X, origin.Y) {
			continue
		}
		for i := range gen.MaxNumMob {
			m := &Mob{ID: uint16(1000 + len(w.mobs)), Def: testNPCDef(model.Score{AttackRun: 1}), X: origin.X + uint16(i%3), Y: origin.Y + uint16(i/3), RouteType: gen.RouteType, Segments: gen.Segments}
			w.mobs = append(w.mobs, m)
			w.registerMobSpatial(m)
			settleWrites(w)
			w.activeMobs[m.ID] = m
		}
	}
	if len(w.mobs) == 0 {
		t.Fatal("no quest actors")
	}

}

func TestL10OverlappingPatrolAndCombat(t *testing.T) {
	checkPatrolObservers(t, 32, 256)
}

// Both observers have the default queue. Only one drains on every tick.
func TestDefaultQueuePatrolWithDelayedObserver(t *testing.T) {
	checkPatrolObservers(t, 64, 64)
}

func checkPatrolObservers(t *testing.T, ownerSize, peerSize int) {
	t.Helper()
	zones, err := data.LoadQuestZones("../../data/content/quest_zones.json")
	if err != nil {
		t.Fatal(err)
	}
	gens, err := data.LoadNPCGener("../../data/spawns/areas/quests/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, zone := range zones.Zones {
		t.Run(zone.Name, func(t *testing.T) {
			x, y := (zone.X1+zone.X2)/2, (zone.Y1+zone.Y2)/2
			owner, _ := networkedTestPlayer(1, "Tight", x+1, y)
			peer, _ := networkedTestPlayer(2, "Open", x, y)
			owner.Session = gameNet.NewTestSession(1, ownerSize)
			peer.Session = gameNet.NewTestSession(2, peerSize)
			w := worldWithNetworkedPlayers(owner, peer)
			seedL10Quest(t, w, zone, gens)
			settleWrites(w)
			for _, p := range []*Player{owner, peer} {
				w.refreshPlayerVisibility(p)
				settleWrites(w)
			}
			known := [2]map[uint16]bool{{}, {}}
			var actions [2]int
			for tick := range 22 {
				for shard := range 2 {
					w.tickMobRoutes(time.Unix(200+int64(12*tick), 0), shard, 2)
					settleWrites(w)
				}
				for _, m := range w.mobs[:min(len(w.mobs), 4)] {
					w.sendToMobView(m, func() []byte { return wire.ActionStop(m.ID, m.X, m.Y) })
					settleWrites(w)
				}
				for index, p := range []*Player{owner, peer} {
					if p.Session.IsClosed() {
						t.Fatalf("closed %d at %d", index, tick)
					}
					if index == 0 && tick%2 == 0 {
						continue
					}
					for _, packet := range readPvPTestPackets(t, p) {
						h := wire.ParseHeader(packet)
						switch h.Type {
						case wire.OpCreateMob:
							id := binary.LittleEndian.Uint16(packet[16:])
							if known[index][id] {
								t.Fatal("repeated create", id)
							}
							known[index][id] = true
						case wire.OpAction:
							if !known[index][h.ID] {
								t.Fatal("update before creation", h.ID)
							}
							actions[index]++
						case wire.OpRemoveMob:
							delete(known[index], h.ID)
						}
					}
				}
				if tick < 21 {
					w.continueIncompleteScenes()
					settleWrites(w)
				}
			}
			for i, p := range []*Player{owner, peer} {
				if p.sceneIncomplete || p.sceneFollowups != 0 || actions[i] == 0 {
					t.Fatalf("unfinished %d moves %d", i, actions[i])
				}
				for _, m := range w.mobs {
					expected := inView(p.X, p.Y, m.X, m.Y)
					if expected != known[i][m.ID] || p.hasVisible(m.ID) != expected {
						t.Fatal("mismatch", m.ID)
					}
				}
			}
			owner.X, owner.Y = 3190, 3131
			w.publishPlayerTeleport(owner)
			settleWrites(w)
			if len(owner.Visible) != 0 || owner.Session.IsClosed() || peer.hasVisible(owner.ID) {
				t.Fatal("stale budget or observer")
			}
		})
	}
}

func TestL10ColosseumExpiryAcrossReceipts(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Leaving", 2631, 1726)
	peer, _ := networkedTestPlayer(2, "Reviving", 2632, 1726)
	observer, _ := networkedTestPlayer(3, "Watcher", 2620, 1726)
	players := []*Player{p, peer, observer}
	for _, player := range players {
		player.Session = gameNet.NewTestSession(int64(player.ID), 256)
	}
	w := worldWithNetworkedPlayers(players...)
	w.clock = newFakeClock(time.Date(2026, 10, 21, 20, 17, 0, 0, time.UTC))
	w.store = &guildFlowStore{}
	claimCriticalTestPlayers(t, w, p, peer)
	setPlayerCurHP(peer.Char, 0)
	peer.DeadAt = w.now().Add(-time.Second)
	const count = 300
	generator := &generState{current: count, colosseum: true}
	c := &colosseumRuntime{runMobs: map[*Mob]struct{}{}, unpaid: map[*Player]bool{}}
	w.colosseum = c
	for i := range count {
		m := &Mob{ID: uint16(1000 + i), X: 2632, Y: 1727, HP: 100, Def: testNPCDef(model.Score{AttackRun: 1}), generator: generator}
		w.appendMobInstance(m)
		w.registerMobSpatial(m)
		c.runMobs[m] = struct{}{}
		for _, player := range players {
			player.show(m.ID)
		}
	}
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
	q := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}, 2, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	w.finishColosseum()
	for range 2 {
		awaitCriticalWrite(t, base.entered)
	}
	if generator.current != 0 || len(c.exits) != 2 || p.X != 2631 || peer.X != 2632 {
		t.Fatal("premature exit")
	}
	for _, player := range players {
		if player.Session.QueuedPacketsForTest() < count {
			t.Fatal("missing retirement", player.ID)
		}
	}
	release()
	for range 2 {
		w.applyCriticalCompletion(awaitCriticalResult(t, q))
	}
	if len(c.exits) != 0 || playerCurHP(peer.Char) != 1 || w.shuttingDown {
		t.Fatal("unsettled exits")
	}
	for _, player := range players {
		if player.Session.IsClosed() {
			t.Fatal("closed", player.ID)
		}
		removed := map[uint16]bool{}
		warp := false
		for _, packet := range readPvPTestPackets(t, player) {
			h := wire.ParseHeader(packet)
			if h.Type == wire.OpRemoveMob && h.ID >= 1000 && h.ID < 1000+count {
				if removed[h.ID] || warp {
					t.Fatal("late or duplicate retirement")
				}
				removed[h.ID] = true
			}
			if h.Type == wire.OpAction && h.ID == player.ID {
				if warp || len(removed) != count || binary.LittleEndian.Uint16(packet[12:]) != player.X || binary.LittleEndian.Uint16(packet[14:]) != player.Y {
					t.Fatal("bad exit order")
				}
				warp = true
			}
		}
		if len(removed) != count || warp != (player != observer) {
			t.Fatal("wrong recipient", player.ID)
		}
	}
}

func TestL10AcceptedChallengeDrain(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"admit", "timeout", "replaced", "logout", "team", "moved", "observer-left"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := networkedTestPlayer(1, "Inviter", 2100, 2100)
			b, _ := networkedTestPlayer(2, "Receiver", 2101, 2100)
			viewer, _ := networkedTestPlayer(3, "Viewer", 2102, 2100)
			member, _ := networkedTestPlayer(4, "Team", 2103, 2100)
			w := worldWithNetworkedPlayers(a, b, viewer, member)
			w.terrain = terrain
			clock := newFakeClock(time.Unix(400, 0))
			w.clock = clock
			a.show(b.ID)
			viewer.show(a.ID)
			viewer.show(b.ID)
			for viewer.Session.CanQueueTransition(2, 32) {
				viewer.Session.SendTransition(wire.RemoveItem(33))
			}
			a.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
			a.Char.Equip[mountSlot].SetMountHP(81)
			w.syncCriaPet(a)
			pet := w.findCriaPet(a.ID)
			if pet == nil {
				t.Fatal("missing hatchling")
			}
			w.onPlayerChallenge(a.Session, wire.StandardParm2(wire.OpPlayerChallenge, a.ID, uint32(b.ID), 3))
			decision := challengeFrame(b.ID, a.ID, b.ChallengeMode, b.ChallengeID)
			w.onChallengeDecision(b.Session, decision)
			if w.waitingChallenge == nil || w.playerChallenge != nil || b.ChallengeID != 0 {
				t.Fatal("did not retain accepted roster")
			}
			w.onChallengeDecision(b.Session, decision)
			clock.Advance(time.Second)
			w.tickPlayerChallenge(clock.Now())
			if w.playerChallenge != nil || w.waitingChallenge == nil || a.X != 2100 || b.X != 2101 {
				t.Fatal("early admission")
			}
			switch mode {
			case "timeout":
				clock.Advance(playerChallengeTTL - time.Second)
			case "replaced":
				delete(w.players, a.Session)
				a.Session = gameNet.NewTestSession(10, 128)
				w.players[a.Session] = a
				claimPlayers(w)
			case "logout":
				b.InWorld = false
			case "team":
				a.Party = &Party{Members: []*Player{a, member}}
				member.Party = a.Party
			case "moved":
				b.X++
			case "observer-left":
				viewer.Session.Close()
			}
			if mode != "timeout" {
				drainPackets(viewer)
			}
			w.tickPlayerChallenge(clock.Now())
			if w.waitingChallenge != nil {
				t.Fatal("retained stale decision")
			}
			if mode == "admit" || mode == "observer-left" {
				if w.playerChallenge == nil || len(w.playerChallenge.seats) != 2 || !challengeArena.contains(a.X, a.Y) || !challengeArena.contains(b.X, b.Y) || pet.InstanceID != challengeSpace || !a.hasVisible(pet.ID) {
					t.Fatal("lost deferred group or follower")
				}
				match := w.playerChallenge
				w.tickPlayerChallenge(clock.Now())
				if w.playerChallenge != match || a.Session.IsClosed() || b.Session.IsClosed() {
					t.Fatal("duplicate match or closure")
				}
			} else if w.playerChallenge != nil || a.X != 2100 || challengeArena.contains(b.X, b.Y) || pet.InstanceID != "" {
				t.Fatal("stale group admitted")
			}
		})
	}
}

func TestL10TradePressureAcrossTwoMatches(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := networkedTestPlayer(1, "Aster", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Birch", 2101, 2100)
	peer, _ := networkedTestPlayer(3, "Cedar", 2102, 2100)
	peer.Session = gameNet.NewTestSession(3, 32)
	a.Session = gameNet.NewTestSession(1, 32)
	w := worldWithNetworkedPlayers(a, b, peer)
	w.terrain = terrain
	clock := newFakeClock(time.Unix(800, 0))
	w.clock = clock
	for i, slow := range []*Player{peer, a} {
		a.Trade = &TradeState{OpponentID: peer.ID, id: uint64(i + 1)}
		peer.Trade = &TradeState{OpponentID: a.ID, id: uint64(i + 1)}
		for range 31 {
			slow.Session.Send(wire.RemoveItem(34))
		}
		d := &challengeDecision{target: a, inviter: b, deadline: clock.Now().Add(time.Minute)}
		if reason := w.startPlayerChallenge(d); reason != "" || w.waitingChallenge != d || w.playerChallenge != nil || a.Trade == nil || peer.Trade == nil {
			t.Fatal("partial admission", i, reason)
		}
		drainPackets(slow)
		w.tickPlayerChallenge(clock.Now())
		if w.playerChallenge == nil || a.Trade != nil || peer.Trade != nil {
			t.Fatal("trade survived", i)
		}
		for _, p := range []*Player{peer, a} {
			packets := readPvPTestPackets(t, p)
			if len(packets) < 2 || wire.ParseHeader(packets[0]).Type != wire.OpTradeState || wire.ParseHeader(packets[1]).Type != wire.OpCloseTrade {
				t.Fatal("closure order", i, p.ID)
			}
		}
		drainPackets(b)
		clock.Advance(challengeDuration + time.Second)
		w.tickPlayerChallenge(clock.Now())
		if w.playerChallenge != nil || a.X != 2100 || b.X != 2101 || a.Y != 2100 || b.Y != 2100 {
			t.Fatal("return", i, a.X, a.Y, b.X, b.Y)
		}
		for _, p := range []*Player{a, b, peer} {
			if p.Session.IsClosed() {
				t.Fatal("closed", p.ID)
			}
			drainPackets(p)
		}
	}
}

func TestL10GroundExpiryReuseDuringRepair(t *testing.T) {
	for _, depth := range []int{16, 128, 512} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "Picker", 2100, 2100)
			p.Session = gameNet.NewTestSession(1, depth)
			w := worldWithNetworkedPlayers(p)
			clock := newFakeClock(time.Unix(900, 0))
			w.clock = clock
			const count = 350
			for i := range count {
				id := uint16(10000 + i)
				w.registerGroundItem(&GroundItem{ID: id, X: p.X, Y: p.Y, Expire: clock.Now().Add(time.Second), Item: model.Item{Index: 4011}})
				p.show(id)
			}
			clock.Advance(time.Second)
			w.expireGroundItems(clock.Now())
			for i := range count {
				id := uint16(10000 + i)
				if p.hasVisible(id) || w.groundItems[id] != nil {
					t.Fatal("stale", id)
				}
				item := &GroundItem{ID: id, X: p.X, Y: p.Y, Expire: clock.Now().Add(time.Minute), Item: model.Item{Index: 4012}}
				w.registerGroundItem(item)
				w.publishItemSpawn(item)
			}
			removed, created := map[uint16]bool{}, map[uint16]bool{}
			for range 100 {
				for _, packet := range readPvPTestPackets(t, p) {
					switch wire.ParseHeader(packet).Type {
					case wire.OpRemoveItem:
						id := binary.LittleEndian.Uint16(packet[12:])
						if removed[id] {
							t.Fatal("duplicate", id)
						}
						removed[id] = true
					case wire.OpCreateItem:
						id := binary.LittleEndian.Uint16(packet[16:])
						if !removed[id] || created[id] || binary.LittleEndian.Uint16(packet[18:]) != 4012 {
							t.Fatal("bad reuse", id)
						}
						created[id] = true
					}
				}
				if !p.sceneIncomplete {
					break
				}
				w.continueIncompleteScenes()
			}
			if p.Session.IsClosed() || len(removed) != count || len(created) != count || len(p.Visible) != count {
				t.Fatal("incomplete", len(removed), len(created), len(p.Visible))
			}
		})
	}
}
