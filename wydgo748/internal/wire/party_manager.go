package wire

import (
	"bytes"
	"encoding/binary"
	"strings"
)

const (
	OpPartyManagerRequest = 0x7F43
	OpPartyManagerState   = 0x7F44
	PartyManagerVersion   = 1
	PartyManagerReqSize   = 60
	PartyManagerStateSize = 580
	PartyDirectoryPage    = 10
	PartyRosterCapacity   = 13
)

const (
	PartyBrowse byte = iota
	PartyCreate
	PartyJoin
	PartyPublish
	PartyHide
	PartyKick
	PartyTransfer
	PartyLeave
)

const (
	PartyOK byte = iota
	PartyUnavailable
	PartyAlreadyJoined
	PartyNotLeader
	PartyFull
	PartyWrongPassword
	PartyBusy
)

const (
	PartyUnlisted byte = iota
	PartyOpen
	PartyLocked
)

type PartyManagerRequest struct {
	Action                  byte
	ID, Offset, Group, View uint32
	Target                  uint16
	Password                []byte
}

func ParsePartyManagerRequest(b []byte) (PartyManagerRequest, bool) {
	var q PartyManagerRequest
	if len(b) != PartyManagerReqSize || binary.LittleEndian.Uint16(b) != PartyManagerReqSize ||
		binary.LittleEndian.Uint16(b[4:]) != OpPartyManagerRequest || binary.LittleEndian.Uint16(b[12:]) != PartyManagerVersion ||
		b[14] > PartyLeave || b[15] != 0 || b[34] != 0 || b[35] != 0 {
		return q, false
	}
	q.Action = b[14]
	q.ID = binary.LittleEndian.Uint32(b[16:])
	q.Offset = binary.LittleEndian.Uint32(b[20:])
	q.Group = binary.LittleEndian.Uint32(b[24:])
	q.View = binary.LittleEndian.Uint32(b[28:])
	q.Target = binary.LittleEndian.Uint16(b[32:])
	password := b[36:]
	end := bytes.IndexByte(password, 0)
	if q.ID == 0 || q.Offset%PartyDirectoryPage != 0 || end < 0 || !zeroPartyBytes(password[end:]) {
		return PartyManagerRequest{}, false
	}
	q.Password = password[:end]
	for _, c := range q.Password {
		if c < '!' || c > '~' {
			return PartyManagerRequest{}, false
		}
	}
	usesGroup := q.Action >= PartyJoin
	usesTarget := q.Action == PartyKick || q.Action == PartyTransfer
	usesPassword := q.Action == PartyCreate || q.Action == PartyJoin || q.Action == PartyPublish
	if (q.Group != 0) != usesGroup || (q.View != 0) != usesGroup || (q.Target != 0) != usesTarget ||
		(!usesPassword && len(q.Password) != 0) {
		return PartyManagerRequest{}, false
	}
	return q, true
}

func zeroPartyBytes(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

type PartyDirectoryRow struct {
	Group, View uint32
	Size, Mode  byte
	Leader      string
}

type PartyRosterRow struct {
	ID   uint16
	Name string
}

type PartyManagerState struct {
	ID, Offset, Total, Group, View uint32
	Status, Mode                   byte
	Directory                      []PartyDirectoryRow
	Roster                         []PartyRosterRow
}

func BuildPartyManagerState(s PartyManagerState) []byte {
	b := Build(OpPartyManagerState, SceneField, PartyManagerStateSize)
	putU16(b, 12, PartyManagerVersion)
	b[14], b[15] = s.Status, s.Mode
	putU32(b, 16, s.ID)
	putU32(b, 20, s.Offset)
	putU32(b, 24, s.Total)
	putU32(b, 28, s.Group)
	putU32(b, 32, s.View)
	directory := s.Directory[:min(len(s.Directory), PartyDirectoryPage)]
	roster := s.Roster[:min(len(s.Roster), PartyRosterCapacity)]
	b[36], b[37] = byte(len(directory)), byte(len(roster))
	for i, row := range directory {
		o := 40 + 28*i
		putU32(b, o, row.Group)
		putU32(b, o+4, row.View)
		b[o+8], b[o+9] = row.Size, row.Mode
		copy(b[o+10:o+26], partyManagerName(row.Leader))
	}
	for i, row := range roster {
		o := 320 + 20*i
		putU16(b, o, row.ID)
		copy(b[o+2:o+18], partyManagerName(row.Name))
	}
	return b
}

func partyManagerName(name string) string {
	if i := strings.IndexByte(name, 0); i >= 0 {
		return name[:i]
	}
	return name
}
