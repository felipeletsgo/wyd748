package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

type runeTrackSettlementStore struct{ *criticalInstanceRowsTestStore }

func (s *runeTrackSettlementStore) SaveAccounts(accounts ...*model.Account) error {
	return s.record(criticalWrite{accounts: accounts})
}

func startTwoRuneTrackParties(t *testing.T, room int) (*World, *Player, *Player, *ItemInstance, *fakeClock) {
	t.Helper()
	w, leader, _, _, clock := runeTrackTestWorld(t)
	peer, _ := networkedTestPlayer(3, "PeerLeader", 3280, 1681)
	member, _ := networkedTestPlayer(4, "PeerMember", 3281, 1681)
	peer.Char.UID, member.Char.UID = "peer-leader", "peer-member"
	claimPlayers(w)
	party := &Party{Members: []*Player{peer, member}}
	peer.Party, member.Party = party, party
	for _, p := range party.Members {
		w.players[p.Session], w.playersByID[p.ID] = p, p
		claimPlayers(w)
		w.indexPlayerCharacter(p)
		settleWrites(w)
		w.updatePlayerSpatial(p)
		settleWrites(w)
	}
	for _, p := range []*Player{leader, peer} {
		p.Char.Inv[0] = model.Item{Index: 5134}
		setItemSanc(&p.Char.Inv[0], room)
		w.startUxmal(p.Session, p)
		settleWrites(w)
	}
	inst := w.itemInstances[fmt.Sprintf("uxmal:%d", room)]
	clock.Advance(4 * time.Minute)
	w.tickItemInstances(clock.Now())
	settleWrites(w)
	clock.Advance(31 * time.Second)
	w.tickItemInstances(clock.Now())
	settleWrites(w)
	if inst == nil || inst.State != "combat" || len(inst.RuneTrack.Parties) != 2 {
		t.Fatal("fixture did not start combat with two parties")
	}
	return w, leader, peer, inst, clock
}

func TestRuneTrackBlockedPartyDoesNotStopRoom(t *testing.T) {
	w, _, peer, inst, clock := startTwoRuneTrackParties(t, 4)
	blocked := [2]uint16{3351, 1335}
	w.terrain = model.TerrainMap{Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells)}
	for y := int(blocked[1]) - 4; y <= int(blocked[1])+4; y++ {
		for x := int(blocked[0]) - 4; x <= int(blocked[0])+4; x++ {
			w.terrain.Height[y*model.TerrainWidth+x] = model.TerrainBlockedByte
		}
	}
	inst.RuneTrack.Parties[0].Destination = blocked
	inst.RuneTrack.Parties[1].PendingReward = true
	ticks := inst.RuneTrack.Ticks
	clock.Advance(time.Second)
	tickRoomsNow(w, clock.Now())
	if inst.RuneTrack.Parties[0].Destination != blocked || !inst.RuneTrack.Parties[1].Rewarded ||
		!slices.Contains(w.uxmal.Uxmal.Runes[4], peer.Char.Inv[0].Index) || inst.RuneTrack.Ticks != ticks+1 {
		t.Fatal("blocked arrival stopped the peer reward or room population tick")
	}
	clock.Advance(inst.RuneTrack.Start.Add(15 * time.Minute).Sub(clock.Now()))
	tickRoomsNow(w, clock.Now())
	if w.itemInstances[inst.RuntimeID] != nil || w.playerRuntimeInstanceID(peer.ID) != "" {
		t.Fatal("expired combat movement stopped room cleanup")
	}
}

func TestRuneTrackRejectedWritesRotatePartiesAndPopulation(t *testing.T) {
	w, leader, peer, inst, clock := startTwoRuneTrackParties(t, 4)
	for i := range inst.RuneTrack.Parties {
		party := &inst.RuneTrack.Parties[i]
		party.PendingReward = true
		claimCriticalTestPlayers(t, w, w.runeTrackMembers(inst, party)...)
	}
	backend := &criticalTestStore{entered: make(chan criticalWrite, 2), failure: criticalCertifiedRejection(t)}
	rows := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}}
	q := newCriticalTestQueue(t, rows, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	rejectParty := func(leader *Player) {
		t.Helper()
		proposal := awaitCriticalWrite(t, backend.entered)
		if len(proposal.accounts) != 2 || !slices.ContainsFunc(proposal.accounts, func(a *model.Account) bool {
			return a.Name == leader.Account.Name
		}) {
			t.Fatal("an earlier party blocked the next eligible party's write")
		}
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
		if w.shuttingDown {
			t.Fatal("certified rejection should leave both parties eligible for retry")
		}
	}
	ticks := inst.RuneTrack.Ticks
	clock.Advance(time.Second)
	w.tickItemInstances(clock.Now())
	rejectParty(leader)
	clock.Advance(500 * time.Millisecond)
	w.tickItemInstances(clock.Now())
	if inst.RuneTrack.Ticks != ticks+1 || len(q.pending) > 0 {
		t.Fatal("rejected write blocked the deferred population update")
	}
	clock.Advance(500 * time.Millisecond)
	w.tickItemInstances(clock.Now())
	rejectParty(peer)
}

