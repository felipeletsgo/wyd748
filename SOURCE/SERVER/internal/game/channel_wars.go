package game

import "wydgo/internal/model"

// Both multi-channel topologies apply the citizenship policy. The legacy
// single-channel world retains its existing admission rules.
func (w *World) channelWarEligible(p *Player) bool {
	if p == nil || p.Char == nil {
		return false
	}
	if w.cluster == nil && len(w.remoteChannels) == 0 {
		return true
	}
	return w.warGuildOf(p) != nil
}

// warGuildOf resolves canonical membership and applies channel citizenship.
func (w *World) warGuildOf(p *Player) *model.Guild {
	if p == nil || p.Char == nil {
		return nil
	}
	guild, member := w.guildOf(p.Char)
	if guild == nil || member == nil {
		return nil
	}
	if w.cluster == nil && len(w.remoteChannels) == 0 ||
		w.channel != 0 && guild.Citizenship == w.channel && p.Char.Citizenship == w.channel {
		return guild
	}
	return nil
}
