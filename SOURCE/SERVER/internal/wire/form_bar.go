package wire

import "encoding/binary"

const OpFormBarV1 = 0x7F4A
const FormBarSize = 36

func FormBar(id uint16, slots [20]byte, revision uint32) []byte {
	b := Build(OpFormBarV1, id, FormBarSize)
	copy(b[12:32], slots[:])
	binary.LittleEndian.PutUint32(b[32:], revision)
	return b
}
