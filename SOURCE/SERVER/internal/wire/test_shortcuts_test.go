package wire

import (
	"time"

	"wydgo/internal/model"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

// SetShortSkill confirms the four primary + 16 secondary shortcuts.
func SetShortSkill(id uint16, skills [20]byte) []byte {
	b := Build(OpSetShortSkill, id, 32)
	copy(b[12:32], skills[:])
	return b
}

func UpdateAffects(id uint16, ch model.Char) []byte {
	return UpdateAffectsWithGuardsAt(id, ch.Affects[:], [2]time.Time{}, time.Now())
}
