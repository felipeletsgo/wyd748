package game

import (
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestValidateLegacyUxmalConfigRejectsIncompleteDefinitions(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*World)
	}{
		{name: "missing template", mutate: func(w *World) { w.uxmal = nil }},
		{name: "unsupported version", mutate: func(w *World) { w.uxmal.Uxmal.Version = 758 }},
		{name: "wrong state machine", mutate: func(w *World) { w.uxmal.StateMachine = "other" }},
		{name: "entry NPC is hostile", mutate: func(w *World) { w.uxmal.Uxmal.NPC = "RoomMob" }},
		{name: "missing entry NPC", mutate: func(w *World) { w.npcs = nil }},
		{name: "zero ticket", mutate: func(w *World) { w.uxmal.Uxmal.TicketItem = 0 }},
		{name: "no entry areas", mutate: func(w *World) { w.uxmal.Uxmal.EntryAreas = nil }},
		{name: "zero entry coordinate", mutate: func(w *World) { w.uxmal.Uxmal.EntryAreas[0].MinX = 0 }},
		{name: "not seven rooms", mutate: func(w *World) { w.uxmal.Stages = w.uxmal.Stages[:6] }},
		{name: "incomplete stage", mutate: func(w *World) { w.uxmal.Stages[0].AreaRadius = 0 }},
		{name: "stage has no monsters", mutate: func(w *World) { w.uxmal.Stages[0].Spawns = nil }},
		{name: "blocked stage spawn", mutate: func(w *World) {
			stage := w.uxmal.Stages[0]
			blockInstanceTicketTerrain(w, stage.SpawnX, stage.SpawnY)
		}},
		{name: "invalid party limit", mutate: func(w *World) {
			w.uxmal.Uxmal.RoomPositions[1] = append(w.uxmal.Uxmal.RoomPositions[1], model.VolatileDestination{X: 3400, Y: 1680})
			w.uxmal.Uxmal.MaxParties[1] = 4
		}},
		{name: "not enough party slots", mutate: func(w *World) { w.uxmal.Uxmal.RoomPositions[0] = w.uxmal.Uxmal.RoomPositions[0][:1] }},
		{name: "empty required slot", mutate: func(w *World) { w.uxmal.Uxmal.RoomPositions[0][0].X = 0 }},
		{name: "blocked party slot", mutate: func(w *World) {
			position := w.uxmal.Uxmal.RoomPositions[0][1]
			blockInstanceTicketTerrain(w, position.X, position.Y)
		}},
		{name: "no room runes", mutate: func(w *World) { w.uxmal.Uxmal.Runes[0] = nil }},
		{name: "empty rune", mutate: func(w *World) { w.uxmal.Uxmal.Runes[0][0] = 0 }},
		{name: "negative ticket refinement", mutate: func(w *World) { w.uxmal.Uxmal.TicketNextSanc[0] = -1 }},
		{name: "invalid hostile template", mutate: func(w *World) { w.uxmal.Stages[0].Spawns[0].Count = 0 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, _, _, _, _ := uxmalTestWorld()
			test.mutate(w)
			if err := w.validateUxmalConfig(); err == nil {
				t.Fatal("invalid Rune Track configuration was accepted")
			}
		})
	}
}

func TestValidateRuneTrackRejectsEachGeneratorInvariant(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*model.VolatileUxmal)
	}{
		{name: "unsupported version", mutate: func(cfg *model.VolatileUxmal) { cfg.Version = 758 }},
		{name: "generator label outside the track", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].Label = 0 }},
		{name: "duplicate generator label", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[1].Label = cfg.Generators[0].Label }},
		{name: "empty generator population", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].MaxNumMob = 0 }},
		{name: "negative minimum group", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].MinGroup = -1 }},
		{name: "maximum group below minimum", mutate: func(cfg *model.VolatileUxmal) {
			cfg.Generators[0].MinGroup = 2
			cfg.Generators[0].MaxGroup = 1
		}},
		{name: "missing generator route", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].Segments[0].X = 0 }},
		{name: "missing leader template", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].Leader = "MissingRuneNPC" }},
		{name: "missing follower template", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators[0].Follower = "MissingRuneNPC" }},
		{name: "less than 327 generators", mutate: func(cfg *model.VolatileUxmal) { cfg.Generators = cfg.Generators[:326] }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, _, _, _, _ := runeTrackTestWorld(t)
			cfg := cfgCopy(*w.uxmal)
			w.uxmal = &cfg
			test.mutate(w.uxmal.Uxmal)
			if err := w.validateUxmalConfig(); err == nil {
				t.Fatal("invalid Rune Track generator was accepted")
			}
		})
	}
}

