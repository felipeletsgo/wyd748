package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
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
	const startX, startY uint16 = 2200, 2200
	caster, _ := networkedTestPlayer(1, "Huntress", startX, startY)
	caster.Char.Class, caster.Char.LearnedSkill = 3, 1<<1
	peer, _ := networkedTestPlayer(2, "Ally", startX+10, startY)
	w := worldWithNetworkedPlayers(caster, peer)
	inst := privateTestInstance(runtime, caster.ID)
	inst.MemberIDs = append(inst.MemberIDs, peer.ID)
	w.itemInstances = map[string]*ItemInstance{runtime: inst}
	caster.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
	caster.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(caster)
	hatchling := w.findCriaPet(caster.ID)
	if hatchling == nil || !caster.hasVisible(hatchling.ID) || !peer.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the hatchling in the caster's runtime")
	}
	petX, petY := hatchling.X, hatchling.Y
	drainPlayerPackets(caster)
	drainPlayerPackets(peer)
	w.skills = map[int]model.SkillDef{illusionSkill: {Index: illusionSkill, ManaSpent: 45}}
	const anchorX, anchorY = startX + 5, startY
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
	if hatchling.X != petX || hatchling.Y != petY || caster.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("rejected Illusion changed hatchling position or sent packets")
	}
	delete(w.criticalTeleportTiles, criticalTile(anchorX+1, anchorY, runtime))
	w.onIllusionMove(caster, packet)
	if caster.X != anchorX+1 || caster.Y != anchorY || playerCurMP(caster.Char) >= oldMP ||
		caster.SkillReady[illusionSkill].IsZero() {
		t.Fatal("Illusion did not use the available tile in the caster's runtime")
	}
	if w.findCriaPet(caster.ID) != hatchling || hatchling.InstanceID != runtime || hatchling.HP != 81 ||
		chebyshev(caster.X, caster.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
		t.Fatal("Illusion left the hatchling behind or changed its state")
	}
	for _, viewer := range []*Player{caster, peer} {
		warped, created := false, false
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			if header.Type == wire.OpIllusion && header.ID == caster.ID {
				warped = true
			}
			if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
				if !warped || created || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
					binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
					t.Fatalf("%s received an early, duplicate or stale hatchling", viewer.Char.Name)
				}
				created = true
			}
		}
		if !created {
			t.Fatalf("%s did not receive the hatchling beside the caster", viewer.Char.Name)
		}
	}
}

func TestDivineFuryWarpBringsHatchling(t *testing.T) {
	const skillID = 6
	fixture := newPvPCatalogFixture(t)
	for _, name := range []string{"open landing", "occupied landing"} {
		t.Run(name, func(t *testing.T) {
			w, caster, target, _ := fixture.duel(0, 2)
			target.X, target.Char.X = caster.X+4, caster.X+4
			w.updatePlayerSpatial(target)
			target.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
			target.Char.Equip[mountSlot].SetMountHP(81)
			w.syncCriaPet(target)
			pet := w.findCriaPet(target.ID)
			if pet == nil || !target.hasVisible(pet.ID) || !caster.hasVisible(pet.ID) {
				t.Fatal("fixture did not publish the target's hatchling")
			}
			targetX, targetY := target.X, target.Y
			oldPetX, oldPetY := pet.X, pet.Y
			pet.X, pet.Y = targetX+2, targetY
			w.moveMobSpatial(pet, oldPetX, oldPetY)
			petX, petY := pet.X, pet.Y
			blocked := name == "occupied landing"
			if blocked {
				// The public landing search includes four fallback rings.
				const searchRadius = 6
				w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
				for y := caster.Y - searchRadius; y <= caster.Y+searchRadius; y++ {
					for x := caster.X - searchRadius; x <= caster.X+searchRadius; x++ {
						w.criticalTeleportTiles[criticalTile(x, y, "")] = caster
					}
				}
			}
			drainPlayerPackets(caster)
			drainPlayerPackets(target)

			if !pvpTestCast(t, w, caster, target, skillID) {
				t.Fatal("fixture did not admit Divine Fury")
			}
			if w.findCriaPet(target.ID) != pet || pet.HP != 81 || pet.InstanceID != "" {
				t.Fatal("Divine Fury changed the hatchling's identity, HP or runtime")
			}
			if blocked {
				if target.X != targetX || target.Y != targetY || pet.X != petX || pet.Y != petY {
					t.Fatal("blocked landing moved the target or hatchling")
				}
			} else if target.X == targetX || chebyshev(target.X, target.Y, pet.X, pet.Y) > summonFollowDistance {
				t.Fatal("the pull did not bring the hatchling beside its owner")
			}
			for _, viewer := range []*Player{target, caster} {
				warped, created := false, false
				for _, packet := range readPvPTestPackets(t, viewer) {
					header := wire.ParseHeader(packet)
					if header.Type == wire.OpAction && header.ID == target.ID && binary.LittleEndian.Uint32(packet[20:24]) == 1 {
						warped = true
					}
					if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == pet.ID {
						if !warped || created || binary.LittleEndian.Uint16(packet[12:14]) != pet.X ||
							binary.LittleEndian.Uint16(packet[14:16]) != pet.Y {
							t.Fatalf("%s received an early, duplicate or stale hatchling", viewer.Char.Name)
						}
						created = true
					}
				}
				if warped == blocked || created == blocked {
					t.Fatalf("%s received warp=%t, hatchling=%t for %s", viewer.Char.Name, warped, created, name)
				}
			}
		})
	}
}

