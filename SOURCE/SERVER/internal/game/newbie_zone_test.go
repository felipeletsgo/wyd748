package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// trainingFieldTerrain marks the native training field (attribute 0x80) on a
// flat, walkable map.
func trainingFieldTerrain() model.TerrainMap {
	terrain := loadedFlatTerrain()
	for y := 1932; y <= 2048; y += 4 {
		for x := 2064; x <= 2156; x += 4 {
			terrain.Attribute[(y/4)*model.AttributeWidth+x/4] |= 0x80
		}
	}
	return terrain
}

func TestNewbieZoneEligibilityUsesDisplayedLevel35(t *testing.T) {
	for _, tc := range []struct {
		level     uint32
		evolution string
		want      bool
	}{
		{0, "", true},
		{33, "mortal", true},  // displayed 34
		{34, "mortal", false}, // displayed 35
		{0, "arch", false},
	} {
		ch := &model.Char{Score: &model.Score{Level: tc.level}, Evolution: tc.evolution}
		if got := newbieZoneEligible(ch); got != tc.want {
			t.Fatalf("level %d %q: eligible=%t, want %t", tc.level, tc.evolution, got, tc.want)
		}
	}
}

func TestNewArchEntersArmiaOutsideTrainingField(t *testing.T) {
	w, p, _ := newAscensionWorld(t)
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	w.terrain = terrain
	prepareArchCandidate(p, 0)
	if !settled(w, w.createArch(p.Session, p)) || p.InWorld || len(p.Account.Chars) < 2 || !isArch(&p.Account.Chars[1]) {
		t.Fatal("ascension did not create an Arch and return to selection")
	}
	w.onEnterWorld(p.Session, enterWorldPacket(1))
	if !p.InWorld || p.CharSlot != 1 || !isArch(p.Char) ||
		chebyshev(p.X, p.Y, 2091, 2100) > armiaSpawnSpread || terrain.NewbieZone(p.X, p.Y) {
		t.Fatalf("Arch did not enter Armia outside the training field: slot=%d position=(%d,%d)", p.CharSlot, p.X, p.Y)
	}
	for {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) {
			t.Fatal("missing valid Arch entry confirmation")
		}
		if wire.ParseHeader(packet).Type == wire.OpEnterWorld {
			if binary.LittleEndian.Uint16(packet[12:14]) != p.X || binary.LittleEndian.Uint16(packet[14:16]) != p.Y {
				t.Fatal("client entry confirmation did not use the same Armia position")
			}
			break
		}
	}
}

func TestArchEntrySkipsTrainingFieldLanding(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		name := "safe neighbor"
		if blocked {
			name = "no safe neighbor"
		}
		t.Run(name, func(t *testing.T) {
			w, p, session := newEnterWorldPlayer(t, 100, 1000)
			w.terrain = loadedFlatTerrain()
			const city = 2
			ch := &p.Account.Chars[0]
			ch.Evolution = archEvolution
			ch.Score.Level = 0
			stageHomeCity(ch, city)
			x, y := cityWarZones[city].exitX, cityWarZones[city].exitY
			radius := 0
			if blocked {
				radius = 8
			}
			for ax := (int(x) - radius) / 4; ax <= (int(x)+radius)/4; ax++ {
				for ay := (int(y) - radius) / 4; ay <= (int(y)+radius)/4; ay++ {
					w.terrain.Attribute[ay*model.AttributeWidth+ax] |= 0x80
				}
			}
			w.onEnterWorld(session, enterWorldPacket(0))
			if blocked {
				if p.InWorld || p.Char != nil || p.ID != 0 {
					t.Fatalf("Arch entered without an allowed landing at (%d,%d)", p.X, p.Y)
				}
				assertCharacterEntryRejection(t, w, p, "_WG_Character_Could_Not_Prepared_Try_Again")
				return
			}
			if !p.InWorld || w.terrain.NewbieZone(p.X, p.Y) || chebyshev(p.X, p.Y, x, y) > 8 {
				t.Fatalf("Arch did not use an allowed neighbor: entered=%t position=(%d,%d)", p.InWorld, p.X, p.Y)
			}
		})
	}
}

func TestArchRestartWithoutAllowedLandingKeepsCorpse(t *testing.T) {
	w, p, store := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	const city = 2
	stageHomeCity(p.Char, city)
	p.Char.Evolution = archEvolution
	setPlayerCurHP(p.Char, 0)
	zone := homeCityZones[city]
	for ax := (int(zone.returnX) - 3) / 4; ax <= (int(zone.returnX)+17)/4; ax++ {
		for ay := (int(zone.returnY) - 3) / 4; ay <= (int(zone.returnY)+17)/4; ay++ {
			w.terrain.Attribute[ay*model.AttributeWidth+ax] |= 0x80
		}
	}
	x, y := p.X, p.Y
	w.onRestart(p.Session)
	settleWrites(w)
	if p.X != x || p.Y != y || playerCurHP(p.Char) != 0 || store.saves != 0 || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("restart with no allowed landing moved or revived the Arch")
	}
}

