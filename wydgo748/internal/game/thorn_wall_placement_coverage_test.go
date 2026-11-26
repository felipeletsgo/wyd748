package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestCanCastThornWallRejectsInvalidTilesAndBlockedSight(t *testing.T) {
	tests := []struct {
		name   string
		player bool
		x, y   uint16
		block  func(*World)
	}{
		{name: "nil player", player: false, x: 2102, y: 2100},
		{name: "zero x", player: true, x: 0, y: 2100},
		{name: "zero y", player: true, x: 2102, y: 0},
		{name: "unwalkable destination", player: true, x: 2102, y: 2100, block: func(w *World) {
			w.terrain.Height[2100*model.TerrainWidth+2102] = model.TerrainBlockedByte
		}},
		{name: "blocked line of sight", player: true, x: 2103, y: 2100, block: func(w *World) {
			w.terrain.Height[2100*model.TerrainWidth+2101] = model.TerrainBlockedByte
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "Sephira", 2100, 2100)
			w := worldWithNetworkedPlayers(p)
			w.terrain = loadedFlatTerrain()
			if tc.block != nil {
				tc.block(w)
			}
			var player *Player
			if tc.player {
				player = p
			}
			if w.canCastThornWall(player, skillCastRequest{TargetX: tc.x, TargetY: tc.y}, model.SkillDef{Range: 6}) {
				t.Fatal("invalid Thorn Wall placement was accepted")
			}
		})
	}
}

func TestCanCastThornWallRespectsRuntimeSpecificOccupancy(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Private", 2100, 2100)
	public, _ := networkedTestPlayer(2, "Public", 2102, 2100)
	w := worldWithNetworkedPlayers(p, public)
	w.terrain = loadedFlatTerrain()
	room := &ItemInstance{RuntimeID: "private-room", MemberIDs: []uint16{p.ID}}
	w.itemInstances = map[string]*ItemInstance{room.RuntimeID: room}
	w.playerInstance = map[uint16]string{p.ID: room.RuntimeID}
	req := skillCastRequest{TargetX: 2102, TargetY: 2100}
	skill := model.SkillDef{Range: 6}

	if !w.canCastThornWall(p, req, skill) {
		t.Fatal("player in another runtime blocked this tile")
	}
	room.MemberIDs = append(room.MemberIDs, public.ID)
	w.playerInstance[public.ID] = room.RuntimeID
	if w.canCastThornWall(p, req, skill) {
		t.Fatal("player in the same runtime did not block this tile")
	}
}
