package game

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
)

func guildSelectionFixture(online, unrelated int) (*World, []*Player) {
	players := make([]*Player, online)
	for i := range players {
		players[i], _ = networkedTestPlayer(uint16(i+1), fmt.Sprintf("Hero%05d", i), 1100, 1500)
	}
	w := worldWithNetworkedPlayers(players...)
	w.channel = 1
	for i := 0; i < unrelated; i++ {
		if i%50 == 0 {
			w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: uint16(i/50 + 3)})
		}
		g := &w.guilds.Guilds[len(w.guilds.Guilds)-1]
		g.Members = append(g.Members, model.GuildMember{Character: fmt.Sprintf("Away%05d", i), Account: "away"})
	}
	for side := 0; side < 2; side++ {
		g := model.Guild{ID: uint16(side + 1), Citizenship: 1}
		for i := side; i < min(100, online); i += 2 {
			p := players[i]
			rank := byte(model.GuildRankMember)
			if i == side {
				rank = model.GuildRankLeader
			}
			p.Char.GuildID, p.Char.GuildRank, p.Char.Citizenship = g.ID, rank, 1
			g.Members = append(g.Members, model.GuildMember{Character: strings.ToUpper(p.Char.Name), Account: p.Account.Name, Rank: rank})
		}
		w.guilds.Guilds = append(w.guilds.Guilds, g)
	}
	return w, players
}

func BenchmarkL18RepairKeys(b *testing.B) {
	for _, size := range [][2]int{{4, 50}, {8, 100}, {16, 100}, {32, 100}, {8, 800}, {16, 800}, {32, 800}, {64, 800}, {180, 800}, {512, 8100}} {
		w, _ := guildSelectionFixture(size[0], size[1])
		for _, batch := range []bool{false, true} {
			b.Run(fmt.Sprintf("online%d/away%d/batch%t", size[0], size[1], batch), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					w.refreshGuildRoster(batch)
					settleWrites(w)
				}
			})
		}
	}
}

func previousGuildTeam(w *World, leader *Player) []*Player {
	g, _ := w.guildOf(leader.Char)
	settleWrites(w)
	members := []*Player{leader}
	for _, p := range w.playersByID {
		if got, _ := w.guildOf(p.Char); got == g && p != leader && w.challengeAvailable(p) {
			members = append(members, p)
		}
	}
	sort.Slice(members[1:], func(i, j int) bool { return members[i+1].ID < members[j+1].ID })
	return members
}

func BenchmarkL18Selection(b *testing.B) {
	w, ps := guildSelectionFixture(500, 20000)
	for _, old := range []bool{true, false} {
		b.Run(fmt.Sprintf("pair/old%t", old), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, leader := range ps[:2] {
					var got []*Player
					if old {
						got = previousGuildTeam(w, leader)
						settleWrites(w)
					} else {
						g, _ := w.guildOf(leader.Char)
						settleWrites(w)
						got = w.challengeRoster(leader, 3, g)
						settleWrites(w)
					}
					if len(got) != 50 {
						b.Fatal(len(got))
					}
				}
			}
		})
	}
	for _, away := range []int{200, 800} {
		w, ps := guildSelectionFixture(180, away)
		w.remoteChannels = map[byte]bool{2: true}
		for _, p := range ps[:4] {
			p.X, p.Y = 2500, 1870
		}
		for _, old := range []bool{true, false} {
			b.Run(fmt.Sprintf("tower%d/old%t", away, old), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					count := 0
					for _, p := range w.players {
						if old {
							if validPlayerMobParticipant(p) && w.channelWarEligible(p) && p.Account != nil && w.gameplaySpaceForPlayer(p) == "" && towerWarArena.contains(p.X, p.Y) {
								if g, _ := w.guildOf(p.Char); g != nil {
									count++
								}
							}
						} else if w.towerRewardGuild(p) != nil {
							count++
						}
					}
					if count != 4 {
						b.Fatal(count)
					}
				}
			})
		}
	}
}

