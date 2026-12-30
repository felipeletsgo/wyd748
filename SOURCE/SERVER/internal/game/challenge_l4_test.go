package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL4ArenaAllocation(t *testing.T) {
	for a := 1; a <= 110; a++ {
		for b := 1; b <= 110; b++ {
			x, y := challengeQuota(a, b), challengeQuota(b, a)
			if x+y != min(150, min(a, 100)+min(b, 100)) || x < min(75, a) || y < min(75, b) || x > 100 || y > 100 {
				t.Fatalf("seats %d/%d: %d/%d", a, b, x, y)
			}
		}
	}
}
func TestL4ArenaIdentityAndPersistence(t *testing.T) {
	a, sa := networkedTestPlayer(1, "Red", 2100, 2100)
	b, sb := networkedTestPlayer(2, "Blue", 2101, 2100)
	a.Char.UID = "red"
	b.Char.UID = "blue"
	w := worldWithNetworkedPlayers(a, b)
	clock := newFakeClock(time.Unix(1700010000, 0))
	w.clock = clock
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	w.terrain = terrain
	a.show(b.ID)
	w.onPlayerChallenge(sa, wire.StandardParm2(wire.OpPlayerChallenge, a.ID, uint32(b.ID), 3))
	previous := challengeFrame(b.ID, a.ID, 3, b.ChallengeID)
	clock.Advance(playerInviteCooldown)
	w.onPlayerChallenge(sa, wire.StandardParm2(wire.OpPlayerChallenge, a.ID, uint32(b.ID), 0))
	current := challengeFrame(b.ID, a.ID, 0, b.ChallengeID)
	w.onChallengeDecision(sb, previous)
	if w.playerChallenge != nil || b.ChallengeID == 0 {
		t.Fatal("superseded decision")
	}
	w.onChallengeDecision(sb, current)
	if w.playerChallenge == nil || b.ChallengeID != 0 || a.challengeEncounter == 0 || a.challengeEncounter != b.challengeEncounter {
		t.Fatal("invitation mismatch")
	}
	if !setOwnedAffectForPlayerAt(b.Char, a, 20, 137, 1, 4, w.now()) {
		t.Fatal("affect")
	}
	b.Char.Affects[15] = model.Affect{Type: 3, ExpiresAt: w.now().Add(time.Minute)}
	saved := accountPersistenceSnapshot(b.Account)
	state := buildCharState(b, w.now())
	if len(state.Affects) != 1 || state.Affects[0].Type != 3 || saved.Chars[0].Affects[0].Type != 0 || b.Char.Affects[0].Type != 20 {
		t.Fatal("private effect leaked or unrelated buff dropped")
	}
	beforeX, beforeY := b.Char.X, b.Char.Y
	b.X++
	w.syncPublicPosition(b)
	if b.Char.X != beforeX || b.Char.Y != beforeY {
		t.Fatal("public position overwritten")
	}
	clock.Advance(challengeDuration)
	w.freezeChallengeResult(clock.Now())
	m := w.playerChallenge
	before := m.scores
	if !m.terminal || before != [2]uint64{1, 1} {
		t.Fatalf("result %v", before)
	}
	setPlayerCurHP(a.Char, 0)
	w.freezeChallengeResult(clock.Now())
	if before != m.scores {
		t.Fatal("terminal score changed")
	}
	w.tickPlayerChallenge(clock.Now())
	if w.playerChallenge != nil || b.Char.Affects[0].Type != 0 || b.Char.Affects[15].Type != 3 || b.challengeEncounter != 0 {
		t.Fatal("boundary cleanup")
	}
}
func TestL4ArenaHeldPublicTiles(t *testing.T) {
	w, _, a, b, _ := scheduledWarWorld(t, "2026-09-13 20:06")
	a.X, a.Y = 147, 4045
	w.playerChallenge = &playerChallengeMatch{seats: map[*Player]challengeSeat{a: {session: a.Session, char: a.Char, id: a.ID, x: 2100, y: 2100}}, terminal: true}
	w.criticalTeleportTiles = map[criticalTeleportTile]*Player{}
	home := homeCityZones[playerHomeCity(a.Char)]
	for x := min(2100, home.returnX) - 3; x <= max(2100, home.returnX+14)+3; x++ {
		for y := min(2100, home.returnY) - 3; y <= max(2100, home.returnY+14)+3; y++ {
			w.criticalTeleportTiles[criticalTile(x, y, "")] = b
		}
	}
	w.tickPlayerChallenge(w.now())
	if _, ok := w.challengeSeat(a); !ok || a.X != 147 {
		t.Fatal("reserved public landing")
	}
	delete(w.criticalTeleportTiles, criticalTile(2100, 2100, ""))
	w.tickPlayerChallenge(w.now())
	if w.playerChallenge != nil || a.X != 2100 || a.Y != 2100 {
		t.Fatal("pending return")
	}
}

