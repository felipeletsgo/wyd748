package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

// A skill without a catalog delay keeps a short floor of its own. The floor of
// one skill never delays another skill.
func TestSkillWithoutCatalogDelayKeepsMinimumInterval(t *testing.T) {
	for _, tc := range []struct {
		delay int
		want  time.Duration
	}{{0, 200 * time.Millisecond}, {1, time.Second}, {8, 8 * time.Second}} {
		if got := skillCooldownDuration(model.SkillDef{Index: 5, Delay: tc.delay}); got != tc.want {
			t.Errorf("delay %d gives %v, want %v", tc.delay, got, tc.want)
		}
	}
}
