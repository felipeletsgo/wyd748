package wire

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
)

func TestPartyRequestLayout748(t *testing.T) {
	b := PartyRequest(7, "Lider", 2, 65, 900, 1200, 8)
	if len(b) != 44 || binary.LittleEndian.Uint16(b[4:6]) != OpPartyRequest {
		t.Fatalf("header do convite incorreto")
	}
	if b[12] != 2 || b[13] != 0 || binary.LittleEndian.Uint16(b[14:16]) != 65 ||
		binary.LittleEndian.Uint16(b[16:18]) != 1200 || binary.LittleEndian.Uint16(b[18:20]) != 900 ||
		binary.LittleEndian.Uint16(b[20:22]) != 7 || string(b[22:27]) != "Lider" ||
		binary.LittleEndian.Uint32(b[40:44]) != 8 {
		t.Fatalf("layout do convite incorreto: %v", b)
	}
}

func TestPartyMemberAndRemoveLayouts748(t *testing.T) {
	b := PartyMember(9, "Membro", 3, 2, 50, 700, 1000)
	if len(b) != 40 || binary.LittleEndian.Uint16(b[4:6]) != OpPartyAdd || b[12] != 3 || b[13] != 2 ||
		binary.LittleEndian.Uint16(b[20:22]) != 9 {
		t.Fatalf("layout de membro incorreto: %v", b)
	}
	remove := PartyRemove(9)
	if len(remove) != 16 || binary.LittleEndian.Uint16(remove[4:6]) != OpPartyRemove ||
		binary.LittleEndian.Uint32(remove[12:16]) != 9 {
		t.Fatalf("layout de remocao incorreto: %v", remove)
	}
}

func TestPartyPacketsUseOneSignedHPScale(t *testing.T) {
	for _, build := range []struct {
		name   string
		packet func(hp, maxHP uint32) []byte
	}{
		{name: "invitation", packet: func(hp, maxHP uint32) []byte {
			return PartyRequest(7, "Leader", 2, 65, hp, maxHP, 8)
		}},
		{name: "roster", packet: func(hp, maxHP uint32) []byte {
			return PartyMember(7, "Leader", 2, 0, 65, hp, maxHP)
		}},
	} {
		t.Run(build.name, func(t *testing.T) {
			for _, tc := range []struct {
				name              string
				hp, maxHP         uint32
				wantHP, wantMaxHP int16
			}{
				{name: "unscaled threshold", hp: 31999, maxHP: 32000, wantHP: 31999, wantMaxHP: 32000},
				{name: "threshold straddle", hp: 32000, maxHP: 32001, wantHP: 319, wantMaxHP: 320},
				{name: "half at stat cap", hp: model.MaxScoreValue / 2, maxHP: model.MaxScoreValue, wantHP: 16383, wantMaxHP: 32767},
				{name: "full at stat cap", hp: model.MaxScoreValue, maxHP: model.MaxScoreValue, wantHP: 32767, wantMaxHP: 32767},
				{name: "empty HP at stat cap", maxHP: model.MaxScoreValue, wantMaxHP: 32767},
			} {
				t.Run(tc.name, func(t *testing.T) {
					pkt := build.packet(tc.hp, tc.maxHP)
					hp := int16(binary.LittleEndian.Uint16(pkt[18:20]))
					maxHP := int16(binary.LittleEndian.Uint16(pkt[16:18]))
					if hp != tc.wantHP || maxHP != tc.wantMaxHP {
						t.Errorf("party health = %d/%d, want %d/%d", hp, maxHP, tc.wantHP, tc.wantMaxHP)
					}
				})
			}
		})
	}
}

func TestPartyLifeProjectionBoundaries(t *testing.T) {
	for _, limit := range []uint32{1, 31999, 32000, 32001, 32098, 32099, 100000, 3276699, 3276800, 2000000000, ^uint32(0)} {
		var previous uint16
		for _, hp := range []uint32{0, 1, 2, 99, 100, 101, 65535, limit / 2, limit - 1, limit} {
			invite := PartyRequest(7, "A", 1, 13, hp, limit, 5)
			row := PartyMember(7, "A", 1, 0, 13, hp, limit)
			if len(invite) != 44 || len(row) != 40 || binary.LittleEndian.Uint32(invite[16:]) != binary.LittleEndian.Uint32(row[16:]) {
				t.Fatalf("packet mismatch for %d/%d", hp, limit)
			}
			maximum := binary.LittleEndian.Uint16(row[16:])
			current := binary.LittleEndian.Uint16(row[18:])
			if maximum > 32767 || current > maximum || (current == 0) != (hp == 0) || (hp >= limit && current != maximum) {
				t.Fatalf("%d/%d projected as %d/%d", hp, limit, current, maximum)
			}
		}
		for step := uint64(0); step <= 65536; step++ {
			hp := uint32(step * uint64(limit) / 65536)
			current, _ := partyDisplayHP(hp, limit)
			if current < uint32(previous) {
				t.Fatalf("nonmonotonic at %d/%d", hp, limit)
			}
			previous = uint16(current)
		}
	}
}
