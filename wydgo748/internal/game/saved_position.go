package game

import (
	"errors"

	"wydgo/internal/model"
)

const savedPositionRestrictedMessage = "You cannot use this item here."

var errSavedPositionRestricted = errors.New("restricted saved position")

// TMSRVIN 7.59 uses this full region for the closed Kefra passage. The Hall
// bounds follow the connected walkable floor reached by the 7.48 ticket portal.
var kefraWarpRegion = warRect{2176, 3840, 2560, 4096}
var kefraHall = warRect{2341, 3899, 2391, 3953}

// Fifth BASE_GetArena row in both TMSRVIN 0x63A060 and WYD.exe 0x5BE158.
var nativeNoatumArena = warRect{4000, 4000, 4010, 4010}

// MODERNIZACAO_COMPATIVEL: keep the native volatile 12/13 checks and apply
// the same boundary to configured 7.48 quest, event and instance rooms.
func (w *World) canSaveGemPosition(p *Player) bool {
	x, y := p.X, p.Y
	return w.gameplaySpaceForPlayer(p) == "" && !w.savedPositionAreaBlocked(x, y) &&
		(!w.terrain.GuildArea(x, y) || savedPositionLevelExempt(p.Char))
}

func (w *World) canWarpToSavedPosition(ch *model.Char, x, y uint16) bool {
	const noWarpAttribute = 0x04
	return !w.savedPositionAreaBlocked(x, y) &&
		(!kefraWarpRegion.contains(x, y) || w.kefraDefeated()) &&
		(w.terrain.AttributeAt(x, y)&noWarpAttribute == 0 || savedPositionLevelExempt(ch))
}

func savedPositionLevelExempt(ch *model.Char) bool {
	return ch.Score != nil && ch.Score.Level >= 1000
}

func (w *World) savedPositionAreaBlocked(x, y uint16) bool {
	if x == 0 || y == 0 || x >= model.TerrainWidth || y >= model.TerrainHeight || !w.terrain.Walkable(x, y) ||
		w.questZoneAt(x, y) != nil || w.clearAreaAt(x, y) != nil ||
		inHiddenValley(x, y) || kefraHall.contains(x, y) {
		return true
	}
	// The original scroll excludes these sectors. The 7.59 Hidden Ruins
	// exception requires equipment that does not exist in the 7.48 catalog.
	if (x>>7 == 8 && y>>7 == 13) || (x>>7 == 17 && y>>7 == 28) ||
		(x >= 1024 && x <= 1408 && y <= 384) {
		return true
	}
	if oxArena.contains(x, y) || challengeArena.contains(x, y) || colosseumArea.contains(x, y) ||
		noatumArena.contains(x, y) || towerWarArena.contains(x, y) || nativeNoatumArena.contains(x, y) {
		return true
	}
	for _, zone := range homeCityZones {
		if zone.area.contains(x, y) {
			return true
		}
	}
	for _, zone := range cityWarZones {
		if zone.arena.contains(x, y) {
			return true
		}
	}
	for _, config := range w.volatiles.Instances {
		if instanceRoomContainsPosition(&config, x, y) {
			return true
		}
	}
	for _, rule := range w.volatiles.Rules {
		if instanceRoomContainsPosition(rule.Instance, x, y) {
			return true
		}
	}
	for _, rule := range w.volatiles.Items {
		if instanceRoomContainsPosition(rule.Instance, x, y) {
			return true
		}
	}
	for _, instance := range w.itemInstances {
		if instance != nil && instanceRoomContainsPosition(&instance.Config, x, y) {
			return true
		}
	}
	return false
}

func instanceRoomContainsPosition(config *model.VolatileInstance, x, y uint16) bool {
	for _, stage := range instanceStages(config) {
		if (x == stage.X && y == stage.Y) || instanceStageContains(stage, x, y) {
			return true
		}
	}
	return false
}