func TestL18GuildSelectionIdentity(t *testing.T) {
	w, ps := guildSelectionFixture(28, 100)
	g := w.guilds.FindByID(1)
	g.Members = append(g.Members, model.GuildMember{Character: "Offline"})
	slices.Reverse(g.Members)
	check := func() {
		t.Helper()
		got := w.challengeRoster(ps[0], 3, g)
		if !slices.Equal(got, previousGuildTeam(w, ps[0])) {
			t.Fatal("team identity or order changed")
		}
	}
	check()
	old := ps[4]
	next, _ := networkedTestPlayer(old.ID, old.Char.Name, 2100, 2100)
	delete(w.players, old.Session)
	w.players[next.Session], w.playersByID[next.ID] = next, next
	claimPlayers(w)
	check()
	if w.playersByName[normalizeCharacterNameKey(next.Char.Name)] != next {
		t.Fatal("stale index retained")
	}
	next.Char.Name = "Different"
	check()
	delete(w.playersByID, ps[6].ID)
	check()
	ps[8].Session.Close()
	ps[10].AirMoveActive = true
	check()
}

func TestL18WarCandidatesAndCutoff(t *testing.T) {
	for _, kind := range []string{"single", "cluster", "remote"} {
		t.Run(kind, func(t *testing.T) {
			w, ps := guildSelectionFixture(80, 200)
			switch kind {
			case "cluster":
				w.cluster = &ChannelCluster{}
			case "remote":
				w.remoteChannels = map[byte]bool{2: true}
			}
			for _, p := range ps {
				p.X, p.Y = 2100, 2100
			}
			ps[0].Char.Citizenship = 2
			ps[1].Char.Name = "Removed"
			ps[2].X = 200
			w.guilds.Wars.Cities.Territories[0] = model.CityTerritory{Owner: 1, Challenger: 2}
			got := w.cityCandidates()[0]
			want := ps[3:]
			if kind == "single" {
				want = append([]*Player{ps[0]}, want...)
			}
			if len(got) != len(want) {
				t.Fatalf("got %d want %d", len(got), len(want))
			}
			for i, c := range got {
				if c.player != want[i] || c.guild != want[i].Char.GuildID {
					t.Fatalf("wrong candidate at %d", i)
				}
			}
			for _, p := range ps[:4] {
				p.X, p.Y = 2500, 1870
			}
			w.guilds.FindByID(1).Kingdom = 7
			w.guilds.FindByID(2).Kingdom = 8
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
			w.guilds.Wars.Tower = model.TowerWarState{Kingdom: 7, Day: "2026-12-16", EndsAt: now}
			w.captureWarCutoffs(now)
			ps[2].X = 10
			w.rng = fixedRNG{}
			w.addTowerMedals(w.guilds, "finish")
			w.addTowerMedals(w.guilds, "finish")
			winners := map[string]int{}
			for _, m := range w.guilds.Wars.Medals {
				winners[m.CharacterUID]++
			}
			expected := 1
			if kind == "single" {
				expected = 2
			}
			if len(winners) != expected || winners[ps[2].Char.UID] != 1 || winners[ps[0].Char.UID] != expected-1 {
				t.Fatalf("wrong payout %v", winners)
			}
		})
	}
}

