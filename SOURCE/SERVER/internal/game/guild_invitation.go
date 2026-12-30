package game

import (
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// guildInviteTTL follows party invitations: forgotten invitations must expire.
const guildInviteTTL = 30 * time.Second

type guildIncarnation struct {
	token     string
	name      string
	createdAt time.Time
}

func incarnationOf(guild *model.Guild) guildIncarnation {
	if guild.Incarnation != "" {
		return guildIncarnation{token: guild.Incarnation}
	}
	// Guilds created before incarnation tokens keep their existing identity.
	return guildIncarnation{name: model.NormalizeGuildName(guild.Name), createdAt: guild.CreatedAt.UTC()}
}

// guildInvitation is one recruitment that waits for the answer of the invited
// player. It binds the recruiter session and the guild incarnation.
type guildInvitation struct {
	id        uint64
	recruiter *Player
	// recruiterID is the ID in the window. The recruiter can leave the world.
	recruiterID uint16
	character   *model.Char
	guildID     uint16
	guildName   string
	instance    guildIncarnation
	inviteType  uint32
	until       time.Time
}

func (p *Player) pendingGuildInvitation(now time.Time) *guildInvitation {
	if p.guildInvitation != nil && !now.Before(p.guildInvitation.until) {
		p.guildInvitation = nil
	}
	return p.guildInvitation
}

// offerGuildInvitation opens the confirmation window of the invited player.
// The recruiter pays only after the acceptance.
func (w *World) offerGuildInvitation(p, target *Player, guild *model.Guild, inviteType uint32) {
	if pending := target.pendingGuildInvitation(w.now()); pending != nil && pending.recruiter != p {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Player_Is_Answering_Another_Guild")))
		return
	}
	w.nextGuildInvitation++
	invitation := &guildInvitation{
		id: w.nextGuildInvitation, recruiter: p, recruiterID: p.ID, character: p.Char, guildID: guild.ID, guildName: guild.Name,
		instance: incarnationOf(guild), inviteType: inviteType, until: w.now().Add(guildInviteTTL),
	}
	if !target.Session.TrySendOptional(0, wire.GuildInvitation(p.ID, invitation.id, guild.Name, p.Char.Name)) {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_NN_Not_Connected")))
		return
	}
	target.guildInvitation = invitation
	p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Invitation_Sent_S", target.Char.Name)))
	log.Printf("[#%d] GUILD invitation %d %q -> %q (guild %d, type %d)",
		p.Session.ID, invitation.id, p.Char.Name, target.Char.Name, guild.ID, inviteType)
}

// onGuildInvitationReply settles the answer of the invited player. It checks
// the recruitment again because both players can change while the window waits.
func (w *World) onGuildInvitationReply(s *net.Session, pkt []byte) {
	target := w.players[s]
	if target == nil || s.IsClosed() || !target.InWorld || target.Char == nil || target.Account == nil ||
		target.PersistencePoisoned || wire.ParseHeader(pkt).ID != target.ID {
		return
	}
	answer, recruiterID, id, ok := wire.ParseGuildInvitationReply(pkt)
	if !ok || w.criticalPlayerReserved(target) {
		return
	}
	invitation := target.pendingGuildInvitation(w.now())
	if invitation == nil || invitation.id != id || invitation.recruiterID != recruiterID {
		if answer == wire.GuildInvitationAccept {
			s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Have_No_Valid_Guild_Invitation")))
		}
		return
	}
	p := invitation.recruiter
	present := p.Session != nil && !p.Session.IsClosed() && w.players[p.Session] == p && p.InWorld && p.Char == invitation.character
	if answer != wire.GuildInvitationAccept {
		target.guildInvitation = nil
		if present {
			key := "_WG_S_Refused_Guild_Invitation"
			if answer == wire.GuildInvitationBusy {
				key = "_WG_S_Is_Busy_Now"
			}
			p.Session.Send(wire.MessagePanel(w.msgFor(p, key, target.Char.Name)))
		}
		return
	}
	if !present || p.Account == nil || p.PersistencePoisoned {
		target.guildInvitation = nil
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Have_No_Valid_Guild_Invitation")))
		return
	}
	if w.criticalGuildMutationReserved(target, p) {
		// Another write holds one of the players or a guild. The answer closed
		// the window, so open it again for the same invitation.
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Guild_Persistence_Unavailable_Try_Again_Later")))
		s.TrySendOptional(0, wire.GuildInvitation(recruiterID, id, invitation.guildName, p.Char.Name))
		return
	}
	target.guildInvitation = nil
	recruitment, reason := w.checkGuildRecruitment(p, target, invitation.inviteType)
	if reason == "" && incarnationOf(recruitment.guild) != invitation.instance {
		reason = w.msgFor(p, "_WG_Guild_No_Longer_Exists")
	}
	if reason != "" {
		p.Session.Send(wire.MessagePanel(reason))
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Have_No_Valid_Guild_Invitation")))
		return
	}
	w.settleGuildRecruitment(p, target, recruitment)
}
