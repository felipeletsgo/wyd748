package game

import (
	"errors"
	"testing"
	"time"
)

func TestGuildInvitationAcrossCoHostedChannels(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "FirstLeader", 2100, 2100)
	replacement, _ := networkedTestPlayer(2, "SecondLeader", 2100, 2100)
	guest, _ := networkedTestPlayer(1, "GuildGuest", 2100, 2100)
	issuer, backend := guildFlowWorld(leader, replacement)
	recipient, _ := guildFlowWorld(guest)
	recipient.guilds, recipient.store = issuer.guilds, backend
	issuer.channel, recipient.channel = 1, 2
	cluster := &ChannelCluster{worlds: []*World{issuer, recipient}}
	issuer.cluster, recipient.cluster = cluster, cluster
	clock := newFakeClock(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	issuer.clock, recipient.clock = clock, clock

	issuer.guildCommandCreate(leader.Session, leader, "FirstGuild")
	id := leader.Char.GuildID
	issuer.guildCommandInvite(leader.Session, leader, guest.Char.Name)
	if id == 0 || guest.GuildInviteFrom != id {
		t.Fatal("the cross-channel invitation was not issued")
	}
	backend.err = errors.New("reject guild dissolution")
	issuer.guildCommandLeave(leader.Session, leader, "")
	if guest.GuildInviteFrom != id || issuer.guilds.FindByID(id) == nil {
		t.Fatal("a rejected dissolution invalidated the invitation")
	}
	backend.err = nil
	issuer.guildCommandLeave(leader.Session, leader, "")
	issuer.guildCommandCreate(replacement.Session, replacement, "SecondGuild")
	if replacement.Char.GuildID != id {
		t.Fatalf("replacement guild ID = %d, want reuse of %d", replacement.Char.GuildID, id)
	}
	clearedOnDissolution := guest.GuildInviteFrom == 0
	recipient.guildCommandAccept(guest.Session, guest, "")
	if guest.Char.GuildID != 0 || issuer.guilds.FindByID(id).Member(guest.Char.Name) != nil {
		t.Fatal("the old invitation joined the replacement guild")
	}
	if !clearedOnDissolution {
		t.Fatal("a committed dissolution retained the pending invitation")
	}
	issuer.guildCommandInvite(replacement.Session, replacement, guest.Char.Name)
	recipient.guildCommandAccept(guest.Session, guest, "")
	if guest.Char.GuildID != id || backend.durable.FindByID(id).Member(guest.Char.Name) == nil {
		t.Fatal("an invitation issued by the replacement guild did not commit")
	}
}
