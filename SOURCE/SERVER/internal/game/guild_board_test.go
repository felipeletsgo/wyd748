package game

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

type guildBoardStore struct {
	*batchGameStore
	online map[string]bool
	logins map[string]time.Duration
	asked  []string
	err    error
}

func (s *guildBoardStore) GuildAccountsOnline(context.Context, []string) (map[string]bool, error) {
	return s.online, s.err
}

func (s *guildBoardStore) GuildLastLogins(_ context.Context, accounts []string) (map[string]time.Duration, error) {
	s.asked = append([]string(nil), accounts...)
	return s.logins, s.err
}

func guildBoardPacket(action byte, id, offset uint32, target string) []byte {
	b := inboundPacket(wire.OpGuildBoardRequest, wire.GuildBoardReqSize)
	binary.LittleEndian.PutUint16(b[12:], wire.GuildBoardVersion)
	b[14] = action
	binary.LittleEndian.PutUint32(b[16:], id)
	binary.LittleEndian.PutUint32(b[20:], offset)
	copy(b[24:], target)
	return b
}

func readGuildBoardPacket(t *testing.T, p *Player) []byte {
	t.Helper()
	for {
		frame, ok := p.Session.DequeuePacketForTest()
		if !ok {
			t.Fatal("missing guild board state")
		}
		b, _, err := wire.ReadPacket(bytes.NewReader(frame))
		if err != nil {
			t.Fatal(err)
		}
		if wire.ParseHeader(b).Type == wire.OpGuildBoardState {
			return b
		}
	}
}

func guildBoardRow(b []byte, i int) (name string, rank byte, online bool, age uint32) {
	o := 80 + 24*i
	return string(bytes.TrimRight(b[o:o+17], "\x00")), b[o+17], b[o+18] == 1, binary.LittleEndian.Uint32(b[o+20:])
}

func guildBoardFixture(t *testing.T) (w *World, leader, sub, plain *Player, send func(p *Player, action byte, target string, status byte) []byte) {
	t.Helper()
	leader, _ = networkedTestPlayer(1, "Leader", 2100, 2100)
	sub, _ = networkedTestPlayer(2, "Deputy", 2101, 2100)
	plain, _ = networkedTestPlayer(3, "Plain", 2102, 2100)
	w, _ = economyWorld(leader, sub, plain)
	for _, p := range []*Player{leader, sub, plain} {
		w.indexPlayerCharacter(p)
		settleWrites(w)
	}
	w.store = &guildFlowStore{}
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{
		{ID: 1, Name: "Alpha", Kingdom: 7, Fame: 90, Ally: 2, WarTarget: 3, Members: []model.GuildMember{
			member("Leader", leader.Account.Name, model.GuildRankLeader), member("Deputy", sub.Account.Name, model.GuildRankSubFirst),
			member("Plain", plain.Account.Name, 0), member("Absent", "gone", 0), member("OldDeputy", "gone2", model.GuildRankSubLast)}},
		{ID: 2, Name: "Beta", Members: []model.GuildMember{member("B", "b", model.GuildRankLeader)}},
		{ID: 3, Name: "Gamma", Members: []model.GuildMember{member("C", "c", model.GuildRankLeader)}},
	}}
	leader.Char.GuildID, leader.Char.GuildRank = 1, model.GuildRankLeader
	sub.Char.GuildID, sub.Char.GuildRank = 1, model.GuildRankSubFirst
	plain.Char.GuildID = 1
	var id uint32
	send = func(p *Player, action byte, target string, status byte) []byte {
		t.Helper()
		id++
		p.nextGuildBoard = time.Time{}
		w.handle(command{s: p.Session, pkt: guildBoardPacket(action, id, 0, target)})
		settleWrites(w)
		got := readGuildBoardPacket(t, p)
		if got[14] != status || binary.LittleEndian.Uint32(got[16:]) != id {
			t.Fatalf("action %d target %q: status=%d want=%d", action, target, got[14], status)
		}
		return got
	}
	return w, leader, sub, plain, send
}

