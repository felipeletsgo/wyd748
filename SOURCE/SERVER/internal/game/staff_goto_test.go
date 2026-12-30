package game

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
)

func gotoTestWorld(t *testing.T, authorized bool) (*World, *Player) {
	t.Helper()
	staff, _ := networkedTestPlayer(1, "Staff", 2100, 2100)
	w := worldWithNetworkedPlayers(staff)
	w.store = &craftStore{}
	w.commandAuthorizer = func(account, capability string) bool {
		return authorized && account == "staffaccount" && capability == control.GotoCapability
	}
	return w, staff
}

func TestStaffGotoTeleportsAuthorizedAccount(t *testing.T) {
	w, p := gotoTestWorld(t, true)
	w.onMessageWhisper(p.Session, whisperPacket("goto", "2300 2200"))
	settleWrites(w)
	if p.X != 2300 || p.Y != 2200 {
		t.Fatalf("whisper /goto left the player at (%d,%d)", p.X, p.Y)
	}
	w.onMessageChat(p.Session, chatPacket("/goto 2310,2210"))
	settleWrites(w)
	if p.X != 2310 || p.Y != 2210 {
		t.Fatalf("chat /goto left the player at (%d,%d)", p.X, p.Y)
	}
	for _, arg := range []string{"", "2100", "0 2100", "4096 2100", "x y", "1 2 3"} {
		w.onMessageWhisper(p.Session, whisperPacket("goto", arg))
		if p.X != 2310 || p.Y != 2210 {
			t.Fatalf("invalid /goto %q moved the player to (%d,%d)", arg, p.X, p.Y)
		}
	}
}

func TestStaffGotoRequiresCapabilityAndPublicMap(t *testing.T) {
	w, p := gotoTestWorld(t, false)
	if w.staffGoto(p.Session, p, "2300 2200") || p.X != 2100 {
		t.Fatal("/goto ran for an account without the capability")
	}
	w.commandAuthorizer = nil
	if w.staffGoto(p.Session, p, "2300 2200") || p.X != 2100 {
		t.Fatal("/goto ran without a staff authorizer")
	}

	w, p = gotoTestWorld(t, true)
	w.itemInstances = map[string]*ItemInstance{"room": {RuntimeID: "room", MemberIDs: []uint16{p.ID}}}
	w.setPlayerInstanceIndex(p.ID, "room")
	if !w.staffGoto(p.Session, p, "2300 2200") || p.X != 2100 {
		t.Fatal("/goto must refuse, not bypass, an instance")
	}
}

func TestStaffGotoRejectsUnsafePlayerStatesAndCityWar(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup func(*World, *Player)
	}{
		{name: "dead", setup: func(_ *World, p *Player) { setPlayerCurHP(p.Char, 0) }},
		{name: "poisoned persistence", setup: func(_ *World, p *Player) { p.PersistencePoisoned = true }},
		{name: "trade", setup: func(w *World, p *Player) {
			peer, _ := networkedTestPlayer(2, "TradePeer", p.X+1, p.Y)
			w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
			claimPlayers(w)
			p.Trade, peer.Trade = &TradeState{OpponentID: peer.ID}, &TradeState{OpponentID: p.ID}
		}},
		{name: "ghost shop", setup: func(_ *World, p *Player) { p.GhostShop = &GhostShop{} }},
		{name: "city war", setup: func(w *World, p *Player) { w.cityFighters = map[*Player]cityFighter{p: {city: 0, guild: 1}} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p := gotoTestWorld(t, true)
			test.setup(w, p)
			before := p.Session.QueuedPacketsForTest()
			if !w.staffGoto(p.Session, p, "2300 2200") {
				t.Fatal("unsafe /goto request was not consumed")
			}
			if p.X != 2100 || p.Y != 2100 || p.Char.X != 2100 || p.Char.Y != 2100 {
				t.Fatalf("unsafe /goto moved player to (%d,%d)", p.X, p.Y)
			}
			if p.Session.QueuedPacketsForTest() != before+1 {
				t.Fatal("unsafe /goto did not send one rejection message")
			}
		})
	}
}

