package staffcontent

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestIndexWarningsMissingLookupsAndZonesCoverage(t *testing.T) {
	catalog := model.Catalog{
		Items: map[uint16]model.ItemDef{
			400: {Index: 400, Name: "Small_Potion"},
		},
	}
	npcs := []model.NPCDef{
		{Name: "Merchant", Vende: []model.Item{{}, {Index: 400}, {Index: 9999}}},
		{Name: "Merchant", Vende: []model.Item{{Index: 400}}},
		{Name: "Wolf", Tipo: model.TipoMonstro},
	}
	invalidQuests := model.QuestFile{
		Quests: []model.QuestDef{{ID: -1}},
	}
	var drops [model.MaxCarry]int
	ix := Build(npcs, nil, catalog, invalidQuests, model.QuestZoneFile{}, drops, 100, nil, time.Unix(1_700_000_000, 0))

	foundIssues := map[string]bool{}
	for _, issue := range ix.Issues {
		foundIssues[issue.Kind] = true
	}
	for _, want := range []string{"sale_unknown_item", "duplicate_template", "quest_projection"} {
		if !foundIssues[want] {
			t.Fatalf("missing expected issue kind %q in %+v", want, ix.Issues)
		}
	}

	if _, ok := ix.Item(9999); ok {
		t.Fatal("Item(9999) unexpectedly resolved")
	}
	if _, ok := ix.Mob("Nonexistent"); ok {
		t.Fatal("Mob(Nonexistent) unexpectedly resolved")
	}
	if hits := ix.Search("   ", 5); len(hits) != 0 {
		t.Fatalf("Search(blank) = %+v, want empty slice", hits)
	}
	mobHits := ix.Search("wolf", 1)
	if len(mobHits) != 1 || mobHits[0].Kind != "mob" || mobHits[0].Key != "Wolf" {
		t.Fatalf("Search(wolf, 1) = %+v, want single Wolf mob hit", mobHits)
	}

	zones := NewZones(
		model.TerrainMap{},
		[]model.Teleport{{Name: "PortalA", SourceX: 100, SourceY: 200, DestX: 300, DestY: 400, Price: 50}},
		model.QuestZoneFile{
			Zones:      []model.QuestZone{{Name: "QuestArea", X1: 95, Y1: 195, X2: 110, Y2: 210}},
			ClearAreas: []model.QuestZone{{Name: "ClearArea", X1: 95, Y1: 195, X2: 110, Y2: 210}},
		},
		model.VolatileCatalog{
			Instances: map[string]model.VolatileInstance{
				"cube": {ID: "cube", Name: "Cube", X: 102, Y: 202, AreaRadius: 10},
			},
		},
	)
	info := zones.At(101, 201)
	if info.TerrainLoaded || len(info.Teleports) != 1 || len(info.QuestZones) != 1 || info.QuestZones[0] != "QuestArea" ||
		len(info.ClearAreas) != 1 || info.ClearAreas[0] != "ClearArea" || len(info.Instances) != 1 || info.Instances[0].ID != "cube" {
		t.Fatalf("Zones.At(101, 201) = %+v", info)
	}

	unloadedPNG, err := zones.TerrainPNG()
	if err != nil {
		t.Fatalf("TerrainPNG on unloaded terrain: %v", err)
	}
	if decoded, err := png.Decode(bytes.NewReader(unloadedPNG)); err != nil || decoded.Bounds().Dx() != model.AttributeWidth {
		t.Fatalf("decoded unloaded TerrainPNG bounds/err = %v / %v", decoded, err)
	}
}
