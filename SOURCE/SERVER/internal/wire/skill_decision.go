package wire

import "encoding/binary"

const (
	OpSkillDecision = 0x7F50
	SkillRequestV1  = 0xC501
)

// Only tagged client attacks use the otherwise ignored EXP and reserved fields.
func SkillSequence(packet []byte) (uint32, bool) {
	if len(packet) < 48 || binary.LittleEndian.Uint16(packet[38:]) != SkillRequestV1 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(packet[32:]), true
}

func SkillDecision(actor, skill, target uint16, sequence uint32, admitted bool) []byte {
	b := Build(OpSkillDecision, SceneField, 28)
	b[12] = 1
	if admitted {
		b[13] = 1
	}
	binary.LittleEndian.PutUint32(b[16:], sequence)
	binary.LittleEndian.PutUint16(b[20:], actor)
	binary.LittleEndian.PutUint16(b[22:], skill)
	binary.LittleEndian.PutUint16(b[24:], target)
	return b
}
