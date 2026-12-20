package game

import "wydgo/internal/model"

type followerDestinations map[*Mob]criticalTeleportTile

// Reserve mobile followers before the wave. A wall stays in its original room.
func (w *World) planRoomFollowers(members []*Player, positions [][2]uint16, stage model.VolatileInstanceStage, space string, tiles map[criticalTeleportTile]*Player, ignored map[*Player]struct{}) (followerDestinations, bool) {
	var planned followerDestinations
	for i, p := range members {
		for _, m := range w.summons {
			if m == nil || m.Dead || m.SummonerID != p.ID || m.SummonKind == summonKindThornWall {
				continue
			}
			x, y, ok := w.searchLanding(positions[i][0], positions[i][1], summonFollowDistance, func(x, y uint16) bool {
				return tiles[criticalTile(x, y, space)] == nil && (stage.AreaRadius <= 0 || instanceStageContains(stage, x, y)) && !w.positionOccupiedInGameplaySpace(x, y, space, nil, nil, ignored)
			})
			if !ok {
				return nil, false
			}
			if planned == nil {
				planned = make(followerDestinations)
			}
			tile := criticalTile(x, y, space)
			tiles[tile] = p
			planned[m] = tile
		}
	}
	return planned, true
}

func (w *World) retainRoomTiles(tiles map[criticalTeleportTile]*Player, ignored map[*Player]struct{}) (release func(), check func() error, ok bool) {
	if w.criticalTeleportTiles == nil {
		w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	}
	for t := range tiles {
		if w.criticalTeleportTiles[t] != nil {
			return nil, nil, false
		}
	}
	for t, p := range tiles {
		w.criticalTeleportTiles[t] = p
	}
	release = func() {
		for t, p := range tiles {
			if w.criticalTeleportTiles[t] == p {
				delete(w.criticalTeleportTiles, t)
			}
		}
	}
	check = func() error {
		for t, p := range tiles {
			x, y := t.xy()
			if w.criticalTeleportTiles[t] != p || w.positionOccupiedInGameplaySpace(x, y, t.space, nil, p, ignored) {
				return errCriticalPersistenceIdentity
			}
		}
		return nil
	}
	if check() != nil {
		release()
		return nil, nil, false
	}
	return release, check, true
}