func TestRuneTrackRabbitProgressStopsBeforeAndAfterRewardAck(t *testing.T) {
	w, leader, peer, inst, clock := startTwoRuneTrackParties(t, 6)
	w.rng = zeroRNG{}
	groups := [][]*Player{w.runeTrackMembers(inst, &inst.RuneTrack.Parties[0]), w.runeTrackMembers(inst, &inst.RuneTrack.Parties[1])}
	for _, members := range groups {
		if len(members) != 2 {
			t.Fatal("fixture requires two members per party")
		}
		for _, p := range members {
			drainPackets(p)
		}
	}
	checkProgress := func(first, second string) {
		t.Helper()
		for index, members := range groups {
			for _, p := range members {
				var progress []string
				for _, packet := range readPvPTestPackets(t, p) {
					if header := wire.ParseHeader(packet); header.Type == wire.OpMessagePanel {
						message := strings.TrimRight(string(packet[12:]), "\x00")
						if strings.Contains(message, " / ") {
							progress = append(progress, message)
						}
					}
				}
				want := [2]string{first, second}[index]
				if want == "" && len(progress) != 0 || want != "" && (len(progress) != 1 || progress[0] != w.trFor(p, want)) {
					t.Fatalf("unexpected progress for %s: %q, want %q", p.Char.Name, progress, want)
				}
			}
		}
	}
	tick := func() {
		clock.Advance(time.Second)
		w.tickItemInstances(clock.Now())
	}
	inst.RuneTrack.Targets = [3]int{1, 0, 100}
	inst.RuneTrack.Collected = [3]int{0, 17, 0}
	tick()
	checkProgress("Rune Track: 0 / 1", "")
	inst.RuneTrack.Targets[1] = 55
	tick()
	checkProgress("Rune Track: 0 / 1", "Rune Track: 17 / 55")
	finishRuneMob(t, w, inst, leader, 5784, clock.Now())
	finishRuneMob(t, w, inst, leader, 5776, clock.Now())
	if !inst.RuneTrack.ObjectiveWon || !inst.RuneTrack.Parties[0].PendingReward || inst.RuneTrack.Parties[1].PendingReward {
		t.Fatal("Rabbit King did not settle in favor of the winning party")
	}
	gain := inst.RuneTrack.Parties[0].Gold
	leaderGold, peerGold := leader.Char.Gold, peer.Char.Gold
	claimCriticalTestPlayers(t, w, groups[0]...)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	rows := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}}
	queue := newCriticalTestQueue(t, rows, 1, 2)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	tick()
	awaitCriticalWrite(t, backend.entered)
	tick()
	checkProgress("", "")
	if gain == 0 || leader.Char.Gold != leaderGold || peer.Char.Gold != peerGold {
		t.Fatal("Rabbit King prize escaped the pending write")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	completedTicks := inst.RuneTrack.Ticks
	for range 2 {
		tick()
		checkProgress("", "")
	}
	if inst.RuneTrack.Ticks <= completedTicks || !inst.RuneTrack.Parties[0].Rewarded || inst.RuneTrack.Parties[1].Rewarded ||
		leader.Char.Gold != leaderGold+gain || peer.Char.Gold != peerGold || len(queue.pending) != 0 {
		t.Fatal("room did not resume population updates after settling the correct prize once")
	}
}

func TestRuneTrackObjectiveUsesLethalHitBeforeDeadline(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection"} {
		t.Run(outcome, func(t *testing.T) {
			w, leader, member, _, clock := runeTrackTestWorld(t)
			inst := enterRuneTrack(t, w, leader, clock, 2)
			claimCriticalTestPlayers(t, w, leader, member)
			clock.Advance(15*time.Minute - time.Millisecond)
			w.tickItemInstances(clock.Now())
			boss := runeMob(t, w, inst, 5798)
			hp := boss.HP
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
			if outcome == "rejection" {
				backend.failure = criticalCertifiedRejection(t)
			}
			rows := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}}
			q := newCriticalTestQueue(t, &runeTrackSettlementStore{rows}, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			w.killMobState(leader, boss, hp, hp)
			if write := awaitCriticalWrite(t, backend.entered); write.instances != nil || !w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceWholeReserved() {
				t.Fatal("kill must hold only its room through the account write")
			}
			clock.Advance(time.Millisecond)
			w.tickItemInstances(clock.Now())
			if inst.RuneTrack.Settled || w.mobsByID[boss.ID] != boss || inst.RuneTrack.Parties[0].PendingReward {
				t.Fatal("settlement advanced while the lethal hit was unconfirmed")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if outcome == "rejection" {
				if boss.Dead || boss.HP != hp || inst.RuneTrack.Parties[0].PendingReward || w.shuttingDown {
					t.Fatal("certified rejection did not restore the boss without granting the objective")
				}
				if w.criticalInstanceRuntimeReserved(inst.RuntimeID) || !w.criticalKillParticipantsReserved(leader, boss) {
					t.Fatal("combat reopened at the cutoff after the kill reservation was released")
				}
			} else if !inst.RuneTrack.Parties[0].PendingReward || w.mobsByID[boss.ID] != nil {
				t.Fatal("confirmed pre-cutoff kill did not award its objective after the cutoff")
			}
			w.tickItemInstances(clock.Now())
			if outcome == "commit" {
				write := awaitCriticalWrite(t, backend.entered)
				if inst.RuneTrack.Settled || len(write.accounts) != 0 || len(write.instances.HellGateRewards) != 2 {
					t.Fatal("room must stay open until both awards are saved")
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				w.tickItemInstances(clock.Now())
			}
			if !inst.RuneTrack.Settled || (len(w.runeTrackRewards) == 2) != (outcome == "commit") {
				t.Fatal("settlement should close with awards for the confirmed objective only")
			}
			awaitCriticalWrite(t, backend.entered)
		})
	}
}
