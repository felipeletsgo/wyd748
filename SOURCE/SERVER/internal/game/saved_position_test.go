package game

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestSavedPositionItemsRejectRestrictedCoordinates(t *testing.T) {
	visit := [2]uint16{2300, 2300}
	quest := model.QuestZone{Name: "Test chamber", X1: 2290, Y1: 2290, X2: 2310, Y2: 2310}
	room := model.VolatileInstance{ID: "test-room", Stages: []model.VolatileInstanceStage{
		{X: 2600, Y: 2600, AreaX: visit[0], AreaY: visit[1], AreaRadius: 10},
	}}
	for _, tc := range []struct {
		name   string
		action string
		x, y   uint16
		setup  func(*World, *Player)
	}{
		{"quest gem", "save_position", visit[0], visit[1], func(w *World, _ *Player) { w.questZones = []model.QuestZone{quest} }},
		{"quest scroll", "warp_saved", quest.X1, quest.Y1, func(w *World, _ *Player) { w.questZones = []model.QuestZone{quest} }},
		{"clear area scroll", "warp_saved", visit[0], visit[1], func(w *World, _ *Player) { w.clearAreas = []model.QuestZone{quest} }},
		{"dormant instance scroll", "warp_saved", visit[0], visit[1], func(w *World, _ *Player) {
			w.volatiles.Instances = map[string]model.VolatileInstance{room.ID: room}
		}},
		{"inline instance scroll", "warp_saved", visit[0], visit[1], func(w *World, _ *Player) {
			w.volatiles.Rules = map[int]model.VolatileRule{99: {Instance: &room}}
		}},
		{"private runtime gem outside the configured room", "save_position", 2500, 2300, func(w *World, p *Player) {
			w.itemInstances = map[string]*ItemInstance{room.ID: {Config: room, RuntimeID: room.ID, MemberIDs: []uint16{p.ID}}}
		}},
		{"city gem", "save_position", 2100, 2100, nil},
		{"arena scroll", "warp_saved", 205, 220, nil},
		{"legacy arena scroll", "warp_saved", 4005, 4005, nil},
		{"OX gem", "save_position", 1300, 1500, nil},
		{"challenge scroll", "warp_saved", 147, 4045, nil},
		{"Noatum scroll", "warp_saved", 1106, 1718, nil},
		{"tower war gem", "save_position", 2507, 1873, nil},
		{"colosseum scroll", "warp_saved", 2621, 1717, nil},
		{"hidden ruins gem", "save_position", 2281, 3688, nil},
		{"nightmare sector scroll", "warp_saved", 1408, 384, nil},
		{"out of map scroll", "warp_saved", ^uint16(0), ^uint16(0), nil},
		{"closed Kefra region scroll", "warp_saved", 2300, 3850, nil},
		{"Kefra hall gem", "save_position", 2366, 3910, nil},
		{"Kefra hall scroll after defeat", "warp_saved", 2366, 3910, func(w *World, _ *Player) {
			w.guilds.Wars.Kefra.Defeated = true
		}},
		{"guild area gem", "save_position", visit[0], visit[1], func(w *World, _ *Player) {
			setSavedPositionTestAttribute(w, visit[0], visit[1], 0x20)
		}},
		{"map flag scroll", "warp_saved", visit[0], visit[1], func(w *World, _ *Player) {
			setSavedPositionTestAttribute(w, visit[0], visit[1], 0x04)
		}},
		{"occupied public landing near quest", "warp_saved", quest.X1 - 1, quest.Y1, func(w *World, _ *Player) {
			w.questZones = []model.QuestZone{quest}
			blocker, _ := networkedTestPlayer(30, "Blocker", quest.X1-1, quest.Y1)
			w.playersByID[blocker.ID] = blocker
			w.updatePlayerSpatial(blocker)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{"synchronous", "queued"} {
				t.Run(path, func(t *testing.T) {
					rule := model.VolatileRule{Action: tc.action, Consume: true}
					w, p, st := useItemWorld(rule)
					if path == "queued" {
						items, volatiles := w.items, w.volatiles
						w, p, _, _, _ = criticalCelestialQueueFixture(t, 300)
						w.items, w.volatiles = items, volatiles
					}
					p.Char.Inv[0] = model.Item{Index: 100, UID: "saved-position-item"}
					p.X, p.Y = 2400, 2300
					p.Char.SavedX, p.Char.SavedY = 2401, 2300
					if tc.action == "save_position" {
						p.X, p.Y = tc.x, tc.y
					} else {
						p.Char.SavedX, p.Char.SavedY = tc.x, tc.y
					}
					p.Char.X, p.Char.Y = p.X, p.Y
					w.updatePlayerSpatial(p)
					if tc.setup != nil {
						tc.setup(w, p)
					}
					before, x, y := *p.Char, p.X, p.Y
					w.onUseItem(p.Session, useItemPacket(0, 0))
					if p.X != x || p.Y != y || p.Char.X != x || p.Char.Y != y ||
						p.Char.SavedX != before.SavedX || p.Char.SavedY != before.SavedY || p.Char.Inv[0] != before.Inv[0] ||
						st.saves != 0 || w.criticalPlayerReserved(p) {
						t.Fatal("restricted item use changed state or entered persistence")
					}
				})
			}
		})
	}
}

