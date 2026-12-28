package wire

import (
	"bytes"
	"encoding/binary"
)

const (
	OpGuildBoardRequest = 0x7F4B
	OpGuildBoardState   = 0x7F4C
	GuildBoardVersion   = 1
	GuildBoardReqSize   = 44
	GuildBoardStateSize = 368
	GuildBoardPage      = 12
	// GuildLoginUnknown marks a member without a recorded login.
	GuildLoginUnknown = ^uint32(0)
)

const (
	GuildBrowse byte = iota
	GuildPromote
	GuildDemote
	GuildExpel
	GuildLeave
	GuildEndAlliance
	GuildCancelWar
)

const (
	GuildOK byte = iota
	GuildNone
	GuildNotAllowed
	GuildUnavailable
	GuildBusy
)

type GuildBoardRequest struct {
	Action     byte
	ID, Offset uint32
	Target     string
}

func ParseGuildBoardRequest(b []byte) (GuildBoardRequest, bool) {
	var q GuildBoardRequest
	if len(b) != GuildBoardReqSize || binary.LittleEndian.Uint16(b) != GuildBoardReqSize ||
		binary.LittleEndian.Uint16(b[4:]) != OpGuildBoardRequest ||
		binary.LittleEndian.Uint16(b[12:]) != GuildBoardVersion || b[14] > GuildCancelWar || b[15] != 0 {
		return q, false
	}
	target := b[24:]
	end := bytes.IndexByte(target, 0)
	if end < 0 || end > 16 || !zeroPartyBytes(target[end:]) {
		return q, false
	}
	q = GuildBoardRequest{Action: b[14], ID: binary.LittleEndian.Uint32(b[16:]),
		Offset: binary.LittleEndian.Uint32(b[20:]), Target: string(target[:end])}
	usesTarget := q.Action >= GuildPromote && q.Action <= GuildExpel
	if q.ID == 0 || q.Offset%GuildBoardPage != 0 || (q.Target != "") != usesTarget {
		return GuildBoardRequest{}, false
	}
	return q, true
}

type GuildBoardRow struct {
	Name   string
	Rank   byte
	Online bool
	// LoginAge is the time since the last recorded login, in seconds.
	LoginAge uint32
}

type GuildBoardState struct {
	ID, Offset, Total, Fame uint32
	Guild, Online           uint16
	Status, Rank, Kingdom   byte
	Name, Ally, War         string
	Rows                    []GuildBoardRow
}

func BuildGuildBoardState(s GuildBoardState) []byte {
	b := Build(OpGuildBoardState, SceneField, GuildBoardStateSize)
	putU16(b, 12, GuildBoardVersion)
	b[14], b[15] = s.Status, s.Rank
	putU32(b, 16, s.ID)
	putU32(b, 20, s.Offset)
	putU32(b, 24, s.Total)
	putU32(b, 28, s.Fame)
	putU16(b, 32, s.Guild)
	putU16(b, 34, s.Online)
	rows := s.Rows[:min(len(s.Rows), GuildBoardPage)]
	b[36], b[37] = s.Kingdom, byte(len(rows))
	copy(b[40:52], partyManagerName(s.Name))
	copy(b[53:65], partyManagerName(s.Ally))
	copy(b[66:78], partyManagerName(s.War))
	for i, row := range rows {
		o := 80 + 24*i
		copy(b[o:o+16], partyManagerName(row.Name))
		b[o+17] = row.Rank
		if row.Online {
			b[o+18] = 1
		}
		putU32(b, o+20, row.LoginAge)
	}
	return b
}