func TestExplosionBashWarpBringsHatchling(t *testing.T) {
	const skillID = 22
	fixture := newPvPCatalogFixture(t)
	for _, targetKind := range []string{"player", "monster"} {
		t.Run(targetKind, func(t *testing.T) {
			w, caster, viewer, _ := fixture.duel(0, 1)
			anchorX, anchorY := caster.X+3, caster.Y
			targetID := viewer.ID
			if targetKind == "player" {
				viewer.X, viewer.Char.X = anchorX, anchorX
				w.updatePlayerSpatial(viewer)
			} else {
				mob := &Mob{ID: 1502, X: anchorX, Y: anchorY, HP: 50000,
					Def: testNPCDef(model.Score{MaxHP: 50000}), GenerIndex: -1}
				mob.Def.Tipo = model.TipoMonstro
				w.registerMobSpatial(mob)
				targetID = mob.ID
			}
			caster.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
			caster.Char.Equip[mountSlot].SetMountHP(81)
			w.syncCriaPet(caster)
			pet := w.findCriaPet(caster.ID)
			if pet == nil || !caster.hasVisible(pet.ID) || !viewer.hasVisible(pet.ID) {
				t.Fatal("fixture did not publish the hatchling")
			}
			oldPetX, oldPetY := pet.X, pet.Y
			pet.X = caster.X - 6
			w.moveMobSpatial(pet, oldPetX, oldPetY)
			oldCasterX, oldCasterY := caster.X, caster.Y
			drainPlayerPackets(caster)
			drainPlayerPackets(viewer)

			w.onSkillAttack(caster, skillCastRequest{Skill: skillID, TargetID: targetID,
				TargetX: anchorX, TargetY: anchorY, Motion: 5})

			if caster.X == oldCasterX && caster.Y == oldCasterY {
				t.Fatal("fixture did not admit the warp")
			}
			if w.findCriaPet(caster.ID) != pet || pet.HP != 81 ||
				chebyshev(caster.X, caster.Y, pet.X, pet.Y) > summonFollowDistance {
				t.Fatal("warp left the hatchling behind or changed its state")
			}
			for _, player := range []*Player{caster, viewer} {
				warped, created := false, false
				for _, packet := range readPvPTestPackets(t, player) {
					header := wire.ParseHeader(packet)
					if header.Type == wire.OpAction && header.ID == caster.ID &&
						binary.LittleEndian.Uint32(packet[20:24]) == 1 {
						warped = true
					}
					if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == pet.ID {
						if !warped || created || binary.LittleEndian.Uint16(packet[12:14]) != pet.X ||
							binary.LittleEndian.Uint16(packet[14:16]) != pet.Y {
							t.Fatalf("%s received an early, duplicate or stale hatchling", player.Char.Name)
						}
						created = true
					}
				}
				if !created {
					t.Fatalf("%s did not receive the hatchling beside the caster", player.Char.Name)
				}
			}
		})
	}
}
