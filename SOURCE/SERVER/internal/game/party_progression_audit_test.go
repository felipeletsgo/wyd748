package game

import (
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestArchOathPublishesOnlyChangedPartyVitals(t *testing.T) {
	for _, tc := range []struct {
		name string
		exp  uint32
		rows bool
	}{{"level-falls", 2_600_000_000, true}, {"level-unchanged", 4_100_000_000, false}} {
		for step := byte(1); step <= archCrystalCount; step++ {
			t.Run(fmt.Sprintf("%s/oath-%d", tc.name, step), func(t *testing.T) {
				actor, _ := networkedTestPlayer(1, "Oath", 2100, 2100)
				nearby, _ := networkedTestPlayer(2, "Near", 2101, 2100)
				far, _ := networkedTestPlayer(3, "Far", 2300, 2100)
				party := &Party{Members: []*Player{nearby, actor, far}}
				for _, p := range party.Members {
					p.Party = party
				}
				w := worldWithNetworkedPlayers(party.Members...)
				itemID := firstArchCrystal + uint16(step) - 1
				w.items = map[uint16]model.ItemDef{itemID: {Index: itemID}}
				w.volatiles.Items = map[uint16]model.VolatileRule{itemID: {Action: "arch_crystal", Consume: true}}
				w.volatiles.ItemCodes = map[uint16]int{itemID: 187}
				actor.Char.Evolution, actor.Char.Exp = "arch", tc.exp
				actor.Char.Score.Level, actor.Char.ArchCrystals = levelForExp(tc.exp), step-1
				actor.Char.Inv[0] = model.Item{Index: itemID, UID: "reserved-oath"}
				w.recalcPlayer(actor.Char)
				before := currentPartyVitals(actor)
				claimCriticalTestPlayers(t, w, actor)
				gate, release := criticalGate(t)
				backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
				queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(queue)
				w.onUseItem(actor.Session, useItemPacket(0, 0))
				write := awaitCriticalWrite(t, backend.entered)
				if len(write.accounts) != 1 {
					t.Fatalf("oath staged %d accounts", len(write.accounts))
				}
				proposed := write.accounts[0].Chars[0]
				if proposed.Exp != tc.exp-archCrystalExpCost || proposed.ArchCrystals != step ||
					proposed.Inv[0].Index != 0 || actor.Char.Exp != tc.exp || currentPartyVitals(actor) != before ||
					nearby.Session.QueuedPacketsForTest() != 0 || far.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("oath was not staged with its public state fenced")
				}
				release()
				w.applyCriticalCompletion(awaitCriticalResult(t, queue))
				if actor.Char.Exp != proposed.Exp || actor.Char.ArchCrystals != step ||
					actor.Char.Inv[0].Index != 0 || (currentPartyVitals(actor) != before) != tc.rows {
					t.Fatal("acknowledged oath has the wrong progression or public vitals")
				}
				for _, viewer := range party.Members {
					if tc.rows {
						checkL11Rows(t, viewer, party, 1)
						continue
					}
					for _, packet := range readPvPTestPackets(t, viewer) {
						if wire.ParseHeader(packet).Type == wire.OpPartyAdd {
							t.Errorf("unchanged oath sent a party row to %d", viewer.ID)
						}
					}
				}
			})
		}
	}
}

func TestInlineArchOathKeepsUnchangedPartyVitalsQuiet(t *testing.T) {
	const exp = 4_100_000_000
	w, actor, session := archComExp(exp, 0)
	peer, _ := networkedTestPlayer(2, "Peer", 2300, 2100)
	party := &Party{Members: []*Player{actor, peer}}
	actor.Party, peer.Party = party, party
	w.recalcPlayer(actor.Char)
	before := currentPartyVitals(actor)
	usarCristal(w, actor, session, firstArchCrystal)
	if actor.Char.Exp != exp-archCrystalExpCost || actor.Char.ArchCrystals != 1 || currentPartyVitals(actor) != before ||
		peer.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("inline oath with unchanged vitals modified the party roster")
	}
}

func TestRuneFloorOverlapPublishesFinalPartyVitals(t *testing.T) {
	w, leader, member, _, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, leader, clock, 4)
	leader.X, leader.Y = 3455, 1310
	member.X, member.Y = 3418, 1300
	effectiveScore(member.Char).MaxHP = 8000
	setPlayerCurHP(member.Char, 8000)
	for _, viewer := range leader.Party.Members {
		drainPackets(viewer)
	}
	w.runeTrackFloorDamage(inst)
	if playerCurHP(member.Char) != 1000 {
		t.Fatalf("four overlapping tiles left HP=%d, want 1000", playerCurHP(member.Char))
	}
	for _, viewer := range leader.Party.Members {
		checkL11Rows(t, viewer, leader.Party, 1)
	}
	w.runeTrackFloorDamage(inst)
	for _, viewer := range leader.Party.Members {
		for _, packet := range readPvPTestPackets(t, viewer) {
			if wire.ParseHeader(packet).Type == wire.OpPartyAdd {
				t.Fatalf("unchanged floor HP sent a party row to %d", viewer.ID)
			}
		}
	}
}

func TestChallengeHazardAndRevivalKeepDistantPartyVitalsCurrent(t *testing.T) {
	actor, session := networkedTestPlayer(1, "Arena", 155, 4019)
	peer, _ := networkedTestPlayer(2, "Peer", 2300, 2100)
	party := &Party{Members: []*Player{peer, actor}}
	actor.Party, peer.Party = party, party
	w := worldWithNetworkedPlayers(party.Members...)
	now := w.now()
	w.playerChallenge = &playerChallengeMatch{
		endsAt: now.Add(3 * time.Minute),
		seats:  map[*Player]challengeSeat{actor: {session: session, char: actor.Char, id: actor.ID, x: 2100, y: 2100}},
	}
	effectiveScore(actor.Char).MaxHP = 8000
	setPlayerCurHP(actor.Char, 8000)
	w.pulseChallengeArena(w.playerChallenge, now)
	if playerCurHP(actor.Char) != 6000 {
		t.Fatal("hazard did not apply to the seated actor")
	}
	checkL11Rows(t, peer, party, 1)

	setPlayerCurHP(actor.Char, 1000)
	w.pulseChallengeArena(w.playerChallenge, now)
	if peer.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("unchanged hazard HP sent a distant party row")
	}

	setPlayerCurHP(actor.Char, 0)
	w.leavePlayerChallenge(actor, true)
	if playerCurHP(actor.Char) != 200 || actor.X != 2100 || actor.Y != 2100 {
		t.Fatal("arena exit did not revive at the recorded origin")
	}
	checkL11Rows(t, peer, party, 1)
}