func TestChallengeDeadlineKeepsWinnerThroughPostgresQuarantine(t *testing.T) {
	w, winner, pg, proxy, _ := commitLossWorld(t)
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	w.terrain = terrain
	winner.Char.Score.Level = 80
	applyScore(winner.Char)
	peer, _ := networkedTestPlayer(2, "ArenaPeer", 2101, 2100)
	w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
	w.updatePlayerSpatial(peer)
	claimCriticalTestPlayers(t, w, peer)
	decision := &challengeDecision{inviter: winner, target: peer, mode: 1, deadline: clock.Now().Add(playerChallengeTTL)}
	if reason := w.startPlayerChallenge(decision); reason != "" || w.playerChallenge == nil {
		t.Fatalf("could not start weighted challenge: %s", reason)
	}
	match := w.playerChallenge
	winnerStart, peerStart := match.seats[winner], match.seats[peer]
	wantScore := [2]uint64{uint64(playerLevel(peer.Char)), uint64(playerLevel(winner.Char))}
	if wantScore[0] == 0 || wantScore[1] <= wantScore[0] {
		t.Fatalf("fixture requires two living sides and a higher-scoring winner: %v", wantScore)
	}
	drainPlayerPackets(peer)
	initialPeerGold := peer.Char.Gold
	winner.Char.Gold = 9876
	proxy.arm(cutAfterAndIsolateDB, winner.Account.Name)
	if err := w.queueAccountAutoSave(winner, clock.Now()); err != nil {
		t.Fatal(err)
	}
	clock.Advance(match.endsAt.Sub(clock.Now()))
	// Deliver persistence before the arena tick, as the World can at cutoff.
	settleCritical(t, w)
	if !match.terminal || match.scores != wantScore || proxy.cuts.Load() != 1 ||
		!winner.PersistencePoisoned || !winner.Session.IsClosed() || len(w.criticalQuarantineXID) != 1 {
		t.Fatalf("cutoff did not preserve both sides before quarantine: score=%v want=%v", match.scores, wantScore)
	}
	w.onDisconnect(winner.Session)
	w.tickPlayerChallenge(clock.Now())
	if w.playerChallenge != nil || peer.Session.IsClosed() || peer.challengeEncounter != 0 ||
		peer.X != peerStart.x || peer.Y != peerStart.y || peer.Char.Gold != initialPeerGold {
		t.Fatal("the healthy participant did not return at the first settlement tick")
	}
	if !w.criticalAccountReserved(winner.Account.Name) || w.players[winner.Session] != winner {
		t.Fatal("the unresolved winner's account lost its fence or retained identity")
	}

	proxy.refuse.Store(false)
	w.checkQuarantinedCommits(clock.Now())
	select {
	case cmd := <-w.commands:
		w.handle(cmd)
	case <-time.After(10 * time.Second):
		t.Fatal("quarantine status was not delivered")
	}
	if w.criticalAccountReserved(winner.Account.Name) || w.players[winner.Session] != nil || match.scores != wantScore {
		t.Fatal("verified commit did not release the winner's account or preserve the score")
	}
	loaded, err := pg.LoadAccount(winner.Account.Name)
	if err != nil || loaded == nil || loaded.Chars[0].Gold != 9876 ||
		loaded.Chars[0].X != winnerStart.x || loaded.Chars[0].Y != winnerStart.y {
		t.Fatalf("verified commit did not retain the saved gold and public origin: %v", err)
	}

	w.tickPlayerChallenge(clock.Now())
	wantNotice := wire.MessagePanel(w.msgFor(peer, "_WG_Player_Challenge_Winner", winner.Char.Name))
	notices := 0
	for _, packet := range readPvPTestPackets(t, peer) {
		if wire.ParseHeader(packet).Type != wire.OpMessagePanel {
			continue
		}
		if !bytes.Equal(packet[12:], wantNotice[12:]) {
			t.Fatalf("unexpected arena notice: %q", packet[12:])
		}
		notices++
	}
	if notices != 1 {
		t.Fatalf("the peer received %d winner announcements, want one", notices)
	}
}

func TestArenaCorpseRetirementBeforeReturn(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	for delayed := 0; delayed < 4; delayed++ {
		group := make([]*Player, 4)
		m := &playerChallengeMatch{terminal: true, seats: make(map[*Player]challengeSeat)}
		for i := range group {
			p, session := networkedTestPlayer(uint16(i+1), "Arena", uint16(155+i), 4045)
			group[i] = p
			m.seats[p] = challengeSeat{session: session, char: p.Char, id: p.ID, x: uint16(2100 + i), y: 2100}
			if i < 2 {
				setPlayerCurHP(p.Char, 0)
			}
			p.PersistencePoisoned = i == delayed
		}
		w := worldWithNetworkedPlayers(group...)
		w.terrain, w.playerChallenge = terrain, m
		for _, p := range group {
			for _, q := range group {
				if p != q {
					p.show(q.ID)
				}
			}
		}
		w.tickPlayerChallenge(w.now())
		if len(m.seats) != 1 {
			t.Fatalf("expected one delayed return, got %d", len(m.seats))
		}
		group[delayed].PersistencePoisoned = false
		w.tickPlayerChallenge(w.now())
		if w.playerChallenge != nil {
			t.Fatal("return remained pending")
		}
		for _, p := range group {
			retired, created := map[uint16]bool{}, map[uint16]bool{}
			for _, packet := range readPvPTestPackets(t, p) {
				h := wire.ParseHeader(packet)
				id := h.ID
				if h.Type == wire.OpCreateMob {
					id = binary.LittleEndian.Uint16(packet[16:])
				}
				if id == p.ID || id < 1 || id > 2 {
					continue
				}
				switch h.Type {
				case wire.OpRemoveMob:
					if retired[id] || binary.LittleEndian.Uint32(packet[12:]) != 3 {
						t.Fatalf("observer %d invalid removal %d", p.ID, id)
					}
					retired[id] = true
				case wire.OpCreateMob:
					created[id] = true
					if !retired[id] {
						t.Fatalf("observer %d saw %d before retirement", p.ID, id)
					}
				}
			}
			for _, dead := range group[:2] {
				if dead != p && (!retired[dead.ID] || !created[dead.ID] || !p.hasVisible(dead.ID) || playerCurHP(dead.Char) == 0) {
					t.Fatalf("observer %d (%d,%d) return %d (%d,%d) retired=%v created=%v visible=%v hp=%d pending=%v", p.ID, p.X, p.Y, dead.ID, dead.X, dead.Y, retired, created, p.Visible, playerCurHP(dead.Char), p.sceneIncomplete)
				}
			}
		}
	}
}
