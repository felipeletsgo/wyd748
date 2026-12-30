package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// holdGuildInvitation records an invitation without its packets.
func holdGuildInvitation(w *World, p, target *Player, inviteType uint32) {
	guild, _ := w.guildOf(p.Char)
	settleWrites(w)
	w.nextGuildInvitation++
	target.guildInvitation = &guildInvitation{id: w.nextGuildInvitation, recruiter: p, recruiterID: p.ID, character: p.Char, guildID: guild.ID, guildName: guild.Name,
		instance: incarnationOf(guild), inviteType: inviteType, until: w.now().Add(guildInviteTTL)}
	settleWrites(w)
}

func guildInvitationReply(playerID, recruiterID uint16, id uint64, answer byte) []byte {
	b := make([]byte, wire.GuildInvitationReplySize)
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[4:], wire.OpGuildInvitation)
	binary.LittleEndian.PutUint16(b[6:], playerID)
	b[12], b[13] = 1, answer
	binary.LittleEndian.PutUint16(b[14:], recruiterID)
	binary.LittleEndian.PutUint64(b[16:], id)
	return b
}

// answerGuildInvitation answers the pending invitation of the target.
func answerGuildInvitation(w *World, target *Player, answer byte) {
	if invitation := target.guildInvitation; invitation != nil {
		w.onGuildInvitationReply(target.Session, guildInvitationReply(target.ID, invitation.recruiter.ID, invitation.id, answer))
		settleWrites(w)
	}
}

// recruitGuildMember sends the client request and accepts the window.
func recruitGuildMember(w *World, p, target *Player, inviteType uint32) {
	p.NextGuildInvite = time.Time{}
	w.onInviteGuild(p.Session, inviteGuildPacket(p.ID, target.ID, inviteType))
	settleWrites(w)
	answerGuildInvitation(w, target, wire.GuildInvitationAccept)
	settleWrites(w)
}

func queuedGuildPackets(t *testing.T, s *gameNet.Session) (prompts [][]byte, texts string) {
	t.Helper()
	for {
		pkt, ok := s.DequeuePacketForTest()
		if !ok {
			return prompts, texts
		}
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid packet checksum")
		}
		switch wire.ParseHeader(pkt).Type {
		case wire.OpGuildInvitation:
			prompts = append(prompts, pkt)
		case wire.OpMessagePanel:
			texts += string(pkt[12:]) + "\n"
		}
	}
}

func guildInvitationFixture(t *testing.T) (*World, *guildFlowStore, *Player, *Player, *model.Guild) {
	t.Helper()
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	guest, _ := networkedTestPlayer(2, "Guest", 2101, 2100)
	w, st := guildFlowWorld(leader, guest)
	w.clock = newFakeClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)) // Monday
	w.guildCommandCreate(leader.Session, leader, "Alpha")
	settleWrites(w)
	leader.Char.Gold = 10_000_000
	queuedGuildPackets(t, leader.Session)
	st.gameSaves = 0
	guild := w.guilds.FindByName("Alpha")
	if guild == nil {
		t.Fatal("the fixture did not create the guild")
	}
	return w, st, leader, guest, guild
}

func TestGuildInvitationAsksTheInvitedPlayer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer byte
		member bool
		notice string
	}{
		{"accept", wire.GuildInvitationAccept, true, "Guest joined"},
		{"refuse", wire.GuildInvitationRefuse, false, "Guest refused"},
		{"busy", wire.GuildInvitationBusy, false, "Guest is busy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, st, leader, guest, guild := guildInvitationFixture(t)
			w.handle(command{s: leader.Session, pkt: inviteGuildPacket(leader.ID, guest.ID, 0)})
			prompts, _ := queuedGuildPackets(t, guest.Session)
			if len(prompts) != 1 || len(prompts[0]) != wire.GuildInvitationPromptSize ||
				strings.TrimRight(string(prompts[0][24:40]), "\x00") != "Alpha" ||
				strings.TrimRight(string(prompts[0][40:56]), "\x00") != "Leader" ||
				binary.LittleEndian.Uint16(prompts[0][14:]) != leader.ID {
				t.Fatalf("the invited player received %d correct window(s)", len(prompts))
			}
			if guest.Char.GuildID != 0 || leader.Char.Gold != 10_000_000 || st.gameSaves != 0 {
				t.Fatal("the invitation recruited or charged before the answer")
			}
			queuedGuildPackets(t, leader.Session)
			reply := guildInvitationReply(guest.ID, leader.ID, binary.LittleEndian.Uint64(prompts[0][16:]), tc.answer)
			for range 2 { // A repeated answer must not act again.
				w.handle(command{s: guest.Session, pkt: append([]byte(nil), reply...)})
				settleWrites(w)
			}
			gold, saves := uint32(10_000_000), 0
			if tc.member {
				gold, saves = gold-guildInviteCost, 1
			}
			if (guild.Member("Guest") != nil) != tc.member || (guest.Char.GuildID == guild.ID) != tc.member ||
				leader.Char.Gold != gold || st.gameSaves != saves || guest.guildInvitation != nil {
				t.Fatalf("wrong result: member=%v gold=%d saves=%d", guild.Member("Guest"), leader.Char.Gold, st.gameSaves)
			}
			if _, texts := queuedGuildPackets(t, leader.Session); !strings.Contains(texts, tc.notice) {
				t.Fatalf("the recruiter was not told the answer: %q", texts)
			}
		})
	}
}