func TestStartLegacyUxmalRejectsAdmissionWithoutConsumingTicket(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*World, *Player, *Player, *fakeClock)
	}{
		{name: "closed schedule", setup: func(_ *World, _ *Player, _ *Player, clock *fakeClock) {
			clock.Advance(4 * time.Minute)
		}},
		{name: "leader outside entrance", setup: func(_ *World, leader, _ *Player, _ *fakeClock) {
			leader.X, leader.Y = 2100, 2100
		}},
		{name: "leader is not first in party", setup: func(_ *World, leader, member *Player, _ *fakeClock) {
			leader.Party.Members[0], leader.Party.Members[1] = member, leader
		}},
		{name: "party exceeds configured size", setup: func(_ *World, leader, member *Player, _ *fakeClock) {
			party := leader.Party
			for id := uint16(3); id <= 14; id++ {
				extra, _ := networkedTestPlayer(id, "Extra"+string(rune('A'+id)), 3282, 1680)
				extra.Party = party
				party.Members = append(party.Members, extra)
			}
			_ = member
		}},
		{name: "leader is already in an instance", setup: func(w *World, leader, _ *Player, _ *fakeClock) {
			w.itemInstances["already-inside"] = &ItemInstance{RuntimeID: "already-inside", MemberIDs: []uint16{leader.ID}}
		}},
		{name: "ticket missing", setup: func(_ *World, leader, _ *Player, _ *fakeClock) {
			leader.Char.Inv[0] = model.Item{}
		}},
		{name: "party member is already in an instance", setup: func(w *World, _, member *Player, _ *fakeClock) {
			w.itemInstances["member-inside"] = &ItemInstance{RuntimeID: "member-inside", MemberIDs: []uint16{member.ID}}
		}},
		{name: "all party slots are occupied", setup: func(w *World, _, _ *Player, _ *fakeClock) {
			w.itemInstances["uxmal:0:0"] = &ItemInstance{RuntimeID: "uxmal:0:0"}
			w.itemInstances["uxmal:0:1"] = &ItemInstance{RuntimeID: "uxmal:0:1"}
		}},
		{name: "room stage missing", setup: func(w *World, _, _ *Player, _ *fakeClock) {
			w.uxmal.Stages = nil
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, leader, member, st, clock := uxmalTestWorld()
			if test.setup != nil {
				test.setup(w, leader, member, clock)
			}
			item, leaderX, leaderY, memberX, memberY := leader.Char.Inv[0], leader.X, leader.Y, member.X, member.Y
			instances, saves := len(w.itemInstances), st.gameSaves
			w.startUxmal(leader.Session, leader)
			if leader.Char.Inv[0] != item || leader.X != leaderX || leader.Y != leaderY ||
				member.X != memberX || member.Y != memberY || len(w.itemInstances) != instances || st.gameSaves != saves {
				t.Fatal("rejected Rune Track admission consumed a ticket, moved a player or persisted a room")
			}
		})
	}
}

func TestStartUxmalIgnoresMissingRequestContext(t *testing.T) {
	w, leader, _, _, _ := uxmalTestWorld()
	w.startUxmal(nil, leader)
	w.startUxmal(leader.Session, nil)
	leader.Char = nil
	w.startUxmal(leader.Session, leader)
	w.uxmal = nil
	w.startUxmal(leader.Session, leader)
}

