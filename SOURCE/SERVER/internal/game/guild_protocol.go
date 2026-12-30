package game

import (
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	guildInviteCooldown = 2 * time.Second
	guildInviteCost     = uint32(4_000_000)
	guildSubInviteCost  = uint32(100_000_000)
	guildMaxMembers     = 64_000
)

// onRecruitFee quotes common recruitment. Promotion uses the free subcreate command.
func (w *World) onRecruitFee(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || p.PersistencePoisoned || len(pkt) != 24 ||
		wire.ParseHeader(pkt).ID != p.ID || pkt[12] != 1 || pkt[13] != 0 ||
		binary.LittleEndian.Uint32(pkt[16:]) == 0 || binary.LittleEndian.Uint32(pkt[20:]) != 0 {
		return
	}
	_, member := w.guildOf(p.Char)
	if member == nil || member.Rank != model.GuildRankLeader && !model.IsSubLeader(member.Rank) {
		return
	}
	target := w.playerByID(binary.LittleEndian.Uint16(pkt[14:]))
	if target == nil || target == p || !target.InWorld || target.Char == nil || target.Session == nil ||
		target.Session.IsClosed() || !p.hasVisible(target.ID) || !inView(p.X, p.Y, target.X, target.Y) ||
		!w.playersShareGameplaySpace(p, target) {
		return
	}
	quote := wire.Build(wire.OpRecruitFee, wire.SceneField, 24)
	copy(quote[12:20], pkt[12:20])
	binary.LittleEndian.PutUint32(quote[20:], guildInviteCost)
	s.Send(quote)
}

// onInviteGuild handles MSG_STANDARDPARM2/0x3D5 from client 7.48. The native
// server recruits at once. This server asks the invited player first (0xE7C).
func (w *World) onInviteGuild(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || len(pkt) != 20 {
		return
	}
	if w.criticalGuildMutationReserved(p) {
		return
	}
	header := wire.ParseHeader(pkt)
	if header.ID != p.ID {
		w.recordSecurityViolation(s, wire.OpInviteGuild, "recruiter ID does not match session")
		return
	}
	now := w.now()
	if !p.NextGuildInvite.IsZero() && now.Before(p.NextGuildInvite) {
		s.Send(wire.MessagePanel(w.msg("_WG_Wait_Before_Trying_Another_Recruitment")))
		return
	}
	targetIDRaw := binary.LittleEndian.Uint32(pkt[12:16])
	inviteType := binary.LittleEndian.Uint32(pkt[16:20])
	if targetIDRaw == 0 || targetIDRaw > uint32(^uint16(0)) || inviteType > model.MaxGuildSubLeaders {
		w.recordSecurityViolation(s, wire.OpInviteGuild, "invalid recruitment target or type")
		return
	}
	target := w.playerByID(uint16(targetIDRaw))
	if w.criticalGuildMutationReserved(target) {
		return
	}
	p.NextGuildInvite = now.Add(guildInviteCooldown)
	recruitment, reason := w.checkGuildRecruitment(p, target, inviteType)
	if reason != "" {
		s.Send(wire.MessagePanel(reason))
		return
	}
	w.offerGuildInvitation(p, target, recruitment.guild, inviteType)
}

type guildRecruitment struct {
	guild      *model.Guild
	inviteType uint32
	rank       byte
	cost       uint32
}

// checkGuildRecruitment returns the refusal text for the recruiter, or an
// empty text. The offer and the acceptance use the same rules.
func (w *World) checkGuildRecruitment(p, target *Player, inviteType uint32) (guildRecruitment, string) {
	refuse := func(key string, args ...any) (guildRecruitment, string) {
		return guildRecruitment{}, w.msgFor(p, key, args...)
	}
	if target == nil || !target.InWorld || target.Char == nil || target.Account == nil || target.Session == nil ||
		target.Session.IsClosed() || !w.playersShareGameplaySpace(p, target) {
		return refuse("_NN_Not_Connected")
	}
	if target == p {
		return refuse("_WG_Cannot_Recruit_Yourself")
	}
	guild, actorMember := w.guildOf(p.Char)
	if guild == nil || actorMember == nil || actorMember.Rank == model.GuildRankMember {
		return refuse("_WG_Only_Guild_Leader_Or_Sub_Leader")
	}
	if inviteType != 0 && actorMember.Rank != model.GuildRankLeader {
		return refuse("_WG_Only_Guild_Leader_Can_Use_Recruitment")
	}
	if len(guild.Members) >= guildMaxMembers {
		return refuse("_WG_Guild_Has_Reached_Its_Member_Limit")
	}
	rank, rankFree := guildInviteRank(guild, inviteType)
	if !rankFree {
		return refuse("_WG_Sub_Leader_Slot_D_Already_Taken", inviteType)
	}
	if existing, _ := w.guildOf(target.Char); existing != nil || target.Char.GuildID != 0 {
		return refuse("_WG_Player_Already_Belongs_Guild")
	}
	if characterKingdom(p.Char) != characterKingdom(target.Char) || characterKingdom(target.Char) != guild.Kingdom {
		return refuse("_WG_Player_Belongs_Another_Kingdom")
	}
	if w.now().Weekday() == time.Sunday {
		return refuse("_WG_Guild_Recruitment_Unavailable_Sunday")
	}
	cost := guildInviteCost
	if inviteType != 0 {
		cost = guildSubInviteCost
	}
	if p.Char.Gold < cost {
		return refuse("_WG_Need_D_Gold_Recruit", cost)
	}
	return guildRecruitment{guild: guild, inviteType: inviteType, rank: rank, cost: cost}, ""
}

// settleGuildRecruitment charges the recruiter and adds the member in one write.
func (w *World) settleGuildRecruitment(p, target *Player, r guildRecruitment) {
	guild := r.guild
	if err := w.queueGuildJoin(p, target, guild, r.cost, r.inviteType); err != nil {
		for _, player := range [...]*Player{p, target} {
			player.Session.Send(wire.MessagePanel(w.msgFor(player, "_WG_Guild_Persistence_Unavailable_Try_Again_Later")))
		}
		log.Printf("[#%d] ERROR guild recruitment admission: %v", p.Session.ID, err)
	}
}

func (w *World) publishGuildRecruitment(p, target *Player, guildID uint16, name string) {
	w.publishGuildIdentity(target)
	target.Session.Send(wire.MessagePanel(w.msgFor(target, "_WG_Joined_Guild_S", name)))
	p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_S_Joined_Guild", target.Char.Name)))
	w.announceToGuild(guildID, fmt.Sprintf("%s joined the guild.", target.Char.Name), target)
}

// guildInviteRank maps the 0x3D5 InviteType: 0 recruits a member, 1..3
// recruit directly into the Sub1/Sub2/Sub3 slot (ranks 6..8) for the 100M
// leader-only cost. A taken sub-leader slot rejects the recruitment.
func guildInviteRank(guild *model.Guild, inviteType uint32) (byte, bool) {
	if inviteType == 0 {
		return model.GuildRankMember, true
	}
	if guild == nil || inviteType > model.MaxGuildSubLeaders {
		return 0, false
	}
	rank := byte(model.GuildRankSubFirst + inviteType - 1)
	for _, member := range guild.Members {
		if member.Rank == rank {
			return 0, false
		}
	}
	return rank, true
}
