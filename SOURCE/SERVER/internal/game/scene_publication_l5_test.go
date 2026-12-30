package game

import (
	"encoding/binary"
	"testing"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestL5SceneNestedRoster(t *testing.T) {
	w := inlineWorld(&World{})
	party := &Party{}
	for i := 1; i <= 4; i++ {
		p := partyTestPlayer(uint16(i), 10, 10)
		p.Party = party
		p.Session = net.NewTestSession(int64(i), 5)
		party.Members = append(party.Members, p)
	}
	finish := w.batchRoster()
	w.updatePartyMember(party.Members[3])
	inner := w.batchRoster()
	w.updatePartyMember(party.Members[1])
	inner()
	w.updatePartyMember(party.Members[2])
	if party.Members[0].Session.QueuedPacketsForTest() != 0 {
		t.Fatal("early roster")
	}
	finish()
	for _, p := range party.Members {
		if p.Session.QueuedPacketsForTest() != 3 || p.Session.IsClosed() {
			t.Fatal("expected one suffix per player")
		}
	}
}
func TestL5SceneFollowupBudget(t *testing.T) {
	w := inlineWorld(&World{})
	p := &Player{Session: net.NewTestSession(1, 10), sceneFollowups: 8}
	for i := 0; i < 5; i++ {
		p.Session.Send(wire.RemoveMob(20, 0))
	}
	if p.creationReserve() != 5 || w.sceneRoom(p, 1) || w.queueSceneCreation(p, wire.RemoveMob(21, 0)) || !p.sceneIncomplete {
		t.Fatal("reserve bypass")
	}
	p.sceneFollowups = 0
	if !w.sceneRoom(p, 3) {
		t.Fatal("peer blocked")
	}
}
func TestL5SceneOrderedRetirement(t *testing.T) {
	s := net.NewTestSession(1, 5)
	for i := 1; i <= 16; i++ {
		s.SendTransition(wire.RemoveItem(uint32(i)))
	}
	s.SendTransition(wire.ActionStop(1, 23, 24))
	s.Send(wire.RemoveMob(40, 0))
	if s.IsClosed() || s.TrySendOptional(0, wire.RemoveItem(88)) {
		t.Fatal("incorrect pressure handling")
	}
	for i := 1; i <= 18; i++ {
		b, ok := s.DequeuePacketForTest()
		if !ok || !wire.Decrypt(b) {
			t.Fatalf("missing frame %d", i)
		}
		if i <= 16 && binary.LittleEndian.Uint32(b[wire.HeaderSize:]) != uint32(i) {
			t.Fatalf("retirement order %d %x", i, b)
		}
	}
	if s.QueueFree() != 5 || s.QueuedPacketsForTest() != 0 {
		t.Fatal("queue leak")
	}
}
