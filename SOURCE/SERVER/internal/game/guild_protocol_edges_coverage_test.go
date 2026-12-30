package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestInviteGuildPacketRejectsProtocolAndStateEdges(t *testing.T) {
	type testCase struct {
		name   string
		setup  func(*World, *Player, *Player, *model.Guild, *[]byte)
		invoke func(*World, *Player, []byte)
	}

	cases := []testCase{
		{
			name: "unknown session",
			invoke: func(w *World, _ *Player, pkt []byte) {
				w.onInviteGuild(nil, pkt)
			},
		},
		{
			name: "short packet",
			setup: func(_ *World, _, _ *Player, _ *model.Guild, pkt *[]byte) {
				*pkt = (*pkt)[:19]
			},
		},
		{
			name: "actor outside world",
			setup: func(_ *World, actor, _ *Player, _ *model.Guild, _ *[]byte) {
				actor.InWorld = false
			},
		},
		{
			name: "actor guild reserved",
			setup: func(w *World, _, _ *Player, _ *model.Guild, _ *[]byte) {
				w.criticalWrites = &criticalPersistenceOwner{queue: &criticalPersistence{guilds: 1}}
			},
		},
		{
			name: "cooldown",
			setup: func(w *World, actor, _ *Player, _ *model.Guild, _ *[]byte) {
				actor.NextGuildInvite = w.now().Add(time.Minute)
			},
		},
		{
			name: "zero target",
			setup: func(_ *World, actor, _ *Player, _ *model.Guild, pkt *[]byte) {
				*pkt = inviteGuildPacket(actor.ID, 0, 0)
			},
		},
		{
			name: "target exceeds wire ID",
			setup: func(_ *World, actor, _ *Player, _ *model.Guild, pkt *[]byte) {
				*pkt = inviteGuildPacket(actor.ID, 1, 0)
				binary.LittleEndian.PutUint32((*pkt)[12:16], 1<<16)
			},
		},
		{
			name: "invite type exceeds supported range",
			setup: func(_ *World, actor, target *Player, _ *model.Guild, pkt *[]byte) {
				*pkt = inviteGuildPacket(actor.ID, target.ID, 4)
			},
		},
		{
			name: "target guild reserved",
			setup: func(w *World, _, target *Player, _ *model.Guild, _ *[]byte) {
				target.Char.GuildID = 2
				w.criticalWrites = &criticalPersistenceOwner{queue: &criticalPersistence{
					guildKeys: map[string]uint64{guildRowKey(store.GuildParticipant{GuildID: 2}): 1},
				}}
			},
		},
		{
			name: "target is offline",
			setup: func(_ *World, _, target *Player, _ *model.Guild, _ *[]byte) {
				target.InWorld = false
			},
		},
		{
			name: "target belongs to another gameplay space",
			setup: func(w *World, _, target *Player, _ *model.Guild, _ *[]byte) {
				if w.itemInstances == nil {
					w.itemInstances = make(map[string]*ItemInstance)
				}
				if w.playerInstance == nil {
					w.playerInstance = make(map[uint16]string)
				}
				w.itemInstances["invite-private"] = &ItemInstance{
					RuntimeID: "invite-private", MemberIDs: []uint16{target.ID},
				}
				w.playerInstance[target.ID] = "invite-private"
			},
		},
		{
			name: "self recruitment",
			setup: func(_ *World, actor, _ *Player, _ *model.Guild, pkt *[]byte) {
				*pkt = inviteGuildPacket(actor.ID, actor.ID, 0)
			},
		},
		{
			name: "actor is not a guild member",
			setup: func(_ *World, actor, _ *Player, guild *model.Guild, _ *[]byte) {
				guild.Members = nil
				actor.Char.GuildID, actor.Char.GuildRank = 0, 0
			},
		},
		{
			name: "ordinary member cannot recruit",
			setup: func(_ *World, actor, _ *Player, guild *model.Guild, _ *[]byte) {
				guild.Members[0].Rank = model.GuildRankMember
				actor.Char.GuildRank = model.GuildRankMember
			},
		},
		{
			name: "subleader cannot assign another subleader",
			setup: func(_ *World, actor, target *Player, guild *model.Guild, pkt *[]byte) {
				guild.Members[0].Rank = model.GuildRankSubFirst
				actor.Char.GuildRank = model.GuildRankSubFirst
				*pkt = inviteGuildPacket(actor.ID, target.ID, 1)
			},
		},
		{
			name: "guild member limit",
			setup: func(_ *World, _, _ *Player, guild *model.Guild, _ *[]byte) {
				members := make([]model.GuildMember, guildMaxMembers)
				members[0] = guild.Members[0]
				for i := 1; i < len(members); i++ {
					members[i].Character = "Member" + string(rune(i))
				}
				guild.Members = members
			},
		},
		{
			name: "subleader slot already occupied",
			setup: func(_ *World, actor, target *Player, guild *model.Guild, pkt *[]byte) {
				guild.Members = append(guild.Members, model.GuildMember{
					Character: "ExistingSub", Rank: model.GuildRankSubFirst,
				})
				*pkt = inviteGuildPacket(actor.ID, target.ID, 1)
			},
		},
		{
			name: "target already has a guild",
			setup: func(_ *World, _, target *Player, guild *model.Guild, _ *[]byte) {
				guild.Members = append(guild.Members, model.GuildMember{
					Character: target.Char.Name, Account: target.Account.Name, Rank: model.GuildRankMember,
				})
				target.Char.GuildID, target.Char.GuildRank = guild.ID, model.GuildRankMember
			},
		},
		{
			name: "different kingdom",
			setup: func(_ *World, actor, target *Player, guild *model.Guild, _ *[]byte) {
				actor.Char.Equip[model.CapeSlot].Index = 545
				target.Char.Equip[model.CapeSlot].Index = 546
				guild.Kingdom = model.KingdomHekalotia
			},
		},
		{
			name: "sunday closure",
			setup: func(w *World, _, _ *Player, _ *model.Guild, _ *[]byte) {
				w.clock = newFakeClock(time.Date(2026, 1, 4, 12, 0, 0, 0, time.UTC))
			},
		},
		{
			name: "insufficient gold",
			setup: func(_ *World, actor, _ *Player, _ *model.Guild, _ *[]byte) {
				actor.Char.Gold = guildInviteCost - 1
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actor, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
			actor.Char.Gold = guildSubInviteCost + 1
			w, st := guildFlowWorld(actor, target)
			w.clock = newFakeClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
			w.guildCommandCreate(actor.Session, actor, "InviteTests")
			settleWrites(w)
			guild := w.guilds.FindByName("InviteTests")
			if guild == nil {
				t.Fatal("guild fixture was not created")
			}
			packet := inviteGuildPacket(actor.ID, target.ID, 0)
			if tc.setup != nil {
				tc.setup(w, actor, target, guild, &packet)
			}
			saves, gold, targetGuild := st.gameSaves, actor.Char.Gold, target.Char.GuildID
			if tc.invoke != nil {
				tc.invoke(w, actor, packet)
			} else {
				w.onInviteGuild(actor.Session, packet)
			}
			if st.gameSaves != saves || actor.Char.Gold != gold || target.Char.GuildID != targetGuild {
				t.Fatalf("rejected invitation changed durable or participant state: saves=%d/%d gold=%d/%d targetGuild=%d/%d",
					st.gameSaves, saves, actor.Char.Gold, gold, target.Char.GuildID, targetGuild)
			}
		})
	}
}

func TestInviteGuildPacketChargesSubleaderCostAndAssignsRank(t *testing.T) {
	actor, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	actor.Char.Gold = guildSubInviteCost + 1_000_000
	w, st := guildFlowWorld(actor, target)
	w.clock = newFakeClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	w.guildCommandCreate(actor.Session, actor, "InviteSubs")
	settleWrites(w)
	guild := w.guilds.FindByName("InviteSubs")
	if guild == nil {
		t.Fatal("guild fixture was not created")
	}
	saves := st.gameSaves
	recruitGuildMember(w, actor, target, 1)
	if target.Char.GuildID != guild.ID || target.Char.GuildRank != model.GuildRankSubFirst ||
		actor.Char.Gold != 1_000_000 || guild.Member(target.Char.Name) == nil || st.gameSaves != saves+1 {
		t.Fatalf("subleader recruitment not applied: target=%d/%d guildMember=%+v gold=%d saves=%d",
			target.Char.GuildID, target.Char.GuildRank, guild.Member(target.Char.Name), actor.Char.Gold, st.gameSaves)
	}
}