func TestGuildBoardPermissionsAndAbsentMembers(t *testing.T) {
	w, leader, sub, plain, send := guildBoardFixture(t)
	guild := func() *model.Guild { return w.guilds.FindByID(1) }
	got := send(plain, wire.GuildBrowse, "", wire.GuildOK)
	if got[15] != 0 || got[37] != 5 || binary.LittleEndian.Uint32(got[24:]) != 5 || got[36] != 7 {
		t.Fatal("a member did not receive the guild summary")
	}
	for action := wire.GuildPromote; action <= wire.GuildCancelWar; action++ {
		if action == wire.GuildLeave {
			continue
		}
		target := ""
		if action <= wire.GuildExpel {
			target = "Absent"
		}
		send(plain, action, target, wire.GuildNotAllowed)
		if action != wire.GuildExpel {
			send(sub, action, target, wire.GuildNotAllowed)
		}
	}
	send(sub, wire.GuildExpel, "OldDeputy", wire.GuildNotAllowed)
	send(sub, wire.GuildExpel, "Leader", wire.GuildNotAllowed)
	send(leader, wire.GuildExpel, "Leader", wire.GuildUnavailable)
	send(leader, wire.GuildExpel, "B", wire.GuildUnavailable)
	send(leader, wire.GuildDemote, "Plain", wire.GuildUnavailable)
	if len(guild().Members) != 5 || guild().Ally != 2 || guild().WarTarget != 3 {
		t.Fatal("a refused action changed the guild")
	}

	send(leader, wire.GuildPromote, "Absent", wire.GuildOK)
	if guild().Member("Absent").Rank != model.GuildRankSubFirst+1 {
		t.Fatal("the absent member was not promoted")
	}
	send(leader, wire.GuildPromote, "Plain", wire.GuildUnavailable)
	send(leader, wire.GuildDemote, "Deputy", wire.GuildOK)
	if guild().Member("Deputy").Rank != 0 || sub.Char.GuildRank != 0 {
		t.Fatal("the online sub-leader kept the rank")
	}
	send(leader, wire.GuildPromote, "Plain", wire.GuildOK)
	if plain.Char.GuildRank != model.GuildRankSubFirst {
		t.Fatal("the online member was not promoted")
	}
	send(plain, wire.GuildExpel, "Deputy", wire.GuildOK)
	if guild().Member("Deputy") != nil || sub.Char.GuildID != 0 {
		t.Fatal("the sub-leader did not remove an ordinary member")
	}
	send(sub, wire.GuildBrowse, "", wire.GuildNone)
	send(leader, wire.GuildExpel, "Absent", wire.GuildOK)
	send(leader, wire.GuildEndAlliance, "", wire.GuildOK)
	send(leader, wire.GuildCancelWar, "", wire.GuildOK)
	send(leader, wire.GuildEndAlliance, "", wire.GuildUnavailable)
	if guild().Member("Absent") != nil || guild().Ally != 0 || guild().WarTarget != 0 {
		t.Fatal("the leader action did not reach the registry")
	}
	send(plain, wire.GuildLeave, "", wire.GuildOK)
	if plain.Char.GuildID != 0 || guild().Member("Plain") != nil {
		t.Fatal("the member did not leave")
	}
}

func TestGuildBoardPresenceOrderAndThrottle(t *testing.T) {
	w, leader, _, _, _ := guildBoardFixture(t)
	st := &guildBoardStore{batchGameStore: &batchGameStore{}, online: map[string]bool{"gone": true},
		logins: map[string]time.Duration{"gone2": 3 * time.Hour, "gone": time.Minute}}
	w.store, w.commands = st, make(chan command, 2)
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 1, 24, "")})
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 1, 0, "")})
	settleWrites(w) // A repeated request has no answer.
	leader.nextGuildBoard = time.Time{}
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 2, 0, "")})
	if got := readGuildBoardPacket(t, leader); got[14] != wire.GuildBusy || binary.LittleEndian.Uint32(got[16:]) != 2 {
		t.Fatal("a second read started before the first answer")
	}
	w.handle(<-w.commands)
	got := readGuildBoardPacket(t, leader)
	if binary.LittleEndian.Uint32(got[20:]) != 0 || binary.LittleEndian.Uint16(got[34:]) == 0 || len(st.asked) != 5 {
		t.Fatal("the page or the online count is wrong")
	}
	names := map[string]uint32{}
	offline := false
	for i := range int(got[37]) {
		name, _, online, age := guildBoardRow(got, i)
		if online && offline {
			t.Fatal("an online member follows an offline member")
		}
		offline = offline || !online
		if name == "Absent" && !online {
			t.Fatal("a member of another process is not online")
		}
		names[name] = age
	}
	if names["OldDeputy"] != 3*3600 || names["Leader"] != wire.GuildLoginUnknown {
		t.Fatalf("login ages %v", names)
	}

	st.err = errors.New("database unavailable")
	leader.nextGuildBoard = time.Time{}
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 3, 0, "")})
	w.handle(<-w.commands)
	if got := readGuildBoardPacket(t, leader); got[14] != wire.GuildBusy || leader.guildBoardRead != nil {
		t.Fatal("a failed read did not report a busy board")
	}

	// A late answer never reaches the next character of the session.
	leader.nextGuildBoard = time.Time{}
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 4, 0, "")})
	late := <-w.commands
	st.err = nil
	// Character selection can enter the same slot again, with the same pointer.
	character, id := leader.Char, leader.ID
	resetCharacterRuntime(leader)
	leader.Char, leader.ID, leader.InWorld = character, id, true
	w.handle(command{s: leader.Session, pkt: guildBoardPacket(wire.GuildBrowse, 1, 0, "")})
	current := leader.guildBoardRead
	w.handle(late)
	if leader.Session.QueuedPacketsForTest() != 0 || current == nil || leader.guildBoardRead != current {
		t.Fatal("the late guild answer reached the next character")
	}
	w.handle(<-w.commands)
	if readGuildBoardPacket(t, leader)[14] != wire.GuildOK {
		t.Fatal("the next character received no answer")
	}
}

