package game

import (
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
)

func runeTrackRegistrationWorld(t *testing.T) (*World, *Player, *Player, *fakeClock) {
	t.Helper()
	w, leader, member, _, clock := uxmalTestWorld()
	w.uxmal.Uxmal.Version = 759
	leader.Char.UID = "00000000-0000-0000-0000-000000000101"
	member.Char.UID = "00000000-0000-0000-0000-000000000102"
	claimPlayers(w)
	w.indexPlayerCharacter(leader)
	settleWrites(w)
	w.indexPlayerCharacter(member)
	settleWrites(w)
	return w, leader, member, clock
}

func TestRuneTrackRegistrationRejectsInvalidAdmission(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*World, *Player, *Player, *fakeClock)
	}{
		{name: "whole instance write reserved", setup: func(w *World, _, _ *Player, _ *fakeClock) {
			w.criticalWrites = newCriticalPersistenceOwner(&criticalPersistence{instances: 1})
		}},
		{name: "leader account reserved", setup: func(w *World, p, _ *Player, _ *fakeClock) {
			w.criticalWrites = newCriticalPersistenceOwner(&criticalPersistence{failedAccounts: map[string]uint64{accountSessionKey(p.Account.Name): 1}})
		}},
		{name: "closed scheduled window", setup: func(_ *World, _, _ *Player, clock *fakeClock) {
			clock.current = time.Date(2026, 1, 1, 12, 21, 0, 0, time.UTC)
		}},
		{name: "midnight closure", setup: func(_ *World, _, _ *Player, clock *fakeClock) {
			clock.current = time.Date(2026, 1, 2, 0, 16, 0, 0, time.UTC)
		}},
		{name: "daily closure", setup: func(_ *World, _, _ *Player, clock *fakeClock) {
			clock.current = time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
		}},
		{name: "not party leader", setup: func(_ *World, p, member *Player, _ *fakeClock) {
			p.Party.Members = []*Player{member, p}
		}},
		{name: "fewer than two living members", setup: func(_ *World, p, _ *Player, _ *fakeClock) {
			p.Party = &Party{Members: []*Player{p}}
		}},
		{name: "party exceeds maximum", setup: func(_ *World, p, member *Player, _ *fakeClock) {
			members := []*Player{p, member}
			for id := 3; id <= maxPartyMembers+1; id++ {
				extra, _ := networkedTestPlayer(uint16(id), fmt.Sprintf("Member%d", id), 3281, 1680)
				extra.Char.UID = fmt.Sprintf("extra-%d", id)
				members = append(members, extra)
			}
			party := &Party{Members: members}
			for _, player := range members {
				player.Party = party
			}
		}},
		{name: "member identity missing", setup: func(_ *World, _, member *Player, _ *fakeClock) {
			member.Char.UID = ""
		}},
		{name: "member account missing", setup: func(_ *World, _, member *Player, _ *fakeClock) {
			member.Account = nil
		}},
		{name: "member already in another instance", setup: func(w *World, _, member *Player, _ *fakeClock) {
			w.itemInstances["occupied"] = &ItemInstance{RuntimeID: "occupied", MemberIDs: []uint16{member.ID}}
		}},
		{name: "member already registered", setup: func(w *World, _, member *Player, _ *fakeClock) {
			w.itemInstances["registered"] = &ItemInstance{RuntimeID: "registered", RuneTrack: &runeTrackRuntime{
				Parties: []runeTrackParty{{Members: []runeTrackMember{runeTrackRef(member)}}},
			}}
		}},
		{name: "ticket missing", setup: func(_ *World, p, _ *Player, _ *fakeClock) {
			p.Char.Inv[0] = model.Item{}
		}},
		{name: "ticket refinement outside rooms", setup: func(_ *World, p, _ *Player, _ *fakeClock) {
			if !setItemSanc(&p.Char.Inv[0], 7) {
				t.Fatal("could not prepare invalid test ticket")
			}
		}},
		{name: "room already running", setup: func(w *World, _, _ *Player, _ *fakeClock) {
			w.itemInstances["uxmal:0"] = &ItemInstance{RuntimeID: "uxmal:0", State: "combat", RuneTrack: &runeTrackRuntime{}}
		}},
		{name: "room at capacity", setup: func(w *World, _, _ *Player, _ *fakeClock) {
			groups := make([]runeTrackParty, w.uxmal.Uxmal.MaxParties[0])
			for i := range groups {
				groups[i].Members = []runeTrackMember{{ID: uint16(20 + i), UID: fmt.Sprintf("other-%d", i)}}
			}
			w.itemInstances["uxmal:0"] = &ItemInstance{RuntimeID: "uxmal:0", State: "entry",
				RuneTrack: &runeTrackRuntime{Parties: groups}}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, leader, member, clock := runeTrackRegistrationWorld(t)
			test.setup(w, leader, member, clock)
			ticket := leader.Char.Inv[0]
			w.startUxmal(leader.Session, leader)
			if leader.Char.Inv[0] != ticket {
				t.Fatal("rejected registration consumed the ticket")
			}
			if w.playerRuntimeInstanceID(leader.ID) != "" {
				t.Fatal("rejected registration moved the leader into a room")
			}
		})
	}
}
