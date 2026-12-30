package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/lang"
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

func TestPartySummonAdmissionAndLandingAtGuildBorder(t *testing.T) {
	const skillID = 42
	const borderX, y uint16 = 2092, 2147
	catalog := reportTestCatalog(t)
	skill := catalog.Skills[skillID]
	rangeLimit := uint16(max(6, skill.Range))
	for _, tc := range []struct {
		name             string
		anchor, distance uint16
		level            uint32
		language         lang.Language
		admitted, moves  bool
	}{
		{name: "outside range", anchor: borderX - 1, distance: rangeLimit + 1, level: 150},
		{name: "above level limit", anchor: borderX - 1, distance: rangeLimit, level: 251, admitted: true},
		{name: "restricted anchor", anchor: borderX, distance: rangeLimit, level: 250, language: lang.Portuguese, admitted: true},
		{name: "range and level limits", anchor: borderX - 1, distance: rangeLimit, level: 250, admitted: true, moves: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			startX := tc.anchor - tc.distance
			caster, _ := networkedTestPlayer(1, "Foema", tc.anchor, y)
			target, _ := networkedTestPlayer(2, "Ally", startX, y)
			observer, _ := networkedTestPlayer(3, "Observer", tc.anchor-1, y+2)
			party := &Party{Members: []*Player{caster, target}}
			caster.Party, target.Party = party, party
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<(skillID%24)
			caster.Char.Score.Level, caster.Char.Score.Mastery[3] = 100, 50
			target.Char.Score.Level = tc.level
			applyScore(caster.Char)
			applyScore(target.Char)
			w := worldWithNetworkedPlayers(caster, target, observer)
			w.clock, w.language = newFakeClock(time.Unix(pvpTestStartUnix, 0)), tc.language
			w.terrain, w.skills, w.items = guildCityTerrain(), catalog.Skills, catalog.Items
			setGuildCityOwner(w, 0, 17)
			addGuildCityMember(w, caster, 17)
			w.showPlayerPair(caster, observer)
			w.showPlayerPair(target, observer)
			target.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
			target.Char.Equip[mountSlot].SetMountHP(81)
			w.syncCriaPet(target)
			hatchling := w.findCriaPet(target.ID)
			if hatchling == nil || !w.terrain.GuildArea(borderX, y) || w.terrain.GuildArea(borderX-1, y) {
				t.Fatal("fixture lacks the hatchling or the public/private boundary")
			}
			petX, petY := hatchling.X, hatchling.Y
			for _, p := range []*Player{caster, target, observer} {
				drainPlayerPackets(p)
			}
			if pvpTestCast(t, w, caster, target, skillID) != tc.admitted {
				t.Fatal("unexpected skill admission")
			}
			if tc.moves {
				// The east neighbor is checked first and belongs to another guild.
				wantX := tc.anchor - 1
				if target.X != wantX || target.Y != y || target.Char.X != wantX || target.Char.Y != y ||
					w.findCriaPet(target.ID) != hatchling || hatchling.HP != 81 ||
					chebyshev(target.X, target.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
					t.Fatalf("pull did not use the public fallback with its existing hatchling: %d,%d", target.X, target.Y)
				}
				return
			}
			if target.X != startX || target.Y != y || target.Char.X != startX || target.Char.Y != y ||
				w.findCriaPet(target.ID) != hatchling || hatchling.X != petX || hatchling.Y != petY ||
				target.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("failed pull changed positions or sent a public effect")
			}
			if tc.admitted && panelText(t, caster) != w.msg("_WG_Teleport_Could_Not_Completed") {
				t.Fatal("admitted pull did not send its localized refusal")
			}
			if caster.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("failed pull sent an extra packet")
			}
		})
	}
}

