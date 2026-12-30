package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

type guildFlowStore struct {
	craftStore
	gameSaves int
	snapshots []*model.InstanceStateSnapshot
	// durable is a copy of the guild registry of the last successful save:
	// what a restart would load.
	durable *model.GuildRegistry
}

func cloneGuildRegistry(r *model.GuildRegistry) *model.GuildRegistry {
	clone := &model.GuildRegistry{Version: r.Version, Wars: r.Wars.Clone()}
	clone.Guilds = append([]model.Guild(nil), r.Guilds...)
	return clone
}

func (s *guildFlowStore) LoadGuilds() (*model.GuildRegistry, error) {
	if s.durable != nil {
		return cloneGuildRegistry(s.durable), nil
	}
	return &model.GuildRegistry{Version: model.GuildRegistryVersion}, nil
}

func (s *guildFlowStore) SaveGameState(guilds *model.GuildRegistry, _ ...*model.Account) error {
	s.gameSaves++
	if s.err == nil && guilds != nil {
		s.durable = cloneGuildRegistry(guilds)
	}
	return s.err
}

func (s *guildFlowStore) SaveGameStateWithInstanceState(_ *model.GuildRegistry,
	snapshot *model.InstanceStateSnapshot, _ ...*model.Account) error {
	if snapshot != nil {
		s.snapshots = append(s.snapshots, snapshot)
	}
	// Keep the historical assertions meaningful: opening/joining a room is a
	// gameplay transaction, while a reward-only commit is counted as the
	// account save. Production still performs one atomic PostgreSQL commit.
	rewardOnly := snapshot != nil && len(snapshot.Instances) > 0
	if rewardOnly {
		for _, inst := range snapshot.Instances {
			if !inst.RewardGranted {
				rewardOnly = false
				break
			}
		}
	}
	if rewardOnly {
		s.saves++
	} else {
		s.gameSaves++
	}
	return s.err
}

func guildFlowWorld(players ...*Player) (*World, *guildFlowStore) {
	w := worldWithNetworkedPlayers(players...)
	for _, p := range players {
		if p.Char.Citizenship == 0 {
			p.Char.Citizenship = 1 // Guild founders must be citizens.
		}
	}
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion}
	st := &guildFlowStore{}
	w.store = st
	return w, st
}

func TestGuildCreateInviteAcceptChatPromoteAndExpel(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
	w, st := guildFlowWorld(leader, member)

	w.guildCommandCreate(leader.Session, leader, "Alpha")
	settleWrites(w)
	guild := w.guilds.FindByName("Alpha")
	if guild == nil || leader.Char.GuildID != guild.ID ||
		leader.Char.GuildRank != model.GuildRankLeader || st.gameSaves != 1 {
		t.Fatalf("wrong guild creation: guild=%+v char=%d/%d saves=%d",
			guild, leader.Char.GuildID, leader.Char.GuildRank, st.gameSaves)
	}

	w.clock = newFakeClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)) // Monday
	leader.Char.Gold = guildInviteCost
	recruitGuildMember(w, leader, member, 0)
	if member.Char.GuildID != guild.ID || guild.Member(member.Char.Name) == nil || st.gameSaves != 2 {
		t.Fatalf("wrong acceptance: charGuild=%d members=%d saves=%d",
			member.Char.GuildID, len(guild.Members), st.gameSaves)
	}

	before := member.Session.QueuedPacketsForTest()
	w.sendGuildChat(leader, "-hello")
	if member.Session.QueuedPacketsForTest() != before+1 {
		t.Fatal("guild chat did not reach the member")
	}

	w.guildCommandSubLeader(leader.Session, leader, member.Char.Name)
	settleWrites(w)
	if member.Char.GuildRank != model.GuildRankSubFirst ||
		guild.Member(member.Char.Name).Rank != model.GuildRankSubFirst {
		t.Fatalf("promotion did not sync character and registry: %d/%d",
			member.Char.GuildRank, guild.Member(member.Char.Name).Rank)
	}

	deprivate := make([]byte, 16)
	binary.LittleEndian.PutUint32(deprivate[12:16], uint32(member.ID))
	w.onGuildDeprivate(leader.Session, deprivate)
	settleWrites(w)
	if member.Char.GuildID != 0 || guild.Member(member.Char.Name) != nil {
		t.Fatal("expulsion did not remove the member")
	}
}

func TestGuildCommandExpelUsesAuthoritativeHierarchy(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
	w, st := guildFlowWorld(leader, member)
	w.guildCommandCreate(leader.Session, leader, "Alpha")
	settleWrites(w)
	guild := w.guilds.FindByName("Alpha")
	guild.Members = append(guild.Members, model.GuildMember{
		Character: member.Char.Name, Rank: model.GuildRankMember,
	})
	member.Char.GuildID = guild.ID
	member.Char.GuildRank = model.GuildRankMember

	w.guildCommandExpel(leader.Session, leader, member.Char.Name)
	settleWrites(w)
	if member.Char.GuildID != 0 || guild.Member(member.Char.Name) != nil ||
		st.gameSaves != 2 {
		t.Fatalf("expulsion: guild=%d member=%+v saves=%d",
			member.Char.GuildID, guild.Member(member.Char.Name), st.gameSaves)
	}
}

