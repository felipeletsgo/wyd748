package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func l11Directory(n, rooms int) (*World, []*Player) {
	players := make([]*Player, n+1)
	for i := range players {
		p, _ := networkedTestPlayer(uint16(i+1), fmt.Sprintf("Team%d", i), 2100, 2100)
		if i > 0 {
			p.Party = &Party{Members: []*Player{p}, managed: true, mode: wire.PartyOpen, group: uint32(i), view: 3}
		}
		players[i] = p
	}
	w := worldWithNetworkedPlayers(players...)
	w.itemInstances = map[string]*ItemInstance{}
	for i := range rooms {
		key := fmt.Sprintf("room-%d", i)
		w.itemInstances[key] = &ItemInstance{RuntimeID: key, MemberIDs: []uint16{uint16(50000 + i)}}
	}
	return w, players
}

func TestL11DirectoryLiveOwnership(t *testing.T) {
	w, ps := l11Directory(103, 39)
	viewer := ps[0]
	room := w.itemInstances["room-0"]
	now := w.now()
	grace := &ItemInstance{RuntimeID: "old", MemberIDs: []uint16{ps[5].ID}, RewardGranted: true, ExitAt: now.Add(time.Minute), Config: model.VolatileInstance{AllowChainDuringExitGrace: true, RewardItem: 100}}
	w.itemInstances["old"] = grace
	w.setPlayerInstanceIndex(ps[5].ID, "old")
	room.MemberIDs = []uint16{ps[5].ID, ps[6].ID}
	if w.gameplaySpaceForPlayer(ps[5]) != room.RuntimeID {
		t.Fatal("grace shadowed active room")
	}
	for round := range 63 {
		ps[4].InWorld = round%3 != 0
		room.MemberIDs = []uint16{ps[5].ID, ps[6].ID}
		if round%2 == 1 {
			room.MemberIDs = append(room.MemberIDs, viewer.ID)
		}
		w.playerChallenge = nil
		if round%5 == 1 {
			w.playerChallenge = &playerChallengeMatch{seats: map[*Player]challengeSeat{}}
			for _, p := range []*Player{viewer, ps[9], ps[10]} {
				w.playerChallenge.seats[p] = challengeSeat{id: p.ID, char: p.Char, session: p.Session}
			}
		}
		var rows []wire.PartyDirectoryRow
		for _, p := range ps[1:] {
			if p.InWorld && w.playersShareGameplaySpace(viewer, p) {
				rows = append(rows, wire.PartyDirectoryRow{Group: p.Party.group, View: 3, Size: 1, Mode: wire.PartyOpen, Leader: p.Char.Name})
			}
		}
		for page := range 13 {
			q := wire.PartyManagerRequest{ID: uint32(1 + round*13 + page), Offset: uint32(page * 10)}
			got := wire.BuildPartyManagerState(w.partyManagerState(viewer, q, wire.PartyOK))
			start := min(page*10, (len(rows)-1)/10*10)
			want := wire.BuildPartyManagerState(wire.PartyManagerState{ID: q.ID, Status: wire.PartyOK, Total: uint32(len(rows)), Offset: uint32(start), Directory: rows[start:min(start+10, len(rows))]})
			if !bytes.Equal(got, want) {
				t.Fatal("page mismatch", round, page)
			}
		}
	}
	room.MemberIDs = append(room.MemberIDs, ps[7].ID)
	if w.joinListedParty(viewer, wire.PartyManagerRequest{Action: wire.PartyJoin, Group: 7, View: 3}, now) != wire.PartyUnavailable || viewer.Party != nil {
		t.Fatal("stale public join")
	}
	room.MemberIDs = nil
	if w.gameplaySpaceForPlayer(ps[5]) != "old" {
		t.Fatal("lost underlying grace")
	}
}

