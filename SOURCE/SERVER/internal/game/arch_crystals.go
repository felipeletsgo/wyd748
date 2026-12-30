package game

import ()

// The four Kefra elemental crystals originate from volatile 187 in the
// historical source (_MSG_UseItem.cpp:7184). Each Arch oath adds 100 points
// to the later Celestial budget. They are not an ascension prerequisite;
// progress is stored in QuestInfo.Arch.Cristal.
//
// Historical-source divergence: its condition tests ClassMaster CELESTIAL.
// This project gates on ARCH because that branch also requires level 355,
// beyond the 7.54 Celestial progression's internal cap of 199. Its Arch field
// and later point-budget use support treating this as Arch progress rather
// than an ascension gate; this is not independent native 7.48 parity proof.
const (
	firstArchCrystal = uint16(4106) // Elime, Sylphid, Salion, Nohas
	archCrystalCount = 4
	// Each crystal costs experience. Recalculate the level from the reduced
	// experience; the resulting level decrease is intentional.
	archCrystalExpCost = uint32(100_000_000)
	// Native 7.59 checks displayed level 355 and EXP before deducting the cost.
	archCrystalMinLevel = uint32(354)
	archCrystalMinExp   = uint32(1_950_000_000)
)

// archCrystalStep returns the crystal's position in the sequence (1..4).
func archCrystalStep(index uint16) (byte, bool) {
	if index < firstArchCrystal || index >= firstArchCrystal+archCrystalCount {
		return 0, false
	}
	return byte(index-firstArchCrystal) + 1, true
}

// levelForExp finds the level for an experience total. It supports level
// decreases after a deduction, unlike grantExp, which only increases levels.
func levelForExp(exp uint32) uint32 {
	level := uint32(0)
	for i := 1; i < len(mortalNextLevel); i++ {
		if exp < mortalNextLevel[i] {
			break
		}
		level = uint32(i)
	}
	if level > maxMortalLevel {
		level = maxMortalLevel
	}
	return level
}