func TestGuildCommandExpelRejectsInvalidTargetsAndRollsBack(t *testing.T) {
	tests := []struct {
		name       string
		argument   string
		member     bool
		online     bool
		victimRank byte
		storeErr   error
	}{
		{name: "empty target", argument: ""},
		{name: "actor cannot expel self", argument: "Leader", member: true, online: true, victimRank: model.GuildRankLeader},
		{name: "target is not a member", argument: "Member", online: true, victimRank: model.GuildRankMember},
		{name: "offline member cannot be expelled", argument: "Offline", member: true, victimRank: model.GuildRankMember},
		{name: "peer rank cannot be expelled", argument: "Member", member: true, online: true, victimRank: model.GuildRankLeader},
		{name: "persistence failure restores membership", argument: "Member", member: true, online: true, victimRank: model.GuildRankMember, storeErr: errors.New("database unavailable")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			var players []*Player
			if tc.online {
				member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
				member.Char.GuildID = 1
				member.Char.GuildRank = tc.victimRank
				players = append(players, member)
			}
			w, st := guildFlowWorld(append([]*Player{leader}, players...)...)
			st.err = tc.storeErr
			guild := model.Guild{ID: 1, Name: "Alpha", Members: []model.GuildMember{{
				Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader,
			}}}
			leader.Char.GuildID, leader.Char.GuildRank = guild.ID, model.GuildRankLeader
			if tc.member {
				character := tc.argument
				if tc.online {
					character = "Member"
				}
				guild.Members = append(guild.Members, model.GuildMember{
					Character: character, Account: "MemberAccount", Rank: tc.victimRank,
				})
			}
			w.guilds.Guilds = []model.Guild{guild}

			w.guildCommandExpel(leader.Session, leader, tc.argument)
			settleWrites(w)

			current := w.guilds.FindByID(guild.ID)
			wantSaves := 0
			if tc.storeErr != nil {
				wantSaves = 1
			}
			if current == nil || leader.Char.GuildID != guild.ID ||
				len(current.Members) != len(guild.Members) || st.gameSaves != wantSaves {
				t.Fatalf("rejected expel changed guild state: guild=%+v actor=%d saves=%d", current, leader.Char.GuildID, st.gameSaves)
			}
			if tc.online && tc.member {
				victim := players[0]
				if victim.Char.GuildID != guild.ID || current.Member(victim.Char.Name) == nil {
					t.Fatalf("rejected expel changed victim membership: char=%d member=%+v", victim.Char.GuildID, current.Member(victim.Char.Name))
				}
			}
		})
	}
}

func TestGuildLeavePromotesOldestMember(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
	w, st := guildFlowWorld(leader, member)
	guild := model.Guild{
		ID: 1, Name: "Alpha",
		Members: []model.GuildMember{
			{Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader},
			{Character: member.Char.Name, Account: member.Account.Name, Rank: model.GuildRankMember},
		},
	}
	w.guilds.Guilds = []model.Guild{guild}
	leader.Char.GuildID, leader.Char.GuildRank = 1, model.GuildRankLeader
	member.Char.GuildID, member.Char.GuildRank = 1, model.GuildRankMember

	w.guildCommandLeave(leader.Session, leader, "")
	settleWrites(w)
	current := w.guilds.FindByID(1)
	if current == nil || leader.Char.GuildID != 0 ||
		member.Char.GuildRank != model.GuildRankLeader ||
		current.Member(member.Char.Name).Rank != model.GuildRankLeader || st.gameSaves != 1 {
		t.Fatalf("wrong succession: guild=%+v leader=%d memberRank=%d saves=%d",
			current, leader.Char.GuildID, member.Char.GuildRank, st.gameSaves)
	}
}

func TestGuildPersistenceFailureRollsBackCreationAndAlliance(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	w, st := guildFlowWorld(leader)
	st.err = errors.New("disk full")

	w.guildCommandCreate(leader.Session, leader, "Alpha")
	settleWrites(w)
	if len(w.guilds.Guilds) != 0 || leader.Char.GuildID != 0 {
		t.Fatal("a failed guild creation did not restore the state")
	}

	st.err = nil
	w.guilds.Guilds = []model.Guild{
		{ID: 1, Name: "Alpha", Members: []model.GuildMember{{
			Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader,
		}}},
		{ID: 2, Name: "Beta", Members: []model.GuildMember{{
			Character: "Other", Account: "OtherAccount", Rank: model.GuildRankLeader,
		}}},
	}
	leader.Char.GuildID, leader.Char.GuildRank = 1, model.GuildRankLeader
	ally := make([]byte, 20)
	binary.LittleEndian.PutUint32(ally[12:16], 1)
	binary.LittleEndian.PutUint32(ally[16:20], 2)
	w.onGuildAlly(leader.Session, ally)
	settleWrites(w)
	if w.guilds.FindByID(1).Ally != 2 {
		t.Fatal("a valid alliance was not applied")
	}

	st.err = errors.New("disk full")
	binary.LittleEndian.PutUint32(ally[16:20], 0)
	w.onGuildAlly(leader.Session, ally)
	settleWrites(w)
	if w.guilds.FindByID(1).Ally != 2 {
		t.Fatal("a failed alliance removal did not restore the snapshot")
	}
}
