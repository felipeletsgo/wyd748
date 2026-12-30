package game

import (
	"strings"

	"wydgo/internal/model"
)

// Reserved internal IDs track the two one-shot rewards separately from the
// positive quest IDs configured in data/content/quests.json.
const (
	questFlagOpportunityCompound = -192
	questFlagBalanceCompound     = -193
)

func masteryResetFlag(code int) int {
	if code == 192 {
		return questFlagOpportunityCompound
	}
	return questFlagBalanceCompound
}

func matchesEvolution(ch *model.Char, required string) bool {
	if ch == nil {
		return false
	}
	actual := strings.ToLower(strings.TrimSpace(ch.Evolution))
	switch strings.ToLower(strings.TrimSpace(required)) {
	case "mortal":
		// Old native records leave Evolution empty; newer data can persist the
		// explicit name. Both represent the same Mortal evolution.
		return actual == "" || actual == "mortal"
	case "arch":
		return actual == "arch"
	case "celestial":
		return actual == "celestial" || actual == "subcelestial"
	default:
		return false
	}
}

func containsItemIndex(indices []uint16, index uint16) bool {
	for _, allowed := range indices {
		if allowed == index {
			return true
		}
	}
	return false
}
