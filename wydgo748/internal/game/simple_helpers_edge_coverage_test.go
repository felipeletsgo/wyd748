package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestGameplayHelperDefaultsForMissingInputs(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	if hiddenValleyAccessActive(nil, now) {
		t.Fatal("nil player received Hidden Ruins access")
	}
	if got := capsuleDisplayClass(nil); got != 0 {
		t.Fatalf("nil character capsule class=%d, want 0", got)
	}
	if amount, present := itemEffectValue(model.Item{}, effectAmount); amount != 0 || present {
		t.Fatalf("missing item effect returned amount=%d present=%t", amount, present)
	}
	if !uxmalScheduleAllowed(nil, now) || !uxmalScheduleAllowed(&model.VolatileInstance{}, now) {
		t.Fatal("Uxmal schedule without a configured window should remain unrestricted")
	}
}

func TestCapsuleDisplayClassEncodesAlternateCelestialOrder(t *testing.T) {
	character := &model.Char{
		Class:              2,
		AlternateCelestial: &model.CelestialForm{Class: 3},
		Evolution:          "celestial",
	}
	if got := capsuleDisplayClass(character); got != 29 {
		t.Fatalf("celestial capsule class=%d, want 29", got)
	}
	character.Evolution = "  SUBCELESTIAL "
	if got := capsuleDisplayClass(character); got != 38 {
		t.Fatalf("subcelestial capsule class=%d, want 38", got)
	}
}
