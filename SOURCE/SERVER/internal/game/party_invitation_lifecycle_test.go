package game

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func partyInviteForTest(w *World, inviter, member *Player) {
	request := inboundPacket(wire.OpPartyRequest, 44)
	binary.LittleEndian.PutUint32(request[40:], uint32(member.ID))
	w.handle(command{s: inviter.Session, pkt: request})
	settleWrites(w)
}

func partyAcceptForTest(w *World, member, inviter *Player, name string) {
	accept := inboundPacket(wire.OpPartyAccept, 32)
	binary.LittleEndian.PutUint16(accept[12:], inviter.ID)
	copy(accept[14:30], name)
	w.handle(command{s: member.Session, pkt: accept})
	settleWrites(w)
}

func drainPartyInviteFrames(t *testing.T, player *Player) []uint16 {
	t.Helper()
	var opcodes []uint16
	for {
		frame, ok := player.Session.DequeuePacketForTest()
		if !ok {
			return opcodes
		}
		pkt, checksum, err := wire.ReadPacket(bytes.NewReader(frame))
		if err != nil || !checksum {
			t.Fatalf("invalid outbound frame: checksum=%t err=%v", checksum, err)
		}
		opcode := wire.ParseHeader(pkt).Type
		if opcode == wire.OpPartyRemove && (len(pkt) != 16 || binary.LittleEndian.Uint32(pkt[12:]) != 0) {
			t.Fatalf("invitation reset must clear the panel: %x", pkt)
		}
		opcodes = append(opcodes, opcode)
	}
}

func TestExpiredPartyInviteClearsLegacyPanelBeforeManagerTransition(t *testing.T) {
	for _, join := range []bool{false, true} {
		name := "create"
		if join {
			name = "join"
		}
		t.Run(name, func(t *testing.T) {
			inviter, _ := networkedTestPlayer(1, "Inviter", 2100, 2100)
			member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
			host, _ := networkedTestPlayer(3, "Host", 2102, 2100)
			w := worldWithNetworkedPlayers(inviter, member, host)
			partyInviteForTest(w, inviter, member)
			member.InviteUntil = w.now().Add(-time.Second)
			partyAcceptForTest(w, member, inviter, inviter.Char.Name)
			partyAcceptForTest(w, member, inviter, inviter.Char.Name)

			request := wire.PartyManagerRequest{ID: 1, Action: wire.PartyCreate}
			if join {
				w.handle(command{s: host.Session, pkt: partyManagerPacket(request)})
				request.Action, request.Group, request.View = wire.PartyJoin, host.Party.group, host.Party.view
			}
			w.handle(command{s: member.Session, pkt: partyManagerPacket(request)})
			opcodes := drainPartyInviteFrames(t, member)
			reset, roster := slices.Index(opcodes, wire.OpPartyRemove), slices.Index(opcodes, wire.OpPartyAdd)
			manager := slices.Index(opcodes, wire.OpPartyManagerState)
			if member.Party == nil || member.InviteFrom != 0 || !member.InviteUntil.IsZero() ||
				reset < 0 || roster <= reset || manager <= reset || slices.Contains(opcodes[reset+1:], wire.OpPartyRemove) {
				t.Fatalf("expected one reset before the manager state and quick roster, got %04X", opcodes)
			}
			if join && member.Party != host.Party {
				t.Fatal("request did not join the host")
			}
			if slices.Contains(drainPartyInviteFrames(t, inviter), wire.OpPartyRemove) ||
				slices.Contains(drainPartyInviteFrames(t, host), wire.OpPartyRemove) {
				t.Fatal("reset sent to a different session")
			}
		})
	}
}

func TestPartyInviteReplacementIgnoresStaleAcceptance(t *testing.T) {
	first, _ := networkedTestPlayer(1, "First", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
	second, _ := networkedTestPlayer(3, "Second", 2102, 2100)
	w := worldWithNetworkedPlayers(first, member, second)

	partyInviteForTest(w, first, member)
	partyInviteForTest(w, second, member)
	partyAcceptForTest(w, member, first, first.Char.Name)
	partyAcceptForTest(w, member, second, first.Char.Name)
	if member.InviteFrom != second.ID || member.Party != nil {
		t.Fatal("stale or mismatched accept erased the current invitation")
	}
	partyAcceptForTest(w, member, second, second.Char.Name)
	if member.Party == nil || member.Party != second.Party || member.InviteFrom != 0 {
		t.Fatal("new invitation could not be accepted")
	}
	frames := drainPartyInviteFrames(t, member)
	reset := slices.Index(frames, wire.OpPartyRemove)
	if reset < 0 || len(frames) <= reset+1 || frames[reset+1] != wire.OpPartyRequest ||
		slices.Contains(frames[reset+1:], wire.OpPartyRemove) {
		t.Fatalf("replacement must clear only the old row: %04X", frames)
	}
}

func TestPartyInviteCancellationAndInviterDeparture(t *testing.T) {
	for _, action := range []string{"cancel", "logout", "disconnect"} {
		t.Run(action, func(t *testing.T) {
			inviter, _ := networkedTestPlayer(1, "Inviter", 2100, 2100)
			member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
			other, _ := networkedTestPlayer(3, "Other", 2102, 2100)
			w := worldWithNetworkedPlayers(inviter, member, other)
			partyInviteForTest(w, inviter, member)
			switch action {
			case "cancel":
				w.handle(command{s: member.Session, pkt: partyRemoveRequest(uint32(other.ID))})
				if member.InviteFrom != inviter.ID {
					t.Fatal("unrelated removal canceled the invitation")
				}
				for range 2 {
					w.handle(command{s: member.Session, pkt: partyRemoveRequest(0)})
				}
			case "logout":
				w.removePlayerFromWorld(inviter, "test selection")
			case "disconnect":
				w.finishDisconnectAfterInstances(inviter.Session, inviter)
			}
			frames := drainPartyInviteFrames(t, member)
			reset := slices.Index(frames, wire.OpPartyRemove)
			if member.InviteFrom != 0 || !member.InviteUntil.IsZero() ||
				reset < 0 || slices.Contains(frames[reset+1:], wire.OpPartyRemove) ||
				slices.Contains(drainPartyInviteFrames(t, other), wire.OpPartyRemove) {
				t.Fatalf("expected one reset only for the invited member: %04X", frames)
			}
		})
	}
}
