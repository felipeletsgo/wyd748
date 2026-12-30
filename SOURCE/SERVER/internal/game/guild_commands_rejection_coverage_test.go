package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func addGuildCoverageLeader(w *World, leader *Player, id uint16, name string, kingdom byte, rank byte) *model.Guild {
	guild := model.Guild{
		ID: id, Name: name, Kingdom: kingdom,
		Members: []model.GuildMember{{
			Character: leader.Char.Name,
			Account:   leader.Account.Name,
			Rank:      rank,
		}},
	}
	w.guilds.Guilds = append(w.guilds.Guilds, guild)
	leader.Char.GuildID, leader.Char.GuildRank = id, rank
	return &w.guilds.Guilds[len(w.guilds.Guilds)-1]
}

func TestGuildCreateRejectsInvalidDuplicateExistingMembershipAndFullRegistry(t *testing.T) {
	tests := []struct {
		name      string
		guildName string
		setup     func(*World, *Player)
	}{
		{name: "invalid name", guildName: "bad!"},
		{name: "already belongs to a guild", guildName: "NewGuild", setup: func(w *World, p *Player) {
			addGuildCoverageLeader(w, p, 1, "Existing", model.KingdomNeutral, model.GuildRankLeader)
		}},
		{name: "duplicate name", guildName: "Existing", setup: func(w *World, _ *Player) {
			w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: 1, Name: "Existing"})
		}},
		{name: "all guild slots occupied", guildName: "NewGuild", setup: func(w *World, _ *Player) {
			for id := uint16(model.MinGuildID); id <= model.MaxGuildID; id++ {
				w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: id, Name: "Existing"})
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			w, st := guildFlowWorld(leader)
			if tc.setup != nil {
				tc.setup(w, leader)
			}
			beforeID, beforeRank, beforeGuilds := leader.Char.GuildID, leader.Char.GuildRank, len(w.guilds.Guilds)

			w.guildCommandCreate(leader.Session, leader, tc.guildName)

			if leader.Char.GuildID != beforeID || leader.Char.GuildRank != beforeRank ||
				len(w.guilds.Guilds) != beforeGuilds || st.gameSaves != 0 {
				t.Fatalf("rejected creation changed state: char=%d/%d guilds=%d saves=%d",
					leader.Char.GuildID, leader.Char.GuildRank, len(w.guilds.Guilds), st.gameSaves)
			}
		})
	}
}

func TestGuildInviteRejectsInvalidActorAndTarget(t *testing.T) {
	tests := []struct {
		name        string
		targetID    uint16
		actorGuild  bool
		actorRank   byte
		inviteType  uint32
		targetCape  uint16
		targetGuild bool
	}{
		{name: "actor is unaffiliated", targetID: 2},
		{name: "actor is not leader", targetID: 2, actorGuild: true, actorRank: model.GuildRankMember},
		{name: "sub-leader recruits a sub-leader", targetID: 2, inviteType: 1, actorGuild: true, actorRank: model.GuildRankSubFirst},
		{name: "actor invites self", targetID: 1, actorGuild: true, actorRank: model.GuildRankLeader},
		{name: "target is offline", targetID: 9, actorGuild: true, actorRank: model.GuildRankLeader},
		{name: "target already belongs to a guild", targetID: 2, actorGuild: true, actorRank: model.GuildRankLeader, targetGuild: true},
		{name: "target belongs to another kingdom", targetID: 2, actorGuild: true, actorRank: model.GuildRankLeader, targetCape: 544},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			target, _ := networkedTestPlayer(2, "Member", 2101, 2100)
			target.Char.Equip[model.CapeSlot].Index = tc.targetCape
			w, st := guildFlowWorld(leader, target)
			w.clock = newFakeClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)) // Monday
			leader.Char.Gold = guildSubInviteCost
			if tc.actorGuild {
				addGuildCoverageLeader(w, leader, 1, "Alpha", model.KingdomNeutral, tc.actorRank)
			}
			if tc.targetGuild {
				addGuildCoverageLeader(w, target, 2, "Beta", model.KingdomNeutral, model.GuildRankLeader)
			}
			w.onInviteGuild(leader.Session, inviteGuildPacket(leader.ID, tc.targetID, tc.inviteType))
			settleWrites(w)
			if target.guildInvitation != nil || leader.guildInvitation != nil || st.gameSaves != 0 || leader.Char.Gold != guildSubInviteCost {
				t.Fatal("a refused recruitment opened a window, saved or charged")
			}
			if leader.Session.QueuedPacketsForTest() != 1 {
				t.Fatal("the recruiter received no refusal")
			}
		})
	}
}

