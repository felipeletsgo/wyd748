package game

import (
	"time"

	"wydgo/internal/model"
)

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

func (p *Player) setGuildInvitation(guild *model.Guild, until time.Time) {
	p.GuildInviteFrom, p.GuildInviteUntil = guild.ID, until
	p.guildInviteInstance = incarnationOf(guild)
}

func (p *Player) clearGuildInvitation() {
	p.GuildInviteFrom, p.GuildInviteUntil = 0, time.Time{}
	p.guildInviteInstance = guildIncarnation{}
}

// Call after a committed dissolution or a peer refresh replaces the guild.
func (w *World) clearGuildInvitations(id uint16) {
	for _, channel := range w.channelWorlds() {
		for _, p := range channel.players {
			// Keep retained participant fields stable until acknowledgement.
			// An accept after release still checks the current incarnation.
			if p != nil && p.GuildInviteFrom == id && !channel.criticalPlayerReserved(p) {
				p.clearGuildInvitation()
			}
		}
	}
}