func TestPartySummonSkipsOccupiedLandingsAcrossInstalledGuildBorders(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	const skillID = 42
	skills := reportTestCatalog(t).Skills
	type tile = [2]uint16
	for city, border := range []struct {
		name                               string
		anchor, origin, restricted, backup tile
		publicBeforeBackup                 []tile
	}{
		{name: "Armia", anchor: tile{2088, 2135}, origin: tile{2083, 2135},
			restricted: tile{2088, 2136}, backup: tile{2088, 2134}, publicBeforeBackup: []tile{{2089, 2135}}},
		{name: "Azran", anchor: tile{2540, 1712}, origin: tile{2535, 1712},
			restricted: tile{2540, 1711}, backup: tile{2539, 1713}, publicBeforeBackup: []tile{{2541, 1712}, {2539, 1712}, {2540, 1713}}},
		{name: "Erion", anchor: tile{2460, 1984}, origin: tile{2455, 1984},
			restricted: tile{2460, 1983}, backup: tile{2459, 1985}, publicBeforeBackup: []tile{{2461, 1984}, {2459, 1984}, {2460, 1985}}},
		{name: "Nippleheim", anchor: tile{3632, 3122}, origin: tile{3637, 3122},
			restricted: tile{3631, 3122}, backup: tile{3632, 3123}, publicBeforeBackup: []tile{{3633, 3122}}},
		{name: "Noatum", anchor: tile{1058, 1751}, origin: tile{1053, 1751},
			restricted: tile{1058, 1752}, backup: tile{1058, 1750}, publicBeforeBackup: []tile{{1057, 1751}}},
	} {
		t.Run(border.name, func(t *testing.T) {
			for _, position := range append([]tile{border.anchor, border.origin, border.backup}, border.publicBeforeBackup...) {
				if terrain.GuildArea(position[0], position[1]) || !terrain.HeightCompatible(border.anchor[0], border.anchor[1], position[0], position[1]) {
					t.Fatalf("the installed public tile changed: %v", position)
				}
			}
			if !terrain.GuildArea(border.restricted[0], border.restricted[1]) ||
				!terrain.HeightCompatible(border.anchor[0], border.anchor[1], border.restricted[0], border.restricted[1]) {
				t.Fatalf("the neighboring private tile changed: %v", border.restricted)
			}
			for _, occupied := range []bool{false, true} {
				caster, _ := networkedTestPlayer(1, "Foema", border.anchor[0], border.anchor[1])
				target, _ := networkedTestPlayer(2, "Ally", border.origin[0], border.origin[1])
				party := &Party{Members: []*Player{caster, target}}
				caster.Party, target.Party = party, party
				caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<(skillID%24)
				w := worldWithNetworkedPlayers(caster, target)
				w.clock, w.terrain, w.skills = newFakeClock(time.Unix(pvpTestStartUnix, 0)), terrain, skills
				setGuildCityOwner(w, city, 17)
				addGuildCityMember(w, caster, 17)
				want := border.publicBeforeBackup[0]
				if occupied {
					for index, position := range border.publicBeforeBackup {
						addPvPTestPlayer(w, uint16(3+index), "Occupant", position[0], position[1])
					}
					want = border.backup
				}
				if !pvpTestCast(t, w, caster, target, skillID) || target.X != want[0] || target.Y != want[1] ||
					target.Char.X != want[0] || target.Char.Y != want[1] {
					t.Fatalf("occupied=%v: Party Summon landed at (%d,%d), want %v", occupied, target.X, target.Y, want)
				}
			}
		})
	}
}

