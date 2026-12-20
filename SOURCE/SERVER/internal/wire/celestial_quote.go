package wire

import "encoding/binary"

const (
	OpCelestialQuote      = 0x7F51
	OpCelestialDecision   = 0x7F52
	CelestialDecisionSize = 36
	CelestialAscend       = 1
	CelestialCreate       = 2
	CelestialUnlock       = 3
	CelestialArcana       = 4
)

type CelestialTerms struct {
	Operation, Slot, Class, Chance byte
	Item, Ingredient               uint16
	Count                          byte
	Fame                           uint32
}

func (q CelestialTerms) Packet(id uint16, request uint32, token [16]byte) []byte {
	b := Build(OpCelestialQuote, id, 48)
	b[12], b[13], b[14], b[15] = 1, q.Operation, q.Slot, q.Class
	binary.LittleEndian.PutUint16(b[16:], q.Item)
	b[18] = q.Chance
	binary.LittleEndian.PutUint32(b[20:], q.Fame)
	binary.LittleEndian.PutUint16(b[24:], q.Ingredient)
	b[26] = q.Count
	binary.LittleEndian.PutUint32(b[28:], request)
	copy(b[32:], token[:])
	return b
}