func TestL18RefreshProjectionAndReservations(t *testing.T) {
	direct, a := guildSelectionFixture(36, 150)
	batched, b := guildSelectionFixture(36, 150)
	for _, w := range []*World{direct, batched} {
		guild := w.guilds.FindByID(1)
		guild.Kingdom = model.KingdomAkelonia
		guild.Members[0].Rank = model.GuildRankMember
		guild.Members[1].Account = "former"
		guild.Members[2].Rank = model.GuildRankLeader
		w.playersByID[7].Char.Equip[model.CapeSlot] = model.Item{Index: 3193}
		guild.Members = slices.Delete(guild.Members, 4, 5)
		p := w.playersByID[5]
		w.criticalDisconnects = map[*gameNet.Session]*criticalDisconnect{p.Session: {player: p}}
		w.playersByID[11].Session.Close()
		w.playersByID[13].Char.GuildID = 0
		w.playersByID[13].Char.GuildRank = 0
	}
	direct.refreshGuildRoster(false)
	if batched.onlineMemberships() == nil {
		t.Fatal("expected batch lookup")
	}
	batched.refreshGuildMembers()
	for _, w := range []*World{direct, batched} {
		p := w.playersByID[5]
		if w.pendingGuildRepairs[p] != p.Char || p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("reserved actor changed")
		}
		delete(w.criticalDisconnects, p.Session)
		w.resumeGuildRepairs()
		if p.Char.GuildRank != model.GuildRankLeader || w.playersByID[3].Char.GuildID != 0 || w.playersByID[9].Char.GuildID != 0 || w.playersByID[13].Char.GuildID != 1 {
			t.Fatal("wrong roster projection")
		}
		if w.playersByID[7].Char.Equip[model.CapeSlot].Index != 3192 {
			t.Fatal("cape repair missing")
		}
	}
	for i, p := range a {
		q := b[i]
		if p.Char.GuildID != q.Char.GuildID || p.Char.GuildRank != q.Char.GuildRank || p.Char.Equip[model.CapeSlot] != q.Char.Equip[model.CapeSlot] {
			t.Fatalf("different projection %d", i)
		}
		x, y := readPvPTestPackets(t, p), readPvPTestPackets(t, q)
		if len(x) != len(y) || i == 0 && len(y) != 3 {
			t.Fatalf("packet count %d: %d vs %d", i, len(x), len(y))
		}
		for j := range x {
			// Ignore encryption bytes and the send timestamp.
			if !bytes.Equal(x[j][4:8], y[j][4:8]) || !bytes.Equal(x[j][12:], y[j][12:]) {
				t.Fatalf("different packet %d/%d", i, j)
			}
		}
	}
	batched.refreshGuildMembers()
	for _, p := range b {
		if p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("duplicate event republished")
		}
	}
	batched.guilds.FindByID(1).Members[0].Character = "King"
	b[0].Char.Name = "King"
	if batched.onlineMemberships() != nil {
		t.Fatal("legacy case fold must use direct lookup")
	}
}

func TestL18CityCapAndSealEligibility(t *testing.T) {
	w, _, a, _, clock := scheduledWarWorld(t, "2026-12-16 20:03")
	w.guilds.Wars.Cities = model.CityWarState{Day: "2026-12-16", StartsAt: clock.Now().Add(-3 * time.Minute), Phase: "preparing"}
	w.guilds.Wars.Cities.Territories[0] = model.CityTerritory{Owner: 1, Challenger: 2}
	w.cityWarRunning = true
	for i := 30; i > 0; i-- {
		p, _ := networkedTestPlayer(uint16(i+2), fmt.Sprintf("New%02d", i), 2100, 2100)
		p.Char.GuildID = 2
		g := w.guilds.FindByID(2)
		g.Members = append(g.Members, model.GuildMember{Character: p.Char.Name, Account: p.Account.Name, Rank: model.GuildRankMember})
		w.players[p.Session], w.playersByID[p.ID] = p, p
		claimPlayers(w)
		w.indexPlayerCharacter(p)
		w.updatePlayerSpatial(p)
	}
	w.summonCityFighters()
	settleWrites(w)
	for id := uint16(3); id <= 32; id++ {
		_, ok := w.cityFighters[w.playersByID[id]]
		if ok != (id <= 27) {
			t.Fatalf("city cap or order at %d", id)
		}
	}
	w.npcRoles.NoatumTowers = []warNPCSpawn{{"Tower", 1046, 1690}}
	start := clock.Now().Add(-3 * time.Minute)
	w.guilds.Wars.Castle = model.CastleWarState{Day: "2026-12-16", StartsAt: start, Phase: model.CastleSeal, Owner: 2}
	w.channel = 1
	w.remoteChannels = map[byte]bool{2: true}
	a.X, a.Y = 1046, 1690
	a.Char.Citizenship = 1
	guild := w.guilds.FindByID(1)
	guild.Citizenship = 1
	now := start.Add(16 * time.Minute)
	sample := func(want bool) {
		t.Helper()
		if err := w.sampleNoatumSeal(now); err != nil {
			t.Fatal(err)
		}
		if _, ok := w.noatumSeals[a]; ok != want {
			t.Fatalf("seal admission %v, want %v", ok, want)
		}
		now = now.Add(castleSealInterval)
	}
	sample(true)
	guild.Citizenship = 2
	sample(false)
	w.remoteChannels = nil
	sample(true)
	a.X++
	sample(false)
	a.X--
	w.remoteChannels = map[byte]bool{2: true}
	guild.Citizenship = 1
	a.Char.Citizenship = 2
	sample(false)
}

