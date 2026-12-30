package main

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestGameTimezoneSetsPlayerFacingDates(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })
	time.Local = time.UTC // The production host uses UTC.

	if err := useGameTimezone(model.DefaultGuildWarConfig().Timezone); err != nil {
		t.Fatal(err)
	}
	// 01:30 UTC on Monday is 22:30 on Sunday in Brasilia.
	instant := time.Date(2027, 1, 18, 1, 30, 0, 0, time.UTC)
	if local := instant.Local(); local.Weekday() != time.Sunday || local.Hour() != 22 {
		t.Fatalf("server clock = %s", local)
	}
	item := model.Item{Index: 3980, UID: "m", ActivatedUnix: 1, ExpiresUnix: instant.Unix()}
	if got := model.ExpiryDisplayEffects(item, instant); got[0] != model.EffectWDay || got[1] != 17 {
		t.Fatalf("displayed expiry = %v, want day 17", got)
	}
	if err := useGameTimezone("No/Such_Zone"); err == nil {
		t.Fatal("unknown timezone was accepted")
	}
}