func TestCombatAndRevivalLandingsAtGuildBorder(t *testing.T) {
	const anchorX, publicY uint16 = 2088, 2135
	const fromEast, fromWest uint16 = 2092, 2084
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	fixture := pvpCatalogFixture{catalog: reportTestCatalog(t), terrain: terrain}
	for _, skill := range []struct {
		name      string
		id, class int
		jump, pve bool
	}{
		{name: "Divine Fury", id: 6},
		{name: "Explosion Bash PvP", id: 22, jump: true},
		{name: "Explosion Bash PvE", id: 22, jump: true, pve: true},
		{name: "Bless Revival", id: 31, class: 1},
	} {
		t.Run(skill.name, func(t *testing.T) {
			for _, site := range []struct {
				name             string
				originX, anchorY uint16
				wantX, wantY     uint16
				occupyEast       bool
			}{
				{name: "open public landing", originX: fromEast, anchorY: publicY, wantX: anchorX + 1, wantY: publicY},
				{name: "occupied public landing", originX: fromEast, anchorY: publicY, wantX: anchorX, wantY: publicY - 1, occupyEast: true},
				{name: "restricted anchor", originX: fromWest, anchorY: publicY + 1, wantX: fromWest, wantY: publicY},
			} {
				t.Run(site.name, func(t *testing.T) {
					originX := site.originX
					w, caster, target, _ := fixture.duel(skill.class, 2)
					anchor, traveler := caster, target
					if skill.jump {
						anchor, traveler = target, caster
					}
					anchor.X, anchor.Y, anchor.Char.X, anchor.Char.Y = anchorX, site.anchorY, anchorX, site.anchorY
					traveler.X, traveler.Y, traveler.Char.X, traveler.Char.Y = originX, publicY, originX, publicY
					if skill.pve {
						anchor.X, anchor.Y, anchor.Char.X, anchor.Char.Y = originX, publicY-3, originX, publicY-3
					}
					w.updatePlayerSpatial(anchor)
					w.updatePlayerSpatial(traveler)
					setGuildCityOwner(w, 0, 17)
					addGuildCityMember(w, anchor, 17)
					if w.guildCityAreaAllowed(traveler.Char, anchorX, publicY+1) ||
						!terrain.HeightCompatible(anchorX, publicY, anchorX, publicY+1) {
						t.Fatal("fixture lost the restricted walkable neighbor")
					}
					if site.occupyEast {
						addPvPTestPlayer(w, 3, "Occupant", anchorX+1, publicY)
					}
					observer := addPvPTestPlayer(w, 4, "Observer", originX, publicY-2)
					w.showPlayerPair(traveler, observer)
					if skill.id == 31 {
						party := &Party{Members: []*Player{caster, target}}
						caster.Party, target.Party = party, party
						setPlayerCurHP(target.Char, 0)
						target.DeadAt = w.now()
					} else if !skill.pve {
						// Enable PvP at the two endpoints in this test only. Preserve the guild flags.
						w.terrain.Attribute = append([]byte(nil), terrain.Attribute...)
						for _, p := range []*Player{caster, target} {
							cell := int(p.Y)/4*model.AttributeWidth + int(p.X)/4
							w.terrain.Attribute[cell] = w.terrain.Attribute[cell]&^0x01 | 0x40
						}
					}
					drainPlayerPackets(traveler)
					drainPlayerPackets(observer)
					if skill.pve {
						mob := &Mob{ID: 1502, X: anchorX, Y: site.anchorY, HP: 50000,
							Def: testNPCDef(model.Score{MaxHP: 50000}), GenerIndex: -1}
						mob.Def.Tipo = model.TipoMonstro
						w.registerMobSpatial(mob)
						pvpTestFrame(t, w, caster, wire.SkillHit(caster.ID, mob.ID, caster.X, caster.Y, mob.X, mob.Y,
							0, 0, 0, 0, int16(skill.id), 5, 1))
						if caster.SkillReady[skill.id].IsZero() || mob.HP >= 50000 {
							t.Fatal("the monster cast did not apply damage")
						}
					} else {
						beforeHP := playerCurHP(target.Char)
						if !pvpTestCast(t, w, caster, target, skill.id) {
							t.Fatal("the fixture did not admit the skill")
						}
						if skill.id == 31 {
							if playerCurHP(target.Char) != playerMaxHP(target.Char)/2 || !target.DeadAt.IsZero() {
								t.Fatal("Bless Revival did not restore the ally")
							}
						} else if hp := playerCurHP(target.Char); hp == 0 || skill.jump && hp >= beforeHP {
							t.Fatalf("the target must take damage and survive: before=%d after=%d", beforeHP, hp)
						}
					}
					if traveler.X != site.wantX || traveler.Y != site.wantY ||
						traveler.Char.X != site.wantX || traveler.Char.Y != site.wantY {
						t.Fatalf("landed at (%d,%d), want (%d,%d)", traveler.X, traveler.Y, site.wantX, site.wantY)
					}
					for _, viewer := range []*Player{traveler, observer} {
						warps := 0
						for _, packet := range readPvPTestPackets(t, viewer) {
							header := wire.ParseHeader(packet)
							if header.Type == wire.OpAction && header.ID == traveler.ID && binary.LittleEndian.Uint32(packet[20:24]) == 1 {
								warps++
								if binary.LittleEndian.Uint16(packet[24:26]) != site.wantX || binary.LittleEndian.Uint16(packet[26:28]) != site.wantY {
									t.Fatal("warp packet disagrees with the server position")
								}
							}
						}
						wantActions := 0
						if site.wantX != originX || site.wantY != publicY {
							wantActions++
						}
						if skill.id == 31 {
							// Revival publishes a final stop after replacing the corpse.
							wantActions++
						}
						if warps != wantActions {
							t.Fatalf("%s received %d position actions, want %d", viewer.Char.Name, warps, wantActions)
						}
					}
				})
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
	w.showPlayerPair(caster, peer)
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

func TestIllusionDispatcherAtPublicAndPrivateBoundaries(t *testing.T) {
	const skillID = 73
	const roomID = "illusion-room"
	type tile = [2]uint16
	terrain := loadFollowerBoundaryTerrain(t)
	skills := reportTestCatalog(t).Skills
	for _, tc := range []struct {
		name, space          string
		origin, anchor, want tile
		open                 []tile
	}{
		{"public-east", "", tile{2100, 2100}, tile{2108, 2100}, tile{2106, 2100}, []tile{{2109, 2100}, {2106, 2100}}},
		{"public-west", "", tile{2100, 2100}, tile{2092, 2100}, tile{2092, 2102}, []tile{{2091, 2100}, {2090, 2100}, {2092, 2102}}},
		{"range-exhausted", "", tile{2100, 2100}, tile{2108, 2100}, tile{}, []tile{{2109, 2100}, {2110, 2100}}},
		{"only-caster-tile", "", tile{2100, 2100}, tile{2101, 2100}, tile{}, []tile{{2100, 2100}}},
		{"challenge-east", challengeSpace, tile{194, 4036}, tile{195, 4036}, tile{195, 4037}, []tile{{196, 4036}, {194, 4036}, {195, 4037}}},
		{"challenge-west", challengeSpace, tile{143, 4036}, tile{142, 4036}, tile{142, 4037}, []tile{{143, 4036}, {141, 4036}, {142, 4037}}},
		{"challenge-exhausted", challengeSpace, tile{194, 4036}, tile{195, 4036}, tile{}, []tile{{196, 4036}, {194, 4036}}},
		{"separate-rooms", roomID, tile{2100, 2100}, tile{2108, 2100}, tile{2107, 2100}, []tile{{2107, 2100}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y := tc.origin[0], tc.origin[1]
			caster, _ := networkedTestPlayer(1, "Huntress", x, y)
			observer, _ := networkedTestPlayer(2, "Observer", x, y+3)
			players := []*Player{caster, observer}
			var outsiders []*Player
			if tc.space != "" {
				publicAt := tc.anchor
				if tc.space == roomID {
					publicAt = tc.want
				}
				public, _ := networkedTestPlayer(3, "Public", publicAt[0], publicAt[1])
				outsiders = append(outsiders, public)
				if tc.space == roomID {
					other, _ := networkedTestPlayer(4, "OtherRuntime", tc.want[0], tc.want[1])
					outsiders = append(outsiders, other)
				}
				players = append(players, outsiders...)
			}
			w := worldWithNetworkedPlayers(players...)
			w.clock = newFakeClock(time.Unix(pvpTestStartUnix, 0))
			w.terrain, w.skills = terrain, skills
			caster.Char.Class, caster.Char.LearnedSkill = 3, 1<<1
			saved := tc.origin
			switch tc.space {
			case challengeSpace:
				saved = tile{2100, 2100}
				caster.Char.X, caster.Char.Y = saved[0], saved[1]
				w.playerChallenge = &playerChallengeMatch{
					endsAt: w.now().Add(time.Minute),
					seats: map[*Player]challengeSeat{
						caster:   {session: caster.Session, id: caster.ID, char: caster.Char, x: saved[0], y: saved[1]},
						observer: {session: observer.Session, id: observer.ID, char: observer.Char, side: 1},
					},
				}
			case roomID:
				room := privateTestInstance(roomID, caster.ID)
				room.MemberIDs = append(room.MemberIDs, observer.ID)
				other := privateTestInstance("other", outsiders[1].ID)
				room.Config.Stages[0].X, room.Config.Stages[0].Y = x, y
				other.Config.Stages[0] = room.Config.Stages[0]
				w.itemInstances = map[string]*ItemInstance{roomID: room, "other": other}
				w.rebuildPlayerInstanceIndex()
			}
			if !w.showPlayerTo(observer, caster) {
				t.Fatal("fixture could not introduce the caster to its observer")
			}
			if !terrain.LineOfSight(x, y, tc.anchor[0], tc.anchor[1]) {
				t.Fatal("installed terrain blocked sight to the requested anchor")
			}
			drainPackets(observer)
			anchorX, anchorY := tc.anchor[0], tc.anchor[1]
			w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
			for tx := anchorX - 2; tx <= anchorX+2; tx++ {
				for ty := anchorY - 2; ty <= anchorY+2; ty++ {
					w.criticalTeleportTiles[criticalTile(tx, ty, tc.space)] = observer
				}
			}
			for _, at := range tc.open {
				if !terrain.HeightCompatible(anchorX, anchorY, at[0], at[1]) || !terrain.LineOfSight(x, y, at[0], at[1]) {
					t.Fatalf("test candidate %v is blocked by terrain", at)
				}
				delete(w.criticalTeleportTiles, criticalTile(at[0], at[1], tc.space))
			}
			before := playerCurMP(caster.Char)
			packet := wire.IllusionMove(caster.ID, x, y, anchorX, anchorY, 2)
			binary.LittleEndian.PutUint16(packet[:2], uint16(len(packet)))
			w.handle(command{s: caster.Session, pkt: packet})
			if w.security[caster.Session] != nil {
				t.Fatal("fixture packet was rejected at the ingress boundary")
			}
			for _, outsider := range outsiders {
				if outsider.hasVisible(caster.ID) || outsider.Session.QueuedPacketsForTest() != 0 {
					t.Fatalf("%s received movement from another runtime", outsider.Char.Name)
				}
			}
			if tc.want == (tile{}) {
				if (tile{caster.X, caster.Y}) != tc.origin || (tile{caster.Char.X, caster.Char.Y}) != saved ||
					playerCurMP(caster.Char) != before || !caster.SkillReady[skillID].IsZero() ||
					caster.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("rejected cast moved, spent MP, started a cooldown or published")
				}
				return
			}
			if tc.space != challengeSpace {
				saved = tc.want
			}
			if (tile{caster.X, caster.Y}) != tc.want || (tile{caster.Char.X, caster.Char.Y}) != saved ||
				playerCurMP(caster.Char) != before-uint32(skills[skillID].ManaSpent) ||
				!caster.SkillReady[skillID].Equal(w.now().Add(900*time.Millisecond)) {
				t.Fatalf("cast landed at (%d,%d), with saved (%d,%d) and %d MP, want %v and saved %v",
					caster.X, caster.Y, caster.Char.X, caster.Char.Y, playerCurMP(caster.Char), tc.want, saved)
			}
			for _, viewer := range []*Player{caster, observer} {
				assertCriticalPickupPacket(t, viewer, wire.IllusionMove(caster.ID, x, y, tc.want[0], tc.want[1], uint32(playerAttackRun(caster.Char)&0x0f)))
				for _, pkt := range readPvPTestPackets(t, viewer) {
					if wire.ParseHeader(pkt).Type == wire.OpIllusion {
						t.Fatal("duplicate authoritative cast animation")
					}
				}
			}
		})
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
			settleWrites(w)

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

func TestIllusionAdjustedManaAtEachBoundary(t *testing.T) {
	for _, mastery := range []uint32{0, 10, 50, 100} {
		for _, saving := range []uint32{15, 50, 90} {
			cost := 45 * (100 + mastery/2) / 100 * (100 - saving) / 100
			for _, balance := range []uint32{cost - 1, cost, cost + 3} {
				p, _ := networkedTestPlayer(1, "Huntress", 2200, 2200)
				w := worldWithNetworkedPlayers(p)
				p.Char.Class, p.Char.LearnedSkill = 3, 1<<1
				score := effectiveScore(p.Char)
				score.Mastery[1], score.SaveMana = mastery, saving
				setPlayerCurMP(p.Char, balance)
				w.skills = map[int]model.SkillDef{73: {Index: 73, ManaSpent: 45}}
				w.onIllusionMove(p, wire.IllusionMove(p.ID, p.X, p.Y, 2205, 2200, 2))
				want := balance
				if balance >= cost {
					want -= cost
				}
				if (p.X == 2205) != (balance >= cost) || playerCurMP(p.Char) != want ||
					p.SkillReady[73].IsZero() != (balance < cost) {
					t.Fatalf("mastery=%d saving=%d balance=%d cost=%d x=%d mp=%d", mastery, saving, balance, cost, p.X, playerCurMP(p.Char))
				}
			}
		}
	}
}
