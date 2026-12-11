package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestScaledMobExperienceAppliesBoundsThenRate(t *testing.T) {
	config := model.GameplayConfig{
		EXPMinimum: 500, EXPRatePercent: 200, PartyEXPBonusPercent: 2,
	}
	for _, test := range []struct {
		base uint32
		want uint32
	}{
		{base: 0, want: 1_000},
		{base: 499, want: 1_000},
		{base: 500, want: 1_000},
		{base: 1_750, want: 3_500},
		{base: 2_500, want: 5_000},
		{base: 12_000, want: 5_000},
	} {
		if got := scaledMobExperience(test.base, config); got != test.want {
			t.Fatalf("base=%d recompensa=%d, quer %d", test.base, got, test.want)
		}
	}
}

func TestScaledMobExperienceSupportsDisabledFloor(t *testing.T) {
	config := model.GameplayConfig{EXPRatePercent: 50}
	if got := scaledMobExperience(1_999, config); got != 999 {
		t.Fatalf("rate 50%%=%d, want 999", got)
	}
	if got := scaledMobExperience(0, config); got != 0 {
		t.Fatalf("disabled floor granted %d EXP", got)
	}
}

func TestScaledMobExperienceCeilingAppliesToLegacyFloor(t *testing.T) {
	config := model.GameplayConfig{EXPMinimum: 10_000, EXPRatePercent: 100}
	if got := scaledMobExperience(20, config); got != 2_500 {
		t.Fatalf("legacy floor granted %d base EXP, want 2500", got)
	}
}

func TestScaledMobExperienceRateZeroDisablesReward(t *testing.T) {
	config := model.GameplayConfig{EXPMinimum: 10_000, EXPRatePercent: 0}
	if got := scaledMobExperience(1_000_000, config); got != 0 {
		t.Fatalf("rate zero concedeu %d EXP", got)
	}
}

func TestScaledMobExperienceBoundsLegacyOverrideBeforeMaximumRate(t *testing.T) {
	config := model.GameplayConfig{EXPRatePercent: model.MaxEXPRatePercent}
	if got := scaledMobExperience(^uint32(0), config); got != 2_500_000 {
		t.Fatalf("legacy override with maximum rate granted %d EXP, want 2500000", got)
	}
}
