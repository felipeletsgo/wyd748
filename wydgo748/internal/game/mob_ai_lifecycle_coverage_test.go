package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestTickMobRoutesSkipsUnreadyPatrols(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		edit      func(*Mob)
		shard     int
		shardSize int
	}{
		{name: "other shard", shard: 1, shardSize: 2},
		{name: "dead", edit: func(m *Mob) { m.Dead = true }},
		{name: "already targeting", edit: func(m *Mob) { m.TargetID = 77 }},
		{name: "no route", edit: func(m *Mob) { m.RouteType = 0 }},
		{name: "waiting at segment", edit: func(m *Mob) { m.WaitUntil = now.Add(time.Second) }},
		{name: "movement deadline", edit: func(m *Mob) { m.NextMove = now.Add(time.Second) }},
		{name: "incomplete route", edit: func(m *Mob) { m.Segments[2] = model.GenerSegment{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mob := &Mob{ID: 1000, X: 10, Y: 10, RouteType: 1, SegmentProgress: 0}
			mob.Segments[0] = model.GenerSegment{X: 10, Y: 10}
			mob.Segments[2] = model.GenerSegment{X: 12, Y: 12}
			if tc.edit != nil {
				tc.edit(mob)
			}
			world := testSpatialWorld([]*Mob{mob})
			world.activeMobs[mob.ID] = mob

			world.tickMobRoutes(now, tc.shard, tc.shardSize)

			if mob.X != 10 || mob.Y != 10 || mob.SegmentProgress != 0 {
				t.Fatalf("skipped patrol changed route state: pos=(%d,%d) segment=%d", mob.X, mob.Y, mob.SegmentProgress)
			}
		})
	}
}

func TestTickMobRoutesPausesAtWaypoint(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	mob := &Mob{ID: 1000, X: 12, Y: 12, RouteType: 1, SegmentProgress: 0}
	mob.Segments[0] = model.GenerSegment{X: 10, Y: 10}
	mob.Segments[2] = model.GenerSegment{X: 12, Y: 12, Wait: 5}
	world := testSpatialWorld([]*Mob{mob})
	world.activeMobs[mob.ID] = mob

	world.tickMobRoutes(now, 0, 1)

	if mob.SegmentProgress != 2 || !mob.WaitUntil.Equal(now.Add(5*time.Second)) || mob.X != 12 || mob.Y != 12 {
		t.Fatalf("waypoint state segment=%d wait=%s pos=(%d,%d)", mob.SegmentProgress, mob.WaitUntil, mob.X, mob.Y)
	}
}