func TestGuildBoardChangeDuringRead(t *testing.T) {
	for _, removed := range []bool{true, false} {
		w, _, sub, _, _ := guildBoardFixture(t)
		w.store, w.commands = &guildBoardStore{batchGameStore: &batchGameStore{}}, make(chan command, 1)
		w.handle(command{s: sub.Session, pkt: guildBoardPacket(wire.GuildBrowse, 1, 0, "")})
		guild := w.guilds.FindByID(1)
		guild.Member("Deputy").Rank, sub.Char.GuildRank = model.GuildRankMember, model.GuildRankMember
		if removed {
			w.removeGuildMember(guild, "Deputy")
			sub.Char.GuildID, sub.Char.GuildRank = 0, 0
		}
		w.handle(<-w.commands)
		got := readGuildBoardPacket(t, sub)
		if removed && (got[14] != wire.GuildNone || got[37] != 0) {
			t.Fatal("a removed member received the guild roster")
		}
		if !removed && (got[14] != wire.GuildOK || got[15] != model.GuildRankMember) {
			t.Fatalf("status %d rank %d after the demotion", got[14], got[15])
		}
	}
}

func TestGuildBoardLeaveWaitsForSuccessor(t *testing.T) {
	w, leader, sub, _, send := guildBoardFixture(t)
	w.criticalDisconnects = map[*net.Session]*criticalDisconnect{sub.Session: {player: sub}}
	send(leader, wire.GuildLeave, "", wire.GuildBusy)
	if w.guilds.FindByID(1).Member("Leader") == nil {
		t.Fatal("the leader left during a write of the successor")
	}
}

func TestGuildBoardPages(t *testing.T) {
	for _, tc := range []struct {
		total      int
		offset     uint32
		start, end int
	}{{0, 12, 0, 0}, {5, 24, 0, 5}, {12, 12, 0, 12}, {13, 12, 12, 13}, {40, ^uint32(0) - 3, 36, 40}} {
		if start, end := guildBoardRange(tc.total, tc.offset); start != tc.start || end != tc.end {
			t.Errorf("total %d offset %d = %d..%d", tc.total, tc.offset, start, end)
		}
	}
}

func TestCriticalGuildBoardAbsentMember(t *testing.T) {
	for _, action := range []byte{wire.GuildPromote, wire.GuildDemote, wire.GuildExpel} {
		for _, outcome := range []string{"commit", "rejection", "unknown"} {
			f := criticalGuildJoinFixture(t, 0)
			w, actor := f.w, f.actor
			rank := byte(0)
			if action == wire.GuildDemote {
				rank = model.GuildRankSubFirst
			}
			w.guilds.Guilds[0].Members = append(w.guilds.Guilds[0].Members, member("Absent", "gone", rank))
			switch outcome {
			case "rejection":
				f.base.failure = criticalCertifiedRejection(t)
			case "unknown":
				f.base.failure = errors.New("commit acknowledgement lost")
			}
			request := wire.GuildBoardRequest{Action: action, ID: 1, Target: "absent"}
			if status := w.applyGuildBoardRequest(actor.Session, actor, request); status != wire.GuildOK {
				t.Fatalf("action %d status %d", action, status)
			}
			proposal := awaitCriticalWrite(t, f.base.entered)
			if held := w.guilds.FindByID(1).Member("Absent"); held == nil || held.Rank != rank || len(proposal.accounts) != 1 {
				t.Fatalf("action %d changed the registry before the acknowledgement", action)
			}
			if status := w.applyGuildBoardRequest(actor.Session, actor, request); status != wire.GuildBusy {
				t.Fatalf("a repeated action during the write returned %d", status)
			}
			f.release()
			awaitReadyCriticalResults(t, f.q, 1)
			w.processCriticalCompletions(1)
			got := w.guilds.FindByID(1).Member("Absent")
			changed := got == nil || got.Rank != rank
			if changed != (outcome == "commit") || (outcome == "unknown") != contained(w) {
				t.Fatalf("action %d outcome %s: changed=%t", action, outcome, changed)
			}
			if outcome == "commit" && (action == wire.GuildExpel) != (got == nil) {
				t.Fatalf("action %d installed the wrong change", action)
			}
		}
	}
}
