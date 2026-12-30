package game

import (
	"testing"
	"time"
)

func TestL5ClockFractionalPhase(t *testing.T) {
	w, m, b, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	damageBoss(w, m, 399, 1)
	if b.Phase != bossInitialPhase {
		t.Fatal("early phase")
	}
	damageBoss(w, m, 1, 1)
	if b.Phase != phaseIDFor(0) {
		t.Fatal("rounded display hid crossing")
	}
	if bossHPAtMost(3000000001, 4000000000, 75) || !bossHPAtMost(3000000000, 4000000000, 75) {
		t.Fatal("wide comparison")
	}
}
func TestL5ClockDeniedInstant(t *testing.T) {
	w, m, b, clock := newBossTestWorld(t, testBossProfile(t), 1000)
	id := bossActionOfKind(t, b.Profile, ActionCastSkill)
	if w.submitBossIntent(b, m, BossRule{ActionID: id}, BossEvent{At: clock.Now(), SourceID: 311}) || !b.Cooldowns[id].IsZero() {
		t.Fatal("absent target consumed action")
	}
}
func TestL5ClockPulsePhase(t *testing.T) {
	due := time.Unix(99, 250000000)
	for _, lag := range []time.Duration{0, 250 * time.Millisecond, 9 * time.Second, 32 * time.Second} {
		now := due.Add(lag)
		got := nextEffectPulse(due, now)
		if !got.After(now) || got.Sub(now) > 8*time.Second || got.Sub(due)%(8*time.Second) != 0 {
			t.Fatalf("off phase %v", lag)
		}
	}
}
func TestL5ClockIdleGenerator(t *testing.T) {
	(inlineWorld(&World{})).tickGeneratorRespawns(&generState{}, time.Now())
}
