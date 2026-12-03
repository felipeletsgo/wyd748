package wire

const wideDamageMagic = 0x58474D44 // "DMGX" little-endian.

// SkillHits keeps the native 7.48 prefix and appends the real 32-bit values
// the TMProject748 client already consumes, so no second 0x39D per target is
// needed just for the floating number.
//
// Layouts read by the TMProject748 client:
//
//	0x39D skill: DMGX@48, count@52, uint32 value @56 (60 bytes total)
//	0x39E: DMGX@52, count@56, values @60+i*4
//	0x36C: DMGX@96, count@100, values @104+i*4
//
// The prefix WORDs still come from wireDamage(target) and only drive the local
// HP bar until the authoritative SetHpMp arrives. The tail carries the real
// damage, or the real heal for a heal target, for the floating number.
func SkillHits(attackerID, attackerX, attackerY, targetX, targetY uint16,
	currentExp, currentMP uint32, skill int16, motion, mastery byte,
	maxTargets int, targets []SkillTarget) []byte {
	opcode, baseSize, capacity := uint16(OpAttackOne), 48, 1
	if maxTargets == 2 {
		opcode, baseSize, capacity = OpAttackTwo, 52, 2
	} else if maxTargets > 2 {
		opcode, baseSize, capacity = OpAttackMulti, 96, 13
	}
	if len(targets) > capacity {
		targets = targets[:capacity]
	}

	size := baseSize
	if len(targets) != 0 {
		// Single-target skills use 60 bytes. Melee uses the 52-byte layout.
		size += 8 + 4*len(targets)
	}
	b := buildAttackPacket(opcode, size, attackerID, attackerX, attackerY, targetX, targetY,
		currentExp, currentMP, skill, motion, mastery, targets)
	if len(targets) == 0 {
		return b
	}

	// The wide packet replaces the old compact + SkillHitExtended pair.
	// FlagLocal=0 is intentional for the WHOLE family: the local OnPacketAttack
	// path creates the floating number. The previous format also sent the extra
	// 0x39D with this flag cleared; keeping it set would hide the numbers from
	// the attacker while observers still processed the hit.
	b[30] = 0
	putU16(b, 0, uint16(len(b)))
	putU32(b, baseSize, wideDamageMagic)
	putU32(b, baseSize+4, uint32(len(targets)))
	for i, target := range targets {
		putU32(b, baseSize+8+i*4, wideTailValue(target))
	}
	return b
}

// wideTailValue is the real 32-bit amount behind the saturated prefix WORD: the
// heal for a heal target, zero for a miss, otherwise the damage.
func wideTailValue(t SkillTarget) uint32 {
	switch {
	case t.Miss:
		return 0
	case t.Heal > 0:
		return t.Heal
	default:
		return t.Damage
	}
}
