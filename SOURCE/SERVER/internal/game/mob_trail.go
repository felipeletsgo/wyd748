package game

import "time"

// mobTrailLag covers the round trip and frame delay between the authoritative
// walk and the position that a client draws when it attacks.
const mobTrailLag = 500 * time.Millisecond

// mobTrailReach bounds the distance between a drawn tile and Mob.X/Y: one full
// walk plus the tiles of the previous walk that the lag allowance retains.
const mobTrailReach = 2*maxMobMoveSpeed + maxMobMoveSpeed/2

// mobTrailTile is one tile of the published walk. The mob occupies it from
// since until the next entry begins.
type mobTrailTile struct {
	x, y  uint16
	since time.Time
}

// mobTrail stays behind a pointer because Mob values are compared and copied.
type mobTrail struct {
	tiles []mobTrailTile
}

// recordTrail keeps the tiles of a published walk. Mob.X and Mob.Y already
// hold the destination, while clients draw one step per interval.
func (m *Mob) recordTrail(fromX, fromY uint16, steps [][2]uint16, interval time.Duration, now time.Time) {
	if m.trail == nil {
		m.trail = &mobTrail{}
	}
	tiles, start := m.trail.tiles, now
	if last := len(tiles) - 1; last < 0 || tiles[last].x != fromX || tiles[last].y != fromY {
		// A spawn, landing or teleport starts a new walk.
		tiles = append(tiles[:0], mobTrailTile{x: fromX, y: fromY})
	} else {
		if tiles[last].since.After(now) {
			// The client finishes the walk that it already draws.
			start = tiles[last].since
		}
		expired, cutoff := 0, now.Add(-mobTrailLag)
		for expired < last && tiles[expired+1].since.Before(cutoff) {
			expired++
		}
		tiles = append(tiles[:0], tiles[expired:]...)
	}
	for i, step := range steps {
		tiles = append(tiles, mobTrailTile{x: step[0], y: step[1],
			since: start.Add(time.Duration(i+1) * interval)})
	}
	m.trail.tiles = tiles
}

// visitAttackTiles visits each tile where a client can draw the mob now. The
// destination comes first: a client that just received the mob draws it there.
// It stops when visit returns true.
func (m *Mob) visitAttackTiles(now time.Time, visit func(x, y uint16) bool) {
	if visit(m.X, m.Y) || m.trail == nil {
		return
	}
	tiles := m.trail.tiles
	last := len(tiles) - 1
	if last < 0 || tiles[last].x != m.X || tiles[last].y != m.Y {
		return
	}
	cutoff := now.Add(-mobTrailLag)
	for i := last - 1; i >= 0; i-- {
		if tiles[i].since.After(now) {
			continue
		}
		if tiles[i+1].since.Before(cutoff) || visit(tiles[i].x, tiles[i].y) {
			return
		}
	}
}

// attackTile returns the first tile where a client can draw the mob now and
// accept holds. The attack is judged there, not at the end of the walk.
func (m *Mob) attackTile(now time.Time, accept func(x, y uint16) bool) (tileX, tileY uint16, ok bool) {
	m.visitAttackTiles(now, func(x, y uint16) bool {
		if ok = accept(x, y); ok {
			tileX, tileY = x, y
		}
		return ok
	})
	return tileX, tileY, ok
}

// physicalMobReach checks the reported target tile, range and line of sight
// against the walk that the server published. It returns the accepted tile and
// an empty reason, or the discard reason. The reported tile only selects among
// server-owned tiles; it never becomes a position.
func (w *World) physicalMobReach(p *Player, m *Mob, req skillCastRequest, maxRange int, now time.Time) (uint16, uint16, string) {
	reported := req.TargetX != 0 && req.TargetY != 0
	reason := attackDiscardTargetPosition
	tileX, tileY, ok := m.attackTile(now, func(x, y uint16) bool {
		switch {
		case reported && chebyshev(req.TargetX, req.TargetY, x, y) > 1:
			return false
		case chebyshev(p.X, p.Y, x, y) > maxRange:
			if reason == attackDiscardTargetPosition {
				reason = attackDiscardRange
			}
			return false
		case !w.combatLineOfSight(p.X, p.Y, x, y):
			reason = attackDiscardLineOfSight
			return false
		}
		return true
	})
	if ok {
		reason = ""
	}
	return tileX, tileY, reason
}

// skillMobTile returns the tile that a cast reaches. It prefers the tile that
// the client aimed at, because that tile centers the area. Some skills report
// the caster or the ground, so the report never rejects a reachable target.
func (w *World) skillMobTile(p *Player, m *Mob, req skillCastRequest, castRange int, now time.Time) (uint16, uint16, bool) {
	reachable := func(x, y uint16) bool {
		return chebyshev(p.X, p.Y, x, y) <= castRange && w.combatLineOfSight(p.X, p.Y, x, y)
	}
	if req.TargetX != 0 && req.TargetY != 0 {
		if x, y, ok := m.attackTile(now, func(x, y uint16) bool {
			return chebyshev(req.TargetX, req.TargetY, x, y) <= 1 && reachable(x, y)
		}); ok {
			return x, y, true
		}
	}
	return m.attackTile(now, reachable)
}
