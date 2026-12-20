package game

// Public landings belong to the answer or exit transaction until settlement.
type exitTiles struct {
	world        *World
	destinations map[*Player]criticalTeleportTile
}

func (w *World) newExitTiles() exitTiles {
	return exitTiles{w, make(map[*Player]criticalTeleportTile)}
}

func (b exitTiles) reserve(p *Player, inst *ItemInstance) (uint16, uint16, bool) {
	w := b.world
	x, y, ok := w.resolvePlayerTeleportDestination(p, inst.Config.ExitX, inst.Config.ExitY)
	if !ok || w.criticalPlayerReserved(p) || w.positionOccupiedExcept(x, y, nil, p) {
		return 0, 0, false
	}
	tile := criticalTile(x, y, "")
	if _, duplicate := b.destinations[p]; duplicate || w.criticalTeleportTiles[tile] != nil {
		return 0, 0, false
	}
	if w.criticalTeleportTiles == nil {
		w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	}
	w.criticalTeleportTiles[tile] = p
	b.destinations[p] = tile
	return x, y, true
}

func (b exitTiles) check() error {
	for p, tile := range b.destinations {
		x, y := tile.xy()
		if b.world.criticalTeleportTiles[tile] != p || b.world.positionOccupiedExcept(x, y, nil, p) {
			return errCriticalPersistenceIdentity
		}
	}
	return nil
}

func (b exitTiles) release() {
	for p, tile := range b.destinations {
		if b.world.criticalTeleportTiles[tile] == p {
			delete(b.world.criticalTeleportTiles, tile)
		}
	}
}

func (w *World) reserveQuizDepartures(inst *ItemInstance, answers instanceQuizAnswers) (exitTiles, bool) {
	tiles := w.newExitTiles()
	for _, id := range inst.MemberIDs {
		p := w.playersByID[id]
		if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || answers.correct(p) {
			continue
		}
		if _, _, ok := tiles.reserve(p, inst); !ok {
			tiles.release()
			return tiles, false
		}
	}
	return tiles, true
}

func (b exitTiles) confirm() {
	b.release()
	for p := range b.destinations {
		clearAirMove(p)
		clearPublishedPlayerMove(p)
		b.world.preparePlayerTeleport(p)
	}
}
