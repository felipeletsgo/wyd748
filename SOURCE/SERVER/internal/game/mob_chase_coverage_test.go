package game

import (
	"testing"
	"time"
)

func TestChasePlayerWaitsForNextMoveDeadline(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	target, _ := networkedTestPlayer(1, "Target", 120, 100)
	mob := &Mob{ID: 1001, X: 100, Y: 100, NextMove: now.Add(time.Second)}
	w := testSpatialWorld([]*Mob{mob}, target)

	w.chasePlayer(mob, target, now)
	if mob.X != 100 || mob.Y != 100 || !mob.NextMove.Equal(now.Add(time.Second)) {
		t.Fatalf("chase moved before deadline: position=%d,%d next=%v", mob.X, mob.Y, mob.NextMove)
	}
}
