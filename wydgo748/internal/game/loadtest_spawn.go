package game

import (
	"log"
	"sort"
	"strconv"
	"strings"

	"wydgo/internal/model"
)

const loadtestSpawnSectorShift = 7 // distribute bots across 128x128 public sectors

func (w *World) loadtestSpawnForAccount(accountName string, player *Player) (uint16, uint16) {
	points := w.publicMonsterSpawnPoints()
	start := loadtestGroupedSpawnPointIndex(accountName, w.loadtestAccountPrefix, len(points), w.loadtestSpawnGroupSize)
	for offset := range points {
		point := points[(start+offset)%len(points)]
		x, y := w.findFreePlayerPosition(point.X, point.Y, 32, player)
		if !inHiddenValley(x, y) && w.newbieZoneDestinationAllowed(player, x, y) {
			return x, y
		}
	}
	x, y := w.findFreePlayerPosition(w.loadtestSpawn.X, w.loadtestSpawn.Y, 32, player)
	if player != nil && player.Char != nil && (inHiddenValley(x, y) || !w.newbieZoneDestinationAllowed(player, x, y)) {
		_, x, y = w.homeCitySpawn(player.Char)
		return w.findFreePlayerPosition(x, y, 8, player)
	}
	return x, y
}

func (w *World) publicMonsterSpawnPoints() []model.CharacterSpawn {
	if w.loadtestSpawnReady {
		return w.loadtestSpawnPoints
	}
	w.loadtestSpawnReady = true
	sectors := make(map[uint32]model.CharacterSpawn)
	for _, mob := range w.mobs {
		if mob == nil || mob.Def == nil || !mob.Def.IsMonster() || mob.Dead || mob.HP == 0 || mob.InstanceID != "" {
			continue
		}
		if inHiddenValley(mob.X, mob.Y) {
			continue
		}
		sectorX, sectorY := mob.X>>loadtestSpawnSectorShift, mob.Y>>loadtestSpawnSectorShift
		key := uint32(sectorY)<<16 | uint32(sectorX)
		if _, exists := sectors[key]; !exists {
			sectors[key] = model.CharacterSpawn{X: mob.X, Y: mob.Y}
		}
	}
	keys := make([]uint32, 0, len(sectors))
	for key := range sectors {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	w.loadtestSpawnPoints = make([]model.CharacterSpawn, 0, len(keys))
	for _, key := range keys {
		w.loadtestSpawnPoints = append(w.loadtestSpawnPoints, sectors[key])
	}
	log.Printf("loadtest: public monster spawn sectors=%d; fallback=(%d,%d)",
		len(w.loadtestSpawnPoints), w.loadtestSpawn.X, w.loadtestSpawn.Y)
	return w.loadtestSpawnPoints
}

func loadtestAccountOrdinal(accountName, prefix string) int {
	accountName = strings.ToLower(strings.TrimSpace(accountName))
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	ordinal, err := strconv.Atoi(strings.TrimPrefix(accountName, prefix))
	if err != nil || ordinal < 1 {
		return 1
	}
	return ordinal
}

func loadtestSpawnPointIndex(accountName, prefix string, pointCount int) int {
	return loadtestGroupedSpawnPointIndex(accountName, prefix, pointCount, 1)
}

func loadtestGroupedSpawnPointIndex(accountName, prefix string, pointCount, groupSize int) int {
	if pointCount <= 1 {
		return 0
	}
	return ((loadtestAccountOrdinal(accountName, prefix) - 1) / max(groupSize, 1)) % pointCount
}