func TestL11SceneSpaceRollback(t *testing.T) {
	w, ps := l11Directory(2, 12)
	p, a, b := ps[0], ps[1], ps[2]
	room := w.itemInstances["room-0"]
	room.Config.ID = "magic-chamber-test"
	room.MemberIDs = []uint16{b.ID}
	w.magicChamberRunes = map[string]magicChamberRun{room.RuntimeID: {Runes: [4]byte{3}}}
	for _, private := range []bool{false, true, false} {
		room.MemberIDs = []uint16{b.ID}
		if private {
			room.MemberIDs = append(room.MemberIDs, p.ID)
		}
		a.show(p.ID)
		b.show(p.ID)
		w.publishPlayerMove(p, p.X, p.Y, p.X+1, p.Y, nil)
		w.publishPlayerStop(p)
		for _, peer := range []*Player{a, b} {
			packets := readPvPTestPackets(t, peer)
			if (peer == b) == private {
				if len(packets) != 2 || wire.ParseHeader(packets[0]).Type != wire.OpAction || wire.ParseHeader(packets[1]).Type != wire.OpAction {
					t.Fatal("missing movement", private, peer.ID, len(packets))
				}
			} else if len(packets) != 1 || wire.ParseHeader(packets[0]).Type != wire.OpRemoveMob {
				t.Fatal("movement leaked", private, peer.ID)
			}
		}
	}
	p.X, p.Y = 786, 3676
	w.updatePlayerSpatial(p)
	for i, space := range []string{"", room.RuntimeID, ""} {
		g := &GroundItem{ID: uint16(10000 + i), X: p.X + uint16(i), Y: p.Y, InstanceID: space, Item: model.Item{Index: 4011}}
		if i == 0 {
			g.Permanent = true
			g.Item.Index = runeSlateBase + 1
		}
		w.registerGroundItem(g)
	}
	for step := range 3 {
		private := step == 1
		room.MemberIDs = nil
		if private {
			room.MemberIDs = []uint16{p.ID}
		}
		if private {
			for range 100 {
				p.Session.Send(wire.RemoveItem(99))
			}
		}
		w.refreshSceneGroundItems(p)
		packets := readPvPTestPackets(t, p)
		if private {
			if !p.sceneIncomplete {
				t.Fatal("missing deferral")
			}
			w.continueIncompleteScenes()
			packets = append(packets, readPvPTestPackets(t, p)...)
		}
		slate := 0
		for _, pkt := range packets {
			if wire.ParseHeader(pkt).Type == wire.OpCreateItem && binary.LittleEndian.Uint16(pkt[16:]) == 10000 {
				slate++
				if (pkt[27] == clientGateLocked) != private {
					t.Fatal("stale slate", step)
				}
			}
		}
		if slate != 1 || !p.hasVisible(10000) || p.hasVisible(10001) != private || p.hasVisible(10002) == private || p.Session.IsClosed() {
			t.Fatal("ground", step, slate, p.Visible)
		}
		w.refreshSceneGroundItems(p)
		if p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("duplicate refresh")
		}
	}
}

func BenchmarkL11SpaceLookup(b *testing.B) {
	for _, n := range []int{12, 64, 192} {
		for _, rooms := range []int{0, 1, 8, 32, 96} {
			w, ps := l11Directory(n, rooms)
			for _, batch := range []bool{false, true} {
				b.Run(fmt.Sprintf("peers%d/rooms%d/batch%t", n, rooms, batch), func(b *testing.B) {
					b.ReportAllocs()
					for range b.N {
						if batch {
							var ids roomMembers
							w.collectRoomMembers(&ids)
							settleWrites(w)
							space := w.batchSpace(ps[0], &ids)
							settleWrites(w)
							for _, p := range ps[1:] {
								if w.batchSpace(p, &ids) != space {
									b.Fatal("private")
								}
							}
						} else {
							for _, p := range ps[1:] {
								if !w.playersShareGameplaySpace(ps[0], p) {
									b.Fatal("private")
								}
							}
						}
					}
				})
			}
		}
	}
}

func TestL11PatrolOwnershipAcrossStages(t *testing.T) {
	for _, rooms := range []int{0, 100} {
		w, ps := l11Directory(31, rooms)
		m := &Mob{ID: 3500, X: 2100, Y: 2100, HP: 300, Def: &model.NPCDef{Name: "Runner", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Attack: 10, MaxHP: 300, CurHP: 300}}}
		w.registerMobSpatial(m)
		run := func(label string, allowed func(int) bool) {
			t.Helper()
			for _, p := range ps {
				p.show(m.ID)
			}
			prev := m.X
			m.X++
			w.publishMobMove(m, prev, m.Y, 3)
			for i, p := range ps {
				got := readPvPTestPackets(t, p)
				expected := wire.RemoveMob(m.ID, 0)
				if allowed(i) {
					expected = wire.MobMove(m.ID, prev, m.Y, m.X, m.Y, 3)
				}
				if len(got) != 1 || !bytes.Equal(got[0][4:8], expected[4:8]) || !bytes.Equal(got[0][12:], expected[12:]) || p.hasVisible(m.ID) != allowed(i) {
					t.Fatal("patrol", label, i, len(got))
				}
			}
		}
		run("public", func(int) bool { return true })
		w.playerChallenge = &playerChallengeMatch{seats: map[*Player]challengeSeat{ps[1]: {id: ps[1].ID, char: ps[1].Char, session: ps[1].Session}}}
		run("arena", func(i int) bool { return i != 1 })
		m.InstanceID = challengeSpace
		run("arena actor", func(i int) bool { return i == 1 })
		if rooms == 0 {
			continue
		}
		m.InstanceID = "room-0"
		old := w.itemInstances[m.InstanceID]
		old.Config = model.VolatileInstance{X: 2100, Y: 2100, AreaRadius: 5, AllowChainDuringExitGrace: true, RewardItem: 100}
		old.MemberIDs = []uint16{ps[1].ID, ps[2].ID, ps[3].ID, ps[4].ID}
		ps[4].Y += 9
		w.updatePlayerSpatial(ps[4])
		run("stage", func(i int) bool { return i == 2 || i == 3 })
		old.RewardGranted = true
		old.ExitAt = w.now().Add(time.Minute)
		w.itemInstances["room-1"].MemberIDs = []uint16{ps[3].ID}
		run("chain", func(i int) bool { return i == 2 })
		w.itemInstances["room-1"].MemberIDs = nil
		run("rollback", func(i int) bool { return i == 2 || i == 3 })
	}
}

