package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"wydgo/internal/wire"
)

func expectCharacterSelectionReturn(t *testing.T, p *Player, id uint16) []byte {
	t.Helper()
	snapshot, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(snapshot) || len(snapshot) != 2360 {
		t.Fatalf("missing full selection snapshot, got %d bytes", len(snapshot))
	}
	header := wire.ParseHeader(snapshot)
	if header.Type != wire.OpCharList || header.ID != id || header.Size != 2360 {
		t.Fatalf("invalid selection snapshot: %+v", header)
	}
	ack, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(ack) || len(ack) != wire.HeaderSize {
		t.Fatal("selection snapshot lacks the legacy logout acknowledgement")
	}
	if header := wire.ParseHeader(ack); header.Type != wire.OpCNFCharacterLogout || header.ID != id {
		t.Fatalf("invalid logout acknowledgement: %+v", header)
	}
	return snapshot
}

func TestLogoutUnknownCommitDoesNotPublishSelection(t *testing.T) {
	w, p, _, backend, queue, release := criticalEntryFixture(t)
	w.handle(command{s: p.Session, pkt: enterWorldPacket(0)})
	release()
	if !p.InWorld {
		awaitCriticalWrite(t, backend.entered)
		w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	}
	assertCriticalEntryPackets(t, p)
	backend.failure = errors.New("logout commit acknowledgement lost")
	w.handle(characterLogoutCommand(p))
	awaitCriticalWrite(t, backend.entered)
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if !p.PersistencePoisoned {
		t.Fatal("logout with unknown commit left an unquarantined character")
	}
	for packet, ok := p.Session.DequeuePacketForTest(); ok; packet, ok = p.Session.DequeuePacketForTest() {
		if !wire.Decrypt(packet) {
			t.Fatal("invalid outbound packet")
		}
		if opcode := wire.ParseHeader(packet).Type; opcode == wire.OpCharList || opcode == wire.OpCNFCharacterLogout {
			t.Fatalf("published selection on unknown commit: %04X", opcode)
		}
	}
}

func TestLogoutPublishesCommittedSelectionSnapshot(t *testing.T) {
	w, p, _, backend, queue, release := criticalEntryFixture(t)
	const activeSlot = 1
	p.Account.Chars = append(p.Account.Chars, cloneCharacterState(&p.Account.Chars[0]))
	p.Account.Chars[activeSlot].UID = "entry-second"
	p.Account.Chars[activeSlot].Name = "SecondCharacter"
	p.Account.Chars[0].Gold = 37
	w.handle(command{s: p.Session, pkt: enterWorldPacket(activeSlot)})
	release()
	if !p.InWorld {
		awaitCriticalWrite(t, backend.entered)
		w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	}
	assertCriticalEntryPackets(t, p)
	const gold, exp, guild, home = 9187, 444012, 201, 3
	p.Char.Gold, p.Char.Exp, p.Char.GuildID = gold, exp, guild
	stageHomeCity(p.Char, home)
	if p.X >= 3500 {
		t.Fatal("hometown changed the active position in the fixture")
	}
	id := p.ID
	expect := wire.CharacterSelectionReturn(id, p.Account)
	logout := characterLogoutCommand(p)
	w.handle(logout)
	write := awaitCriticalWrite(t, backend.entered)
	if !p.InWorld || !w.criticalPlayerReserved(p) || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("logout published or left the field before the store acknowledgement")
	}
	committed := write.accounts[0].Chars[activeSlot]
	if committed.Gold != gold || committed.Exp != exp || committed.GuildID != guild || playerHomeCity(&committed) != home {
		t.Fatal("logout proposal omitted live selection values")
	}
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	got := expectCharacterSelectionReturn(t, p, id)
	if !bytes.Equal(got[12:], expect[12:]) {
		t.Fatal("logout changed the four-slot account projection")
	}
	const selOffset = 32
	const scoreMerchant = selOffset + 80 + activeSlot*wire.ClientScoreSize + 34*4
	if merchant := binary.LittleEndian.Uint32(got[scoreMerchant:]); (merchant&playerHomeCityMask)>>playerHomeCityShift != home ||
		binary.LittleEndian.Uint16(got[selOffset+1216+activeSlot*2:]) != guild ||
		binary.LittleEndian.Uint32(got[selOffset+1224+activeSlot*4:]) != gold ||
		binary.LittleEndian.Uint64(got[selOffset+1240+activeSlot*8:]) != exp ||
		binary.LittleEndian.Uint32(got[selOffset+1224:]) != 37 {
		t.Fatal("selection snapshot lost the active slot values or changed its sibling")
	}
	w.handle(logout)
	if p.InWorld || w.players[p.Session] != p || p.Session.QueuedPacketsForTest() != 0 || w.playersByID[id] != nil {
		t.Fatal("logout left stale character ownership or repeated the publication")
	}
}