func TestL18JoinedPlayerAndObserver(t *testing.T) {
	direct, a := guildSelectionFixture(48, 450)
	adaptive, b := guildSelectionFixture(48, 450)
	for _, w := range []*World{direct, adaptive} {
		p := w.playersByID[31]
		p.Char.GuildID, p.Char.GuildRank = 0, 0
		w.playersByID[32].Visible[p.ID] = struct{}{}
		w.playersByID[33].Visible[p.ID] = struct{}{}
		w.playerChallenge = &playerChallengeMatch{seats: map[*Player]challengeSeat{w.playersByID[33]: {id: 33, char: w.playersByID[33].Char}}}
		reserved := w.playersByID[40]
		reserved.Char.GuildID = 0
		w.criticalDisconnects = map[*gameNet.Session]*criticalDisconnect{reserved.Session: {player: reserved}}
	}
	direct.refreshGuildRoster(false)
	adaptive.refreshGuildMembers()
	for _, w := range []*World{direct, adaptive} {
		p := w.playersByID[40]
		if w.pendingGuildRepairs[p] != p.Char {
			t.Fatal("reservation lost")
		}
		delete(w.criticalDisconnects, p.Session)
		w.guilds.FindByID(2).Members[19].Account = "other"
		w.resumeGuildRepairs()
		if p.Char.GuildID != 0 || len(w.pendingGuildRepairs) != 0 {
			t.Fatal("resumed stale membership")
		}
	}
	for i, p := range a {
		q := b[i]
		x, y := readPvPTestPackets(t, p), readPvPTestPackets(t, q)
		want := map[uint16]int{31: 3, 32: 1}[p.ID]
		if len(x) != want || len(y) != want || p.Char.GuildID != q.Char.GuildID || p.Char.GuildRank != q.Char.GuildRank {
			t.Fatalf("player %d packets %d/%d, want %d", p.ID, len(x), len(y), want)
		}
		for j := range x {
			if !bytes.Equal(x[j][4:8], y[j][4:8]) || !bytes.Equal(x[j][12:], y[j][12:]) {
				t.Fatalf("player %d frame %d", p.ID, j)
			}
		}
	}
	adaptive.refreshGuildMembers()
	for _, p := range b {
		if p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("duplicate event republished")
		}
	}
	b[0].Char.Name = "King"
	adaptive.guilds.FindByID(1).Members[0].Character = "King"
	if adaptive.onlineMemberships() != nil {
		t.Fatal("legacy comparison lost")
	}
}

func BenchmarkL18RefreshAndTick(b *testing.B) {
	for _, batch := range []bool{false, true} {
		b.Run(fmt.Sprintf("batch%t", batch), func(b *testing.B) {
			w, ps := guildSelectionFixture(192, 3000)
			w.clock = newFakeClock(time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC))
			w.rng = fixedRNG{}
			w.nextQuestZoneGuard = w.now().Add(time.Hour)
			settleWrites(w)
			w.nextQuestZoneReset = w.nextQuestZoneGuard
			w.nextAutoSave = w.now().Add(accountAutoSaveSliceInterval)
			settleWrites(w)
			durations := make([]time.Duration, 0, 256)
			b.ReportAllocs()
			for b.Loop() {
				p := ps[100+len(durations)%92]
				p.InWorld = !p.InWorld
				claimPlayers(w)
				start := time.Now()
				w.refreshGuildRoster(batch)
				settleWrites(w)
				w.tick()
				settleWrites(w)
				durations = append(durations, time.Since(start))
				if w.shuttingDown {
					b.Fatal("unexpected shutdown")
				}
			}
			slices.Sort(durations)
			b.ReportMetric(float64(durations[(len(durations)-1)*99/100].Nanoseconds()), "p99-ns")
		})
	}
}
