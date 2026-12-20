package game

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestL6HunterTrollLanding(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	terrain.RequireClientFields = true
	raw, err := os.ReadFile("../../data/content/volatiles.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Items map[uint16]struct{ Destinations []model.VolatileDestination }
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	rules := model.VolatileCatalog{Items: map[uint16]model.VolatileRule{}}
	for id := uint16(3432); id <= 3437; id++ {
		rows := catalog.Items[id].Destinations
		if len(rows) != 10 {
			t.Fatal(id)
		}
		rules.Items[id] = model.VolatileRule{Action: "hunting_teleport", Consume: true, Destinations: rows}
	}
	if err := validateHuntingLandings(rules, terrain); err != nil {
		t.Fatal(err)
	}
	rule := rules.Items[3432]
	dest := rule.Destinations[3]
	rule.Destinations[3].Y = 1882
	if validateHuntingLandings(rules, terrain) == nil {
		t.Fatal("blocked original landing accepted")
	}
	rule.Destinations[3] = dest
	for _, mode := range []string{"commit", "reject", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			w, p, _, _, backend, q, release := criticalTreasuryFixture(t, 100)
			w.warConfig.Enabled = false
			_, req := configureCriticalConsumableSettlement(w, p, "hunting_teleport")
			w.terrain = terrain
			p.Char.Inv[0].Index = 3432
			w.items[3432] = model.ItemDef{Index: 3432}
			w.volatiles.Items[3432], w.volatiles.ItemCodes[3432] = rule, 195
			binary.LittleEndian.PutUint32(req[32:], 4)
			if mode == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			if mode == "unknown" {
				backend.failure = errors.New("lost scroll acknowledgement")
			}
			x, y := p.X, p.Y
			w.onUseItem(p.Session, req)
			awaitCriticalWrite(t, backend.entered)
			held := p.Char.Inv[0].Index == 3432 && p.X == x && p.Y == y
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			if !held {
				t.Fatal("early travel")
			}
			if mode == "commit" {
				if p.X != dest.X || p.Y != dest.Y || p.Char.Inv[0].Index != 0 {
					t.Fatalf("wrong arrival %d,%d item=%d", p.X, p.Y, p.Char.Inv[0].Index)
				}
			} else if p.X != x || p.Y != y || p.Char.Inv[0].Index != 3432 || p.PersistencePoisoned != (mode == "unknown") {
				t.Fatal("failed settlement")
			}
		})
	}
}
