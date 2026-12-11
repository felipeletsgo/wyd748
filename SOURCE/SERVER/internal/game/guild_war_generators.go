package game

import (
	"strings"

	"wydgo/internal/model"
)

var noatumArena = warRect{1036, 1672, 1144, 1764}

// Match imported event markers independently of generator indices and spacing.
func generatorReservedForGuildWar(g model.NPCGener) bool {
	key := strings.ReplaceAll(strings.ToLower(generName(g.Leader)), " ", "")
	start := g.Segments[0]
	return (key == "towerofthor" || key == "torredethor") && noatumArena.contains(start.X, start.Y) ||
		key == "torredethor" && towerWarArena.contains(start.X, start.Y) ||
		key == "endlesstower" && start.X == 2507 && start.Y == 1873
}

func (w *World) generatorReservedForGuildWar(g model.NPCGener) bool {
	if generatorReservedForGuildWar(g) {
		return true
	}
	start, tower := g.Segments[0], w.npcRoles.TowerWar
	if strings.EqualFold(generName(g.Leader), generName(tower.Template)) && start.X == tower.X && start.Y == tower.Y {
		return true
	}
	for _, spawn := range w.npcRoles.NoatumTowers {
		if strings.EqualFold(generName(g.Leader), generName(spawn.Template)) && start.X == spawn.X && start.Y == spawn.Y {
			return true
		}
	}
	return false
}
