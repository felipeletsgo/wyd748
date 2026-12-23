package game

import (
	"testing"

	"wydgo/internal/loadtest"
)

// The town load profile must send a request that the Compositor accepts.
func TestLoadtestTownRecipeIsValid(t *testing.T) {
	w := newEconomySimulation(t, economyConfig{seed: 1, steps: 1}).w
	var req combineRequest
	copy(req.Items[:], loadtest.TownRecipe[:])
	if _, chance, _, valid := w.compositorRecipe(req); !valid || chance <= 0 {
		t.Fatalf("valid=%t chance=%d", valid, chance)
	}
}