func TestStaffGotoRejectsBlockedSearchAndPersistenceFailure(t *testing.T) {
	t.Run("no walkable tile in bounded search", func(t *testing.T) {
		w, p := gotoTestWorld(t, true)
		w.terrain = loadedFlatTerrain()
		const x, y = 2300, 2200
		for py := y - gotoSearchRadius; py <= y+gotoSearchRadius; py++ {
			for px := x - gotoSearchRadius; px <= x+gotoSearchRadius; px++ {
				w.terrain.Height[py*model.TerrainWidth+px] = model.TerrainBlockedByte
			}
		}
		if !w.staffGoto(p.Session, p, "2300 2200") || p.X != 2100 || p.Y != 2100 {
			t.Fatal("/goto accepted a target with no walkable tile in range")
		}
	})

	t.Run("account save failure leaves player in place", func(t *testing.T) {
		w, p := gotoTestWorld(t, true)
		store := w.store.(*craftStore)
		store.err = errors.New("injected teleport persistence failure")
		if !settled(w, w.staffGoto(p.Session, p, "2300 2200")) || p.X != 2100 || p.Y != 2100 || store.saves != 1 {
			t.Fatal("/goto moved the player or skipped the rejected persistence write")
		}
	})
}

func TestNearestWalkableSkipsWorldBoundary(t *testing.T) {
	if _, _, ok := (inlineWorld(&World{})).nearestWalkable(0, 0, 0); ok {
		t.Fatal("world boundary was accepted as a staff destination")
	}
}

func TestStaffGotoBlockedTargetUsesNearestWalkableTile(t *testing.T) {
	root := filepath.Join("..", "..", "data", "world", "maps")
	terrain, err := data.LoadTerrain(filepath.Join(root, "HeightMap.dat"), filepath.Join(root, "AttributeMap.dat"))
	if err != nil {
		t.Skipf("installed maps unavailable: %v", err)
	}
	w, p := gotoTestWorld(t, true)
	w.terrain = terrain
	var bx, by uint16
	for y := uint16(2000); y < 2200 && bx == 0; y++ {
		for x := uint16(2000); x < 2200; x++ {
			if !terrain.Walkable(x, y) && terrain.Walkable(x+1, y) {
				bx, by = x, y
				break
			}
		}
	}
	if bx == 0 {
		t.Fatal("no blocked tile next to a walkable one near Armia")
	}
	if !settled(w, w.staffGoto(p.Session, p, formatGoto(bx, by))) {
		t.Fatal("/goto was not consumed")
	}
	if !terrain.Walkable(p.X, p.Y) || chebyshev(p.X, p.Y, bx, by) > gotoSearchRadius+3 {
		t.Fatalf("blocked target (%d,%d) moved the player to (%d,%d)", bx, by, p.X, p.Y)
	}
}

func formatGoto(x, y uint16) string {
	return fmt.Sprintf("%d %d", x, y)
}

// The KR attribute map split the city-war arena with an invisible strip at
// y 188..191. The native 7.48 map left the central corridor open; only that
// interior corridor is reopened, while the arena's outer walls stay blocked.
func TestCityWarArenaCentralCorridorIsOpen(t *testing.T) {
	root := filepath.Join("..", "..", "data", "world", "maps")
	terrain, err := data.LoadTerrain(filepath.Join(root, "HeightMap.dat"), filepath.Join(root, "AttributeMap.dat"))
	if err != nil {
		t.Skipf("installed maps unavailable: %v", err)
	}
	for _, x := range []uint16{140, 160, 219, 230, 240} {
		for y := uint16(187); y < 192; y++ {
			if !terrain.RouteHeightCompatible(x, y+1, x, y) {
				t.Fatalf("corridor step (%d,%d)->(%d,%d) is blocked", x, y+1, x, y)
			}
		}
	}
	for _, x := range []uint16{128, 132, 252} {
		if terrain.Walkable(x, 189) {
			t.Fatalf("arena wall at (%d,189) was opened", x)
		}
	}
}
