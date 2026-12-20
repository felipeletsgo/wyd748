package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestScheduledAdmissionUsesExactCutoff(t *testing.T) {
	_, catalog := fairyDustCatalog(t)
	base := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	checked, shared := 0, 0
	check := func(cfg model.VolatileInstance) {
		t.Helper()
		if len(cfg.Schedule) == 0 {
			return
		}
		if sharedTimedInstance(cfg) {
			shared++
			if privateCombatClock(&ItemInstance{Config: cfg}) {
				t.Fatalf("%s shares the private clock", cfg.ID)
			}
		}
		// Compare against absolute intervals, including the previous hour's tail.
		for second := range 3600 {
			now := base.Add(time.Duration(second)*time.Second + 999999999*time.Nanosecond)
			var want time.Time
			for _, window := range cfg.Schedule {
				for _, hour := range []time.Time{base.Add(-time.Hour), base} {
					start := hour.Add(time.Duration(window.StartMinute) * time.Minute)
					end := start.Add(time.Duration(window.DurationSeconds) * time.Second)
					if !now.Before(start) && now.Before(end) && (want.IsZero() || end.Before(want)) {
						want = end
					}
				}
			}
			got, open := instanceScheduleEnd(&cfg, now)
			if open != (!want.IsZero()) || !got.Equal(want) {
				t.Fatalf("%s at %v open=%v end=%v want=%v", cfg.ID, now, open, got, want)
			}
		}
		checked++
	}
	for _, cfg := range catalog.Instances {
		check(cfg)
	}
	for _, rule := range catalog.Items {
		if rule.Instance != nil {
			check(*rule.Instance)
		}
	}
	if checked == 0 || shared == 0 {
		t.Fatal("missing schedule fixtures")
	}
	t.Logf("catalog schedules=%d shared=%d fractional samples=%d", checked, shared, checked*3600)
	check(model.VolatileInstance{ID: "midnight", Schedule: []model.VolatileInstanceWindow{{StartMinute: 59, DurationSeconds: 240}}})
}
