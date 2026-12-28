package wire

import (
	"encoding/binary"
	"testing"
)

func guildBoardRequest(action byte, id, offset uint32, target string) []byte {
	b := Build(OpGuildBoardRequest, 42, GuildBoardReqSize)
	putU16(b, 0, GuildBoardReqSize)
	putU16(b, 12, GuildBoardVersion)
	b[14] = action
	putU32(b, 16, id)
	putU32(b, 20, offset)
	copy(b[24:], target)
	return b
}

func TestGuildBoardRequestValidation(t *testing.T) {
	for _, valid := range [][]byte{
		guildBoardRequest(GuildBrowse, 1, 0, ""), guildBoardRequest(GuildBrowse, 1, GuildBoardPage, ""),
		guildBoardRequest(GuildPromote, 1, 0, "Member"), guildBoardRequest(GuildExpel, 1, 0, "Sixteen-letters1"),
		guildBoardRequest(GuildLeave, 1, 0, ""), guildBoardRequest(GuildCancelWar, 1, 0, ""),
	} {
		if _, ok := ParseGuildBoardRequest(valid); !ok {
			t.Fatalf("rejected action %d", valid[14])
		}
	}
	change := func(edit func([]byte)) []byte {
		b := guildBoardRequest(GuildExpel, 1, 0, "Member")
		edit(b)
		return b
	}
	for name, invalid := range map[string][]byte{
		"short":            guildBoardRequest(GuildBrowse, 1, 0, "")[:GuildBoardReqSize-1],
		"zero id":          guildBoardRequest(GuildBrowse, 0, 0, ""),
		"unaligned page":   guildBoardRequest(GuildBrowse, 1, 5, ""),
		"browse target":    guildBoardRequest(GuildBrowse, 1, 0, "Member"),
		"leave target":     guildBoardRequest(GuildLeave, 1, 0, "Member"),
		"expel no target":  guildBoardRequest(GuildExpel, 1, 0, ""),
		"action":           change(func(b []byte) { b[14] = GuildCancelWar + 1 }),
		"reserved":         change(func(b []byte) { b[15] = 1 }),
		"version":          change(func(b []byte) { b[12] = 2 }),
		"opcode":           change(func(b []byte) { b[4]++ }),
		"declared size":    change(func(b []byte) { b[0]-- }),
		"text after end":   change(func(b []byte) { b[40] = 'x' }),
		"seventeen letter": guildBoardRequest(GuildExpel, 1, 0, "Seventeen-letters"),
		"no terminator":    guildBoardRequest(GuildExpel, 1, 0, "Twenty-letters-name1"),
	} {
		if _, ok := ParseGuildBoardRequest(invalid); ok {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestGuildBoardStateLayout(t *testing.T) {
	rows := make([]GuildBoardRow, GuildBoardPage+1)
	rows[0] = GuildBoardRow{Name: "Leader", Rank: 9, Online: true, LoginAge: 60}
	b := BuildGuildBoardState(GuildBoardState{ID: 7, Offset: 12, Total: 25, Fame: 300, Guild: 4, Online: 2, Status: GuildBusy,
		Rank: 6, Kingdom: 7, Name: "Twelve chars and more", Ally: "Ally", War: "War", Rows: rows})
	if len(b) != GuildBoardStateSize || b[14] != GuildBusy || b[15] != 6 || b[36] != 7 || b[37] != GuildBoardPage ||
		binary.LittleEndian.Uint32(b[16:]) != 7 || binary.LittleEndian.Uint32(b[24:]) != 25 ||
		binary.LittleEndian.Uint32(b[28:]) != 300 || binary.LittleEndian.Uint16(b[32:]) != 4 {
		t.Fatal("guild board header differs from version 1")
	}
	if string(b[40:53]) != "Twelve chars\x00" || string(b[53:58]) != "Ally\x00" || string(b[66:70]) != "War\x00" {
		t.Fatal("guild names are not bounded")
	}
	if string(b[80:87]) != "Leader\x00" || b[97] != 9 || b[98] != 1 || binary.LittleEndian.Uint32(b[100:]) != 60 {
		t.Fatal("guild board row differs from version 1")
	}
}