func TestGrantRuneRewardsRejectsInvalidParticipantsAndItems(t *testing.T) {
	tests := []struct {
		name      string
		memberIDs []uint16
		runes     []uint16
		setup     func(*World, *Player, *Player)
	}{
		{name: "no runes", memberIDs: []uint16{1}, setup: func(_ *World, _ *Player, _ *Player) {}},
		{name: "duplicate member", memberIDs: []uint16{1, 1}, runes: []uint16{7001}, setup: func(_ *World, _ *Player, _ *Player) {}},
		{name: "missing member", memberIDs: []uint16{99}, runes: []uint16{7001}, setup: func(_ *World, _ *Player, _ *Player) {}},
		{name: "member outside world", memberIDs: []uint16{1}, runes: []uint16{7001}, setup: func(_ *World, leader, _ *Player) { leader.InWorld = false }},
		{name: "member missing character", memberIDs: []uint16{1}, runes: []uint16{7001}, setup: func(_ *World, leader, _ *Player) { leader.Char = nil }},
		{name: "member missing account", memberIDs: []uint16{1}, runes: []uint16{7001}, setup: func(_ *World, leader, _ *Player) { leader.Account = nil }},
		{name: "leader absent from reward members", memberIDs: []uint16{2}, runes: []uint16{7001}, setup: func(_ *World, _ *Player, _ *Player) {}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, leader, member, st, clock := uxmalTestWorld()
			if test.setup != nil {
				test.setup(w, leader, member)
			}
			inst := &ItemInstance{RuntimeID: "uxmal:0:0", LeaderID: leader.ID,
				MemberIDs: []uint16{leader.ID}, UxmalRoom: 6, Remaining: 1}
			var before model.Char
			if leader.Char != nil {
				before = cloneCharacterState(leader.Char)
			}
			if w.grantRuneRewards(inst, clock.Now(), test.memberIDs, leader.ID, test.runes, 0, func() { inst.RewardGranted = true }) {
				t.Fatal("invalid Rune Track reward was accepted")
			}
			if st.gameSaves != 0 || inst.RewardGranted || inst.Remaining != 1 {
				t.Fatal("rejected Rune Track reward changed persistence or instance state")
			}
			if leader.Char != nil && !reflect.DeepEqual(*leader.Char, before) {
				t.Fatal("rejected Rune Track reward changed the leader")
			}
		})
	}
}

func TestGrantRuneRewardsCapsGoldAtCharacterLimit(t *testing.T) {
	w, leader, _, st, clock := uxmalTestWorld()
	leader.Char.Gold = maxCharacterGold - 10
	inst := &ItemInstance{RuntimeID: "uxmal:6:0", LeaderID: leader.ID,
		MemberIDs: []uint16{leader.ID}, UxmalRoom: 6, Remaining: 1}
	completed := false
	if !w.grantRuneRewards(inst, clock.Now(), []uint16{leader.ID}, leader.ID, []uint16{7001}, 25,
		func() { completed = true; inst.RewardGranted = true }) {
		t.Fatal("valid Rune Track reward was rejected")
	}
	if leader.Char.Gold != maxCharacterGold || !completed || st.gameSaves != 1 || !inst.RewardGranted {
		t.Fatalf("reward settlement: gold=%d completed=%t saves=%d rewarded=%t",
			leader.Char.Gold, completed, st.gameSaves, inst.RewardGranted)
	}
}

func TestGrantRuneRewardsRollsBackInvalidChainedTicket(t *testing.T) {
	w, leader, _, st, clock := uxmalTestWorld()
	w.uxmal.Uxmal.TicketNextSanc[0] = 99
	inst := &ItemInstance{RuntimeID: "uxmal:0:0", LeaderID: leader.ID,
		MemberIDs: []uint16{leader.ID}, UxmalRoom: 0, Remaining: 1}
	before := cloneCharacterState(leader.Char)
	if w.grantRuneRewards(inst, clock.Now(), []uint16{leader.ID}, leader.ID, []uint16{7001}, 0,
		func() { inst.RewardGranted = true }) {
		t.Fatal("invalid chained ticket refinement was accepted")
	}
	if !reflect.DeepEqual(*leader.Char, before) || st.gameSaves != 0 || inst.RewardGranted || inst.Remaining != 1 {
		t.Fatal("invalid chained ticket left a partial Rune Track reward")
	}
}
