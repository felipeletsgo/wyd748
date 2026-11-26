package wire

import (
	"encoding/binary"
	"testing"
)

func TestPartyManagerRequestContract(t *testing.T) {
	b := Build(OpPartyManagerRequest, 42, PartyManagerReqSize)
	putU16(b, 0, PartyManagerReqSize)
	putU16(b, 12, PartyManagerVersion)
	b[14] = PartyJoin
	putU32(b, 16, 1)
	putU32(b, 20, 10)
	putU32(b, 24, 5)
	putU32(b, 28, 9)
	copy(b[36:], "Group123")
	q, ok := ParsePartyManagerRequest(b)
	if !ok || q.ID != 1 || q.Offset != 10 || q.Group != 5 || q.View != 9 || string(q.Password) != "Group123" {
		t.Fatalf("valid packet rejected: %+v", q)
	}
	for _, offset := range []int{0, 4, 12, 14, 15, 20, 32, 34, 45, 59} {
		b[offset] ^= 0x80
		if _, ok := ParsePartyManagerRequest(b); ok {
			t.Fatalf("accepted invalid byte at offset %d", offset)
		}
		b[offset] ^= 0x80
	}
	for _, offset := range []int{16, 24, 28} {
		old := b[offset]
		b[offset] = 0
		if _, ok := ParsePartyManagerRequest(b); ok {
			t.Fatalf("accepted zero identity at offset %d", offset)
		}
		b[offset] = old
	}
	if _, ok := ParsePartyManagerRequest(b[:len(b)-1]); ok {
		t.Fatal("accepted truncated packet")
	}
}

func TestPartyManagerStateContract(t *testing.T) {
	b := BuildPartyManagerState(PartyManagerState{
		ID: 7, Offset: 10, Total: 11, Group: 23, View: 6, Mode: PartyLocked,
		Directory: []PartyDirectoryRow{{Group: 23, View: 6, Size: 1, Mode: PartyLocked, Leader: "Leader"}},
		Roster:    []PartyRosterRow{{ID: 500, Name: "Leader"}},
	})
	if len(b) != 580 || ParseHeader(b).Type != OpPartyManagerState || ParseHeader(b).ID != SceneField ||
		binary.LittleEndian.Uint16(b[12:]) != PartyManagerVersion || b[15] != PartyLocked || b[36] != 1 || b[37] != 1 ||
		binary.LittleEndian.Uint32(b[40:]) != 23 || binary.LittleEndian.Uint32(b[44:]) != 6 ||
		b[48] != 1 || b[49] != PartyLocked || string(b[50:56]) != "Leader" ||
		binary.LittleEndian.Uint16(b[320:]) != 500 || string(b[322:328]) != "Leader" || !zeroPartyBytes(b[340:]) {
		t.Fatal("party manager state does not match the client ABI")
	}
}