func TestGuildInvitationChecksTheRecruitmentAgain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(w *World, leader, guest *Player)
	}{
		{"expired", func(w *World, _, _ *Player) { w.clock.(*fakeClock).Advance(guildInviteTTL) }},
		{"gold spent", func(_ *World, leader, _ *Player) { leader.Char.Gold = guildInviteCost - 1 }},
		{"guild dissolved", func(w *World, leader, _ *Player) { w.guildCommandLeave(leader.Session, leader, ""); settleWrites(w) }},
		{"guild replaced", func(w *World, leader, _ *Player) {
			w.guildCommandLeave(leader.Session, leader, "")
			settleWrites(w)
			w.guildCommandCreate(leader.Session, leader, "Alpha")
			settleWrites(w)
		}},
		{"recruiter demoted", func(w *World, leader, _ *Player) { w.guilds.Guilds[0].Members[0].Rank = model.GuildRankMember }},
		{"recruiter disconnected", func(_ *World, leader, _ *Player) { leader.Session.Close() }},
		{"recruiter in selection", func(w *World, leader, _ *Player) { w.removePlayerFromWorld(leader, "test") }},
		{"guest joined another guild", func(w *World, _, guest *Player) {
			addGuildCoverageLeader(w, guest, 9, "Other", model.KingdomNeutral, model.GuildRankLeader)
		}},
		{"guest changed kingdom", func(_ *World, _, guest *Player) {
			guest.Char.Equip[model.CapeSlot].Index, _ = model.KingdomCapeAtTier(model.CapeTierElite, model.KingdomAkelonia)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, leader, guest, _ := guildInvitationFixture(t)
			w.onInviteGuild(leader.Session, inviteGuildPacket(leader.ID, guest.ID, 0))
			invitation, recruiter, recruiterID := *guest.guildInvitation, leader.Char, leader.ID
			tc.change(w, leader, guest)
			gold := recruiter.Gold
			w.onGuildInvitationReply(guest.Session, guildInvitationReply(guest.ID, recruiterID, invitation.id, wire.GuildInvitationAccept))
			for i := range w.guilds.Guilds {
				if w.guilds.Guilds[i].ID != 9 && w.guilds.Guilds[i].Member("Guest") != nil {
					t.Fatal("a stale invitation recruited the player")
				}
			}
			if recruiter.Gold != gold || guest.guildInvitation != nil {
				t.Fatal("a stale invitation charged the recruiter or stayed pending")
			}
		})
	}
}

// The answer closes the window of the client. An answer that arrives during
// another write must open it again, and a refusal must always end it.
func TestGuildInvitationAnswerDuringAnotherWrite(t *testing.T) {
	for _, answer := range []byte{wire.GuildInvitationAccept, wire.GuildInvitationRefuse, wire.GuildInvitationBusy} {
		for _, participant := range []store.GuildParticipant{{}, {GuildID: 1}} {
			t.Run(fmt.Sprintf("answer=%d/guild=%d", answer, participant.GuildID), func(t *testing.T) {
				w, _, leader, guest, guild := guildInvitationFixture(t)
				if guild.ID != 1 {
					t.Fatalf("guild ID=%d", guild.ID)
				}
				w.handle(command{s: leader.Session, pkt: inviteGuildPacket(leader.ID, guest.ID, 0)})
				first, _ := queuedGuildPackets(t, guest.Session)
				queuedGuildPackets(t, leader.Session)
				invitation := guest.guildInvitation
				reply := func() []byte { return guildInvitationReply(guest.ID, leader.ID, invitation.id, answer) }

				key := guildRowKey(participant)
				w.criticalWrites.queue.guildKeys[key] = 99
				w.handle(command{s: guest.Session, pkt: reply()})
				delete(w.criticalWrites.queue.guildKeys, key)
				again, _ := queuedGuildPackets(t, guest.Session)
				if guest.Char.GuildID != 0 || leader.Char.Gold != 10_000_000 || guild.Member("Guest") != nil {
					t.Fatal("the answer recruited during another write")
				}
				if answer != wire.GuildInvitationAccept {
					if _, texts := queuedGuildPackets(t, leader.Session); texts == "" || guest.guildInvitation != nil || len(again) != 0 {
						t.Fatalf("the refusal was lost: %q", texts)
					}
					return
				}
				if len(first) != 1 || len(again) != 1 || !bytes.Equal(first[0][12:], again[0][12:]) || guest.guildInvitation != invitation {
					t.Fatalf("the window did not open again: %d", len(again))
				}
				w.handle(command{s: guest.Session, pkt: reply()})
				settleWrites(w)
				if guild.Member("Guest") == nil {
					t.Fatal("the second acceptance did not recruit the player")
				}
			})
		}
	}
}

