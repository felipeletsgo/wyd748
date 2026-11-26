package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
)

func TestResyncPremiumFireworkSlotIgnoresInvalidContextAndPosition(t *testing.T) {
	world, owner, _, _, _, _ := premiumFireworkWorld()
	valid := premiumFireworkPacket(0, owner.X, owner.Y, [16]byte{1})
	short := valid[:19]
	outside := make([]byte, 20)
	binary.LittleEndian.PutUint32(outside[16:20], model.PlayerCarrySlots)

	missingCharacter := *owner
	missingCharacter.Char = nil
	for _, tc := range []struct {
		name        string
		withSession bool
		p           *Player
		pkt         []byte
	}{
		{name: "nil session", p: owner, pkt: valid},
		{name: "nil player", withSession: true, pkt: valid},
		{name: "nil character", withSession: true, p: &missingCharacter, pkt: valid},
		{name: "short packet", withSession: true, p: owner, pkt: short},
		{name: "outside inventory", withSession: true, p: owner, pkt: outside},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := owner.Session.QueuedPacketsForTest()
			var session *gameNet.Session
			if tc.withSession {
				session = owner.Session
			}
			world.resyncPremiumFireworkSlot(session, tc.p, tc.pkt)
			if got := owner.Session.QueuedPacketsForTest(); got != before {
				t.Fatalf("invalid resync context queued %d packet(s)", got-before)
			}
		})
	}

	world.resyncPremiumFireworkSlot(owner.Session, owner, valid)
	if got := owner.Session.QueuedPacketsForTest(); got != 1 {
		t.Fatalf("valid resync queued %d packets, want 1", got)
	}
}