func TestGuildLeaveDissolvesAndRestoresAfterPersistenceFailure(t *testing.T) {
	tests := []struct {
		name         string
		memberLeaves bool
		storeErr     error
		guild        bool
	}{
		{name: "unaffiliated character", guild: false},
		{name: "last member dissolves guild", guild: true},
		{name: "member leave restores on store failure", memberLeaves: true, storeErr: errors.New("database unavailable"), guild: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
			players := []*Player{leader}
			if tc.memberLeaves {
				players = append(players, member)
			}
			w, st := guildFlowWorld(players...)
			st.err = tc.storeErr
			if tc.guild {
				guild := model.Guild{ID: 1, Name: "Alpha", Members: []model.GuildMember{{
					Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader,
				}}}
				leader.Char.GuildID, leader.Char.GuildRank = 1, model.GuildRankLeader
				if tc.memberLeaves {
					guild.Members = append(guild.Members, model.GuildMember{
						Character: member.Char.Name, Account: member.Account.Name, Rank: model.GuildRankMember,
					})
					member.Char.GuildID, member.Char.GuildRank = 1, model.GuildRankMember
				}
				w.guilds.Guilds = []model.Guild{guild}
			}
			actor := leader
			if tc.memberLeaves {
				actor = member
			}

			w.guildCommandLeave(actor.Session, actor, "")
			settleWrites(w)

			if !tc.guild {
				if actor.Char.GuildID != 0 || st.gameSaves != 0 {
					t.Fatalf("unaffiliated leave changed state: guild=%d saves=%d", actor.Char.GuildID, st.gameSaves)
				}
				return
			}
			if tc.storeErr != nil {
				current := w.guilds.FindByID(1)
				if current == nil || len(current.Members) != 2 || actor.Char.GuildID != 1 || st.gameSaves != 1 {
					t.Fatalf("failed leave did not restore membership: guild=%+v actor=%d saves=%d", current, actor.Char.GuildID, st.gameSaves)
				}
				return
			}
			if tc.memberLeaves {
				current := w.guilds.FindByID(1)
				if current == nil || current.Member(member.Char.Name) != nil || member.Char.GuildID != 0 ||
					leader.Char.GuildID != 1 || st.gameSaves != 1 {
					t.Fatalf("member leave changed wrong state: guild=%+v member=%d leader=%d saves=%d",
						current, member.Char.GuildID, leader.Char.GuildID, st.gameSaves)
				}
				return
			}
			if w.guilds.FindByID(1) != nil || actor.Char.GuildID != 0 || st.gameSaves != 1 {
				t.Fatalf("last leave did not dissolve guild: guild=%+v actor=%d saves=%d",
					w.guilds.FindByID(1), actor.Char.GuildID, st.gameSaves)
			}
		})
	}
}