func TestGuildInvitationRefusesForgedAnswers(t *testing.T) {
	w, st, leader, guest, _ := guildInvitationFixture(t)
	w.onGuildInvitationReply(guest.Session, guildInvitationReply(guest.ID, leader.ID, 0, wire.GuildInvitationAccept))
	w.onInviteGuild(leader.Session, inviteGuildPacket(leader.ID, guest.ID, 0))
	pending := guest.guildInvitation
	for name, reply := range map[string][]byte{
		"wrong invitation": guildInvitationReply(guest.ID, leader.ID, pending.id+1, wire.GuildInvitationAccept),
		"wrong recruiter":  guildInvitationReply(guest.ID, leader.ID+7, pending.id, wire.GuildInvitationAccept),
		"wrong player":     guildInvitationReply(leader.ID, leader.ID, pending.id, wire.GuildInvitationAccept),
		"wrong action":     guildInvitationReply(guest.ID, leader.ID, pending.id, 9),
	} {
		w.onGuildInvitationReply(guest.Session, reply)
		if guest.guildInvitation != pending || guest.Char.GuildID != 0 || st.gameSaves != 0 {
			t.Fatalf("%s changed the pending invitation", name)
		}
	}
	w.onGuildInvitationReply(leader.Session, guildInvitationReply(leader.ID, leader.ID, pending.id, wire.GuildInvitationAccept))
	if guest.guildInvitation != pending || st.gameSaves != 0 {
		t.Fatal("the recruiter answered for the invited player")
	}
}

func TestGuildInvitationKeepsOneRecruiter(t *testing.T) {
	w, _, leader, guest, _ := guildInvitationFixture(t)
	rival, _ := networkedTestPlayer(3, "Rival", 2101, 2101)
	rival.Char.Gold = 10_000_000
	w.players[rival.Session], w.playersByID[rival.ID] = rival, rival
	claimPlayers(w)
	addGuildCoverageLeader(w, rival, 9, "Other", model.KingdomNeutral, model.GuildRankLeader)
	w.onInviteGuild(leader.Session, inviteGuildPacket(leader.ID, guest.ID, 0))
	first := guest.guildInvitation
	w.onInviteGuild(rival.Session, inviteGuildPacket(rival.ID, guest.ID, 0))
	if guest.guildInvitation != first {
		t.Fatal("another recruiter replaced the open window")
	}
	w.clock.(*fakeClock).Advance(guildInviteCooldown)
	w.onInviteGuild(leader.Session, inviteGuildPacket(leader.ID, guest.ID, 0))
	if guest.guildInvitation == first || guest.guildInvitation.recruiter != leader {
		t.Fatal("the same recruiter could not repeat the invitation")
	}
}

func TestGuildInvitationRestoresStateWhenTheSaveFails(t *testing.T) {
	w, st, leader, guest, guild := guildInvitationFixture(t)
	st.err = errors.New("database unavailable")
	recruitGuildMember(w, leader, guest, 0)
	if st.gameSaves != 1 || guest.Char.GuildID != 0 || len(w.guilds.FindByID(guild.ID).Members) != 1 || leader.Char.Gold != 10_000_000 {
		t.Fatal("a failed save changed the membership or the gold")
	}
}

func TestGuildCreationRequiresCitizenship(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	w, st := guildFlowWorld(leader)
	leader.Char.Citizenship = 0
	w.guildCommandCreate(leader.Session, leader, "Alpha")
	if len(w.guilds.Guilds) != 0 || leader.Char.GuildID != 0 || st.gameSaves != 0 {
		t.Fatal("a player without citizenship created a guild")
	}
	if _, texts := queuedGuildPackets(t, leader.Session); !strings.Contains(texts, "citizenship") {
		t.Fatalf("the refusal has no explanation: %q", texts)
	}
	leader.Char.Citizenship = 2
	w.guildCommandCreate(leader.Session, leader, "Alpha")
	settleWrites(w)
	if guild := w.guilds.FindByName("Alpha"); guild == nil || guild.Citizenship != 2 {
		t.Fatal("a citizen could not create a guild with the same citizenship")
	}
}

func TestGuildTextInvitationIsRemoved(t *testing.T) {
	for _, name := range []string{"invite", "convidar", "accept", "aceitar"} {
		if _, known := chatCommandAliases[name]; known {
			t.Errorf("/%s is still a command", name)
		}
	}
}
