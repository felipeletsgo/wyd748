package game

import (
	"testing"
	"time"
)

func TestCorruptedCrystalDeadlineWaitsForPendingDeath(t *testing.T) {
	w, clock, crystal := crystalTestWorld(t)
	event := w.corruptedCrystal
	now := clock.Now()
	event.deadline = now
	crystal.Dead = true

	w.tickCorruptedCrystal(now)
	if event.phase != crystalLarge || event.deadline.IsZero() || event.live[crystal.ID] != crystal ||
		w.mobsByID[crystal.ID] != crystal {
		t.Fatal("deadline cleanup removed a dead mob before its kill persistence completed")
	}
}

func TestCorruptedCrystalDeadlineHidesAndRemovesLivingMob(t *testing.T) {
	w, clock, crystal := crystalTestWorld(t)
	player := addZonePlayer(w, 1, crystal.X, crystal.Y, 1000)
	w.showMob(player, crystal)
	event := w.corruptedCrystal
	now := clock.Now()
	event.deadline = now

	w.tickCorruptedCrystal(now)
	if event.phase != crystalLarge || !event.deadline.IsZero() || event.live != nil ||
		w.mobsByID[crystal.ID] != nil {
		t.Fatal("expired encounter did not remove its live crystal and reset the event")
	}
	if _, visible := player.Visible[crystal.ID]; visible {
		t.Fatal("expired crystal remained visible to a nearby player")
	}
	if want := now.Add(time.Duration(event.config.RespawnSeconds) * time.Second); !event.due.Equal(want) {
		t.Fatalf("next spawn due=%v, want %v", event.due, want)
	}
}
