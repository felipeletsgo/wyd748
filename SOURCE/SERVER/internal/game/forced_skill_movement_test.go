package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
)

func TestPartySummonRequiresFreeDestinationInTargetSpace(t *testing.T) {
	for _, scenario := range []struct {
		name    string
		runtime bool
		free    bool
	}{
		{name: "crowded public"},
		{name: "open public", free: true},
		{name: "crowded runtime", runtime: true},
		{name: "open runtime over public player", runtime: true, free: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			const anchorX, anchorY uint16 = 2100, 2100
			const summonSkill = 42
			caster, _ := networkedTestPlayer(1, "Summoner", anchorX, anchorY)
			target, _ := networkedTestPlayer(2, "Ally", anchorX+5, anchorY)
			party := &Party{Members: []*Player{caster, target}}
			caster.Party, target.Party = party, party
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<(summonSkill-24)
			players := []*Player{caster, target}
			if scenario.runtime && scenario.free {
				public, _ := networkedTestPlayer(3, "Public", anchorX+1, anchorY)
				players = append(players, public)
			}
			w := worldWithNetworkedPlayers(players...)
			w.skills = map[int]model.SkillDef{summonSkill: {
				Index: summonSkill, Delay: 1, MaxTarget: 1, Party: 1,
			}}
			if scenario.runtime {
				const runtime = "summon-test"
				w.itemInstances = map[string]*ItemInstance{runtime: {
					RuntimeID: runtime, MemberIDs: []uint16{caster.ID, target.ID},
				}}
			}
			w.terrain = model.TerrainMap{
				Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells),
			}
			for y := anchorY - 8; y <= anchorY+8; y++ {
				for x := anchorX - 8; x <= anchorX+8; x++ {
					w.terrain.Height[int(y)*model.TerrainWidth+int(x)] = model.TerrainBlockedByte
				}
			}
			w.terrain.Height[int(anchorY)*model.TerrainWidth+int(anchorX)] = 0
			// The target's original cell is outside the anchor's height range.
			w.terrain.Height[int(target.Y)*model.TerrainWidth+int(target.X)] = model.SpawnHeightRange
			wantX, wantY := target.X, target.Y
			if scenario.free {
				wantX = anchorX + 1
				w.terrain.Height[int(wantY)*model.TerrainWidth+int(wantX)] = 0
			}

			w.onSkillAttack(caster, skillCastRequest{Skill: summonSkill, TargetID: target.ID})

			if caster.SkillReady[summonSkill].IsZero() {
				t.Fatal("the fixture did not admit the cast")
			}
			if target.X != wantX || target.Y != wantY || target.Char.X != wantX || target.Char.Y != wantY {
				t.Fatalf("party summon moved to (%d,%d), want (%d,%d)", target.X, target.Y, wantX, wantY)
			}
		})
	}
}

func TestIllusionRejectsOccupiedDestinationInRuntime(t *testing.T) {
	const runtime = "illusion-test"
	const illusionSkill = 73
	caster, _ := networkedTestPlayer(1, "Huntress", 2100, 2100)
	caster.Char.Class, caster.Char.LearnedSkill = 3, 1<<1
	peer, _ := networkedTestPlayer(2, "Ally", 2110, 2100)
	w := worldWithNetworkedPlayers(caster, peer)
	w.itemInstances = map[string]*ItemInstance{runtime: {
		RuntimeID: runtime, MemberIDs: []uint16{caster.ID, peer.ID},
	}}
	w.skills = map[int]model.SkillDef{illusionSkill: {Index: illusionSkill, ManaSpent: 45}}
	const anchorX, anchorY uint16 = 2105, 2100
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	for y := anchorY - 2; y <= anchorY+2; y++ {
		for x := anchorX - 2; x <= anchorX+2; x++ {
			w.criticalTeleportTiles[criticalTile(x, y, runtime)] = peer
		}
	}
	packet := make([]byte, 28)
	binary.LittleEndian.PutUint16(packet[24:26], anchorX)
	binary.LittleEndian.PutUint16(packet[26:28], anchorY)
	oldX, oldY, oldMP := caster.X, caster.Y, playerCurMP(caster.Char)

	w.onIllusionMove(caster, packet)

	if caster.X != oldX || caster.Y != oldY || playerCurMP(caster.Char) != oldMP ||
		!caster.SkillReady[illusionSkill].IsZero() {
		t.Fatal("rejected Illusion changed position, mana or cooldown")
	}
	delete(w.criticalTeleportTiles, criticalTile(anchorX+1, anchorY, runtime))
	w.onIllusionMove(caster, packet)
	if caster.X != anchorX+1 || caster.Y != anchorY || playerCurMP(caster.Char) >= oldMP ||
		caster.SkillReady[illusionSkill].IsZero() {
		t.Fatal("Illusion did not use the available tile in the caster's runtime")
	}
}