func TestSavedPositionNativeAttributesAndKefraState(t *testing.T) {
	const x, y = 2300, 3850
	w, p, _ := useItemWorld(model.VolatileRule{})
	p.X, p.Y = x, y
	w.guilds.Wars.Kefra.Defeated = true
	setSavedPositionTestAttribute(w, x, y, 0x04)
	if !w.canSaveGemPosition(p) || w.canWarpToSavedPosition(p.Char, x, y) {
		t.Fatal("attribute 0x04 must block the scroll")
	}
	w.terrain.Attribute[(y/4)*model.AttributeWidth+x/4] = 0x20
	if w.canSaveGemPosition(p) || !w.canWarpToSavedPosition(p.Char, x, y) {
		t.Fatal("attribute 0x20 must block the gem")
	}
	w.terrain.Attribute[(y/4)*model.AttributeWidth+x/4] = 0x24
	p.Char.Score.Level = 1000
	if !w.canSaveGemPosition(p) || !w.canWarpToSavedPosition(p.Char, x, y) {
		t.Fatal("the native level exception must bypass the attribute checks")
	}
	w.guilds.Wars.Kefra.Defeated = false
	if w.canWarpToSavedPosition(p.Char, x, y) {
		t.Fatal("the native level exception bypassed the closed Kefra passage")
	}
}

func TestSavedPositionUsesInstalled748Content(t *testing.T) {
	const gem, scroll = 700, 699
	const savedX, savedY = 2320, 2180
	const originX, originY = 2340, 2180
	dataDir := filepath.Join("..", "..", "data")
	content := filepath.Join(dataDir, "content")
	maps := filepath.Join(dataDir, "world", "maps")
	catalog := reportTestCatalog(t)
	volatiles, err := data.LoadVolatilesWithInstances(filepath.Join(content, "volatiles.json"),
		filepath.Join(content, "instances.json"), filepath.Join(dataDir, "spawns", "instances"), catalog.Items, catalog.Skills)
	if err != nil {
		t.Fatal(err)
	}
	terrain, err := data.LoadTerrain(filepath.Join(maps, "HeightMap.dat"), filepath.Join(maps, "AttributeMap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	zones, err := data.LoadQuestZones(filepath.Join(content, "quest_zones.json"))
	if err != nil {
		t.Fatal(err)
	}
	messages, err := lang.Load(filepath.Join(content, "language"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		channel  byte
		language lang.Language
		denial   string
	}{
		{1, lang.Portuguese, "Voc\xea n\xe3o pode usar este item aqui."},
		{2, lang.English, "You cannot use this item here."},
	} {
		t.Run(tc.language.Code(), func(t *testing.T) {
			w, p, st := useItemWorld(model.VolatileRule{})
			w.clock = newFakeClock(time.Unix(pvpTestStartUnix, 0))
			w.items, w.volatiles, w.terrain = catalog.Items, volatiles, terrain
			w.questZones, w.clearAreas = zones.Zones, zones.ClearAreas
			w.messages, w.language, w.channel = messages, tc.language, tc.channel
			move := func(x, y uint16) {
				p.X, p.Y, p.Char.X, p.Char.Y = x, y, x, y
				w.updatePlayerSpatial(p)
			}
			use := func(item model.Item) {
				p.Char.Inv[0] = item
				pkt := wire.Build(wire.OpUseItem, p.ID, 36)
				copy(pkt[12:], useItemPacket(0, 0)[12:])
				pvpTestFrame(t, w, p, pkt)
			}
			checkDenial := func(item model.Item) {
				t.Helper()
				before, x, y, writes := *p.Char, p.X, p.Y, st.saves
				for _, ok := p.Session.DequeuePacketForTest(); ok; _, ok = p.Session.DequeuePacketForTest() {
				}
				use(item)
				_, slotSent := p.Session.DequeuePacketForTest()
				panel, panelSent := p.Session.DequeuePacketForTest()
				if !slotSent || !panelSent || !wire.Decrypt(panel) || wire.ParseHeader(panel).Type != wire.OpMessagePanel ||
					!bytes.Equal(panel[12:], wire.MessagePanel(tc.denial)[12:]) {
					t.Fatalf("item %d: missing localized denial (%q)", item.Index, panel)
				}
				if p.X != x || p.Y != y || p.Char.SavedX != before.SavedX || p.Char.SavedY != before.SavedY ||
					p.Char.Inv[0] != item || st.saves != writes {
					t.Fatalf("item %d: denial changed state", item.Index)
				}
			}

			move(savedX, savedY)
			if !w.canSaveGemPosition(p) || !w.canWarpToSavedPosition(p.Char, savedX, savedY) {
				t.Fatal("fixture waypoint is not public and walkable")
			}
			use(model.Item{Index: gem})
			if p.Char.SavedX != savedX || p.Char.SavedY != savedY || p.Char.Inv[0].Index != 0 || st.saves != 1 {
				t.Fatalf("the native gem left waypoint (%d,%d), item %d, saves %d", p.Char.SavedX, p.Char.SavedY, p.Char.Inv[0].Index, st.saves)
			}
			move(originX, originY)
			use(model.Item{Index: scroll})
			if p.X != savedX || p.Y != savedY || p.Char.Inv[0].Index != 0 || st.saves != 2 {
				t.Fatal("the native scroll did not restore the public waypoint")
			}
			// The Gravedigger boundary has neither native attribute bit set.
			move(2379, 2076)
			checkDenial(model.Item{Index: gem})
			move(originX, originY)
			for _, restricted := range []struct{ item, x, y uint16 }{
				{scroll, 2379, 2076}, {776, 1342, 1447}, {3430, 1106, 1718}, {scroll, 2366, 3910},
			} {
				p.Char.SavedX, p.Char.SavedY = restricted.x, restricted.y
				checkDenial(model.Item{Index: restricted.item})
			}
		})
	}
}

func setSavedPositionTestAttribute(w *World, x, y uint16, flag byte) {
	w.terrain = model.TerrainMap{Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells)}
	w.terrain.Attribute[int(y/4)*model.AttributeWidth+int(x/4)] = flag
}
