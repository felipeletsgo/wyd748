package game

import (
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func nightmareCoveragePlayer(evolution string, level, tickets uint32, inWorld bool) *Player {
	return &Player{
		Char: &model.Char{
			Evolution:        evolution,
			Score:            &model.Score{Version: model.ScoreVersion, Level: level},
			NightmareTickets: tickets,
		},
		InWorld: inWorld,
	}
}

func TestNightmareEligibleMembersRejectsInvalidAndEmptyInputs(t *testing.T) {
	tests := []struct {
		name    string
		members []*Player
		cfg     *model.VolatileInstance
	}{
		{name: "missing configuration", members: []*Player{nightmareCoveragePlayer("mortal", 100, 0, true)}},
		{name: "unknown tier", members: []*Player{nightmareCoveragePlayer("mortal", 100, 0, true)}, cfg: &model.VolatileInstance{NightmareTier: "easy"}},
		{name: "no active members", members: []*Player{nil, {Char: nil, InWorld: true}, nightmareCoveragePlayer("mortal", 100, 0, false)}, cfg: &model.VolatileInstance{NightmareTier: "normal"}},
		{name: "all followers are blocked", members: []*Player{nightmareCoveragePlayer("mortal", 100, 0, false), nightmareCoveragePlayer("celestial", 180, 0, true)}, cfg: &model.VolatileInstance{NightmareTier: "normal"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			members, err := nightmareEligibleMembers(test.members, test.cfg)
			if !errors.Is(err, errNightmareNoMember) || members != nil {
				t.Fatalf("nightmareEligibleMembers()=(%v, %v), want no eligible member", members, err)
			}
		})
	}
}

func TestNightmareEligibleMembersRejectsBlockedLeader(t *testing.T) {
	tests := []struct {
		name   string
		leader *Player
		tier   string
	}{
		{name: "normal evolution level", leader: nightmareCoveragePlayer("celestial", 180, 2, true), tier: "normal"},
		{name: "arcane leader without ticket", leader: nightmareCoveragePlayer("celestial", 238, 0, true), tier: "arcane"},
		{name: "arcane leader over level limit", leader: nightmareCoveragePlayer("celestial", 239, 1, true), tier: "arcane"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			members, err := nightmareEligibleMembers([]*Player{test.leader}, &model.VolatileInstance{NightmareTier: test.tier})
			if !errors.Is(err, errNightmareLeaderEvolution) || members != nil {
				t.Fatalf("nightmareEligibleMembers()=(%v, %v), want leader rejection", members, err)
			}
		})
	}
}

func TestNightmareEligibleMembersFiltersBlockedFollowers(t *testing.T) {
	leader := nightmareCoveragePlayer("mortal", 100, 0, true)
	highLevel := nightmareCoveragePlayer("celestial", 180, 2, true)
	missingTicket := nightmareCoveragePlayer("subcelestial", 238, 0, true)
	eligibleArcane := nightmareCoveragePlayer("celestial", 238, 1, true)

	got, err := nightmareEligibleMembers([]*Player{leader, nil, {Char: nil, InWorld: true},
		nightmareCoveragePlayer("mortal", 100, 0, false), highLevel},
		&model.VolatileInstance{NightmareTier: "normal"})
	if err != nil || len(got) != 1 || got[0] != leader {
		t.Fatalf("normal eligible members = %v, %v; want only leader", got, err)
	}

	got, err = nightmareEligibleMembers([]*Player{eligibleArcane, missingTicket}, &model.VolatileInstance{NightmareTier: "arcane"})
	if err != nil || len(got) != 1 || got[0] != eligibleArcane {
		t.Fatalf("arcane eligible members = %v, %v; want ticketed leader only", got, err)
	}
}

func TestNightmarePartyRunKeySkipsInvalidAndExpiredWindows(t *testing.T) {
	now := time.Date(2026, time.January, 2, 12, 20, 30, 0, time.UTC)
	cfg := &model.VolatileInstance{
		ID: "nightmare-edge", PartyRunLimit: 2,
		Schedule: []model.VolatileInstanceWindow{
			{StartMinute: -1, DurationSeconds: 30},
			{StartMinute: 60, DurationSeconds: 30},
			{StartMinute: 10, DurationSeconds: 0},
			{StartMinute: 10, DurationSeconds: 5},
		},
	}
	if key := nightmarePartyRunKey(cfg, now); key != "" {
		t.Fatalf("expired or invalid windows produced key %q", key)
	}
	if key, allowed := (inlineWorld(&World{})).nightmarePartyRunAllowed(cfg, "party", now); key != "" || !allowed {
		t.Fatalf("inactive party window=(%q, %v), want empty and allowed", key, allowed)
	}
}

func TestNightmarePartyRunKeyUsesInstanceOrSharedGroupWithoutSchedule(t *testing.T) {
	now := time.Date(2026, time.January, 2, 12, 20, 30, 0, time.UTC)
	cfg := &model.VolatileInstance{ID: "nightmare-edge", PartyRunLimit: 2}
	if got := nightmarePartyRunKey(cfg, now); got != "nightmare-edge" {
		t.Fatalf("unscheduled run key = %q, want instance ID", got)
	}
	cfg.SharedGroup = "  nightmare-shared  "
	if got := nightmarePartyRunKey(cfg, now); got != "nightmare-shared" {
		t.Fatalf("shared run key = %q, want trimmed shared group", got)
	}
	cfg.PartyRunLimit = 0
	if got := nightmarePartyRunKey(cfg, now); got != "" {
		t.Fatalf("disabled run limit key = %q, want empty", got)
	}
}

func TestMaterializeItemRejectsInvalidStoredIdentity(t *testing.T) {
	tests := []struct {
		name string
		item model.Item
	}{
		{name: "identity on empty item", item: model.Item{UID: "11111111111141118111111111111111"}},
		{name: "activation on empty item", item: model.Item{ActivatedUnix: 1}},
		{name: "expiry on empty item", item: model.Item{ExpiresUnix: 1}},
		{name: "short UID", item: model.Item{Index: 400, UID: "short"}},
		{name: "non-hex UID", item: model.Item{Index: 400, UID: strings.Repeat("g", model.ItemUIDHexLength)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item, err := materializeItem(test.item)
			if err == nil || item != (model.Item{}) {
				t.Fatalf("materializeItem()=(%+v, %v), want an empty result and validation error", item, err)
			}
		})
	}
}