// Reaching displayed level 35 inside the field returns the character to its
// home city; walking or teleporting back in is refused.
func TestTrainingFieldReturnsAndBlocksLevel35(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = trainingFieldTerrain()
	p.X, p.Y = mortalBeginnerSpawnX, mortalBeginnerSpawnY
	p.Char.X, p.Char.Y = p.X, p.Y

	p.Char.Score.Level = 33
	w.tickNewbieZone(time.Now())
	if p.X != mortalBeginnerSpawnX || p.Y != mortalBeginnerSpawnY {
		t.Fatal("an eligible mortal was removed from the training field")
	}

	p.Char.Score.Level = 34
	before := p.Session.QueuedPacketsForTest()
	w.tickNewbieZone(time.Now())
	settleWrites(w)
	if w.terrain.NewbieZone(p.X, p.Y) || p.Session.QueuedPacketsForTest() <= before {
		t.Fatalf("level 35 stayed in the training field at (%d,%d)", p.X, p.Y)
	}

	if w.newbieZoneDestinationAllowed(p, mortalBeginnerSpawnX, mortalBeginnerSpawnY) {
		t.Fatal("level 35 may walk back into the training field")
	}
	if _, _, ok := w.resolvePlayerTeleportDestination(p, mortalBeginnerSpawnX, mortalBeginnerSpawnY); ok {
		t.Fatal("level 35 may teleport back into the training field")
	}
	if !w.newbieZoneDestinationAllowed(p, 2100, 2100) {
		t.Fatal("the city outside the field was blocked")
	}
}

func TestTrainingFieldRouteCorrectsOwnerAtMapBoundary(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	const x, outsideY, insideY = 2112, 2052, 2051
	if terrain.NewbieZone(x, outsideY) || !terrain.NewbieZone(x, insideY) ||
		!terrain.RouteStepAllowed(x, outsideY, x, insideY) {
		t.Fatal("the training-field boundary fixture changed")
	}
	for _, tc := range []struct {
		name  string
		level uint32
	}{
		{"level34", 34},
		{"level35", 35},
		{"level36", 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			w.terrain = terrain
			p.Char.Score.Level = tc.level - 1
			p.X, p.Y, p.Char.X, p.Char.Y = x, outsideY, x, outsideY
			w.updatePlayerSpatial(p)

			w.onMove(p.Session, movementRequestForTest(x, outsideY, x, insideY, "2"))
			if !p.MovePublished || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("the route must reach the execution-time admission check")
			}
			w.advancePlayerMovement(p, w.now().Add(time.Second))
			if tc.level < 35 {
				if p.Y != insideY || p.Session.QueuedPacketsForTest() != 0 {
					t.Fatalf("eligible character could not enter: position=(%d,%d)", p.X, p.Y)
				}
				return
			}
			if p.X != x || p.Y != outsideY || p.Char.Y != outsideY || p.MovePublished || len(p.MoveAuthorityRoute) != 0 {
				t.Fatalf("ineligible character crossed the boundary or kept a route: position=(%d,%d)", p.X, p.Y)
			}
			packet, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(packet) || len(packet) != 52 ||
				wire.ParseHeader(packet).Type != wire.OpAction || wire.ParseHeader(packet).ID != p.ID ||
				binary.LittleEndian.Uint32(packet[20:24]) != 8 ||
				binary.LittleEndian.Uint16(packet[24:26]) != x ||
				binary.LittleEndian.Uint16(packet[26:28]) != outsideY {
				t.Fatal("the owner did not receive a route correction to the last legal cell")
			}
			if p.Session.QueuedPacketsForTest() != 1 {
				t.Fatal("expected one notice after correcting the owner route")
			}
		})
	}
}

// Generator-backed instance groups stay inside their StartRange; inline
// spawns keep the room radius.
func TestInstanceSpawnRadiusUsesGeneratorRange(t *testing.T) {
	generator := model.VolatileInstanceSpawn{NPC: "Meio_Orc__", Count: 25, X: 801, Y: 3684, Range: 3}
	if got := instanceSpawnRadius(generator, 24); got != 3 {
		t.Fatalf("generator radius = %d, want 3", got)
	}
	if got := instanceSpawnRadius(model.VolatileInstanceSpawn{NPC: "Skull2", Count: 100}, 24); got != 24 {
		t.Fatalf("inline radius = %d, want the room radius 24", got)
	}
}