func TestGuildSubLeaderRejectsInvalidPromotionRequests(t *testing.T) {
	tests := []struct {
		name       string
		argument   string
		actorGuild bool
		actorRank  byte
		target     bool
		membership bool
		targetRank byte
		fullRanks  bool
		storeErr   error
	}{
		{name: "empty target", actorGuild: true, actorRank: model.GuildRankLeader},
		{name: "actor is unaffiliated", argument: "Member", target: true},
		{name: "actor is not leader", argument: "Member", actorGuild: true, actorRank: model.GuildRankMember, target: true},
		{name: "target is offline", argument: "Offline", actorGuild: true, actorRank: model.GuildRankLeader},
		{name: "target is not a guild member", argument: "Member", actorGuild: true, actorRank: model.GuildRankLeader, target: true},
		{name: "target already has a rank", argument: "Member", actorGuild: true, actorRank: model.GuildRankLeader, target: true, membership: true, targetRank: model.GuildRankSubFirst},
		{name: "all sub-leader ranks are occupied", argument: "Member", actorGuild: true, actorRank: model.GuildRankLeader, target: true, membership: true, fullRanks: true},
		{name: "persistence failure restores rank", argument: "Member", actorGuild: true, actorRank: model.GuildRankLeader, target: true, membership: true, storeErr: errors.New("database unavailable")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			var target *Player
			players := []*Player{leader}
			if tc.target {
				target, _ = networkedTestPlayer(2, "Member", 2101, 2100)
				players = append(players, target)
			}
			w, st := guildFlowWorld(players...)
			st.err = tc.storeErr
			if tc.actorGuild {
				addGuildCoverageLeader(w, leader, 1, "Alpha", model.KingdomNeutral, tc.actorRank)
			}
			if tc.membership {
				guild := w.guilds.FindByID(1)
				guild.Members = append(guild.Members, model.GuildMember{
					Character: target.Char.Name, Account: target.Account.Name, Rank: tc.targetRank,
				})
				target.Char.GuildID, target.Char.GuildRank = 1, tc.targetRank
			}
			if tc.fullRanks {
				guild := w.guilds.FindByID(1)
				for rank := model.GuildRankSubFirst; rank <= model.GuildRankSubLast; rank++ {
					guild.Members = append(guild.Members, model.GuildMember{Character: string(rune('A' + rank)), Rank: byte(rank)})
				}
			}
			beforeRank := byte(0)
			if target != nil {
				beforeRank = target.Char.GuildRank
			}

			w.guildCommandSubLeader(leader.Session, leader, tc.argument)
			settleWrites(w)

			if target != nil && target.Char.GuildRank != beforeRank {
				t.Fatalf("rejected promotion changed character rank: got %d, want %d", target.Char.GuildRank, beforeRank)
			}
			if tc.membership {
				member := w.guilds.FindByID(1).Member(target.Char.Name)
				if member == nil || member.Rank != beforeRank {
					t.Fatalf("rejected promotion changed registry rank: %+v", member)
				}
			}
			wantSaves := 0
			if tc.storeErr != nil {
				wantSaves = 1
			}
			if st.gameSaves != wantSaves {
				t.Fatalf("save calls = %d, want %d", st.gameSaves, wantSaves)
			}
		})
	}
}

func TestGuildDeprivateRejectsInvalidPacketContextAndTargets(t *testing.T) {
	tests := []struct {
		name       string
		actorGuild bool
		target     bool
		targetID   uint16
		member     bool
		targetRank byte
	}{
		{name: "actor has no guild", target: true, targetID: 2},
		{name: "target is not connected", actorGuild: true, targetID: 99},
		{name: "actor targets self", actorGuild: true, targetID: 1},
		{name: "target is not a guild member", actorGuild: true, target: true, targetID: 2},
		{name: "peer rank cannot be expelled", actorGuild: true, target: true, targetID: 2, member: true, targetRank: model.GuildRankLeader},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			players := []*Player{leader}
			var target *Player
			if tc.target {
				target, _ = networkedTestPlayer(2, "Member", 2101, 2100)
				players = append(players, target)
			}
			w, st := guildFlowWorld(players...)
			var guild *model.Guild
			if tc.actorGuild {
				guild = addGuildCoverageLeader(w, leader, 1, "Alpha", model.KingdomNeutral, model.GuildRankLeader)
			}
			if tc.member {
				guild.Members = append(guild.Members, model.GuildMember{
					Character: target.Char.Name, Account: target.Account.Name, Rank: tc.targetRank,
				})
				target.Char.GuildID, target.Char.GuildRank = 1, tc.targetRank
			}
			beforeMembers := 0
			if guild != nil {
				beforeMembers = len(guild.Members)
			}
			packet := make([]byte, 16)
			binary.LittleEndian.PutUint32(packet[12:16], uint32(tc.targetID))

			w.onGuildDeprivate(leader.Session, packet)
			settleWrites(w)

			if guild != nil && len(w.guilds.FindByID(1).Members) != beforeMembers {
				t.Fatalf("rejected deprivate changed guild members: %+v", w.guilds.FindByID(1).Members)
			}
			if target != nil && tc.member && target.Char.GuildID != 1 {
				t.Fatalf("rejected deprivate changed target membership: %d", target.Char.GuildID)
			}
			if st.gameSaves != 0 {
				t.Fatalf("rejected deprivate saved %d times", st.gameSaves)
			}
		})
	}
	world := newZoneTestWorld()
	unmapped, _ := networkedTestPlayer(77, "NotMapped", 2100, 2100)
	world.onGuildDeprivate(unmapped.Session, nil)
	world.onGuildDeprivate(unmapped.Session, make([]byte, 15))
}