func BenchmarkL11PatrolObservers(b *testing.B) {
	for _, rooms := range []int{0, 100} {
		w, ps := l11Directory(255, rooms)
		m := &Mob{ID: 3900, Def: &model.NPCDef{Tipo: model.TipoMonstro}}
		for _, batch := range []bool{false, true} {
			b.Run(fmt.Sprintf("rooms%d/batch%t", rooms, batch), func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					if batch {
						var ids roomMembers
						w.collectRoomMembers(&ids)
						settleWrites(w)
						for _, p := range ps {
							if !w.mobVisibleInBatch(p, m, &ids) {
								b.Fatal("hidden")
							}
						}
					} else {
						for _, p := range ps {
							if !w.mobVisibleToPlayer(p, m) {
								b.Fatal("hidden")
							}
						}
					}
				}
			})
		}
	}
}

func TestL11TwoStagePatrolAndChainRollback(t *testing.T) {
	w, ps := l11Directory(8, 4)
	arena, center, edge, chain, departing := ps[0], ps[1], ps[2], ps[3], ps[4]
	edge.X = 2110
	w.updatePlayerSpatial(edge)
	w.playerChallenge = &playerChallengeMatch{seats: map[*Player]challengeSeat{arena: {id: arena.ID, char: arena.Char, session: arena.Session}}}
	old := w.itemInstances["room-2"]
	old.Config = model.VolatileInstance{AllowChainDuringExitGrace: true, RewardItem: 100, Stages: []model.VolatileInstanceStage{
		{AreaX: 2100, AreaY: 2100, AreaRadius: 5, SpawnX: 2200, SpawnY: 2200},
		{AreaX: 2105, AreaY: 2100, AreaRadius: 5, SpawnX: 2300, SpawnY: 2300},
	}}
	old.MemberIDs = []uint16{arena.ID, center.ID, edge.ID, chain.ID, departing.ID}
	m := &Mob{ID: 3901, X: 2100, Y: 2100, InstanceID: old.RuntimeID, HP: 40, Def: &model.NPCDef{Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, MaxHP: 40, CurHP: 40}}}
	w.registerMobSpatial(m)
	step := func(allowed ...*Player) {
		t.Helper()
		expected := map[*Player]bool{}
		for _, p := range allowed {
			expected[p] = true
		}
		for _, p := range ps {
			if p.InWorld {
				p.show(m.ID)
			}
		}
		prev := m.X
		m.X++
		w.publishMobMove(m, prev, m.Y, 4)
		for _, p := range ps {
			frames := readPvPTestPackets(t, p)
			if !p.InWorld {
				if len(frames) != 0 {
					t.Fatal("departed observer")
				}
				continue
			}
			want := wire.RemoveMob(m.ID, 0)
			if expected[p] {
				want = wire.MobMove(m.ID, prev, m.Y, m.X, m.Y, 4)
			}
			if len(frames) != 1 || !bytes.Equal(frames[0][4:8], want[4:8]) || !bytes.Equal(frames[0][12:], want[12:]) || p.hasVisible(m.ID) != expected[p] {
				t.Fatalf("x=%d receiver=%d frames=%x expected=%x", m.X, p.ID, frames, want)
			}
		}
	}
	step(center, chain, departing)
	old.CurrentStage = 1
	w.unregisterPlayerSpatial(departing)
	departing.InWorld = false
	delete(w.players, departing.Session)
	delete(w.playersByID, departing.ID)
	old.MemberIDs = old.MemberIDs[:4]
	step(center, chain, edge)
	old.RewardGranted = true
	old.ExitAt = w.now().Add(time.Minute)
	next := w.itemInstances["room-3"]
	next.MemberIDs = []uint16{chain.ID}
	step(center, edge)
	next.MemberIDs = nil
	w.playerChallenge = nil
	step(center, edge, chain, arena)
}
