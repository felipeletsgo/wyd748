package npccontent

import (
	"testing"

	"wydgo/internal/model"
)

func TestReferencesSortTieBreakByNameAndValidateEditableErrorEdges(t *testing.T) {
	refs := References(Sources{
		Generators: []model.NPCGener{
			{Index: 9, Enabled: true, Leader: "Zebra_Mob"},
			{Index: 9, Enabled: true, Leader: "Alpha_Mob"},
		},
	})
	if len(refs) != 2 || refs[0].Name != "Alpha_Mob" || refs[1].Name != "Zebra_Mob" {
		t.Fatalf("References tie-break order = %+v, want Alpha_Mob then Zebra_Mob", refs)
	}

	source := editableNPCFixture()
	items := map[uint16]model.ItemDef{
		1: {Index: 1, StaticEffects: []model.StaticEffect{{Name: "EF_AMOUNT", Value: 8}}},
		2: {Index: 2, StaticEffects: []model.StaticEffect{{Name: "EF_AMOUNT", Value: 300}}},
	}

	if _, err := ValidateEditable([]byte("{"), source, items); err == nil {
		t.Fatal("ValidateEditable accepted malformed JSON")
	}

	missingScore := source
	missingScore.Score = nil
	if _, err := ValidateEditable(marshalNPC(t, missingScore), source, items); err == nil {
		t.Fatal("ValidateEditable accepted NPC definition failing data.ValidateNPCDefinition")
	}

	gappedShop := cloneEditableNPC(source)
	gappedShop.Vende = []model.Item{{}, {Index: 1}}
	validated, err := ValidateEditable(marshalNPC(t, gappedShop), source, items)
	if err != nil {
		t.Fatalf("ValidateEditable rejected gapped shop stock: %v", err)
	}
	if validated.Vende[0].Index != 0 || validated.Vende[1].Eff != [6]byte{ShopAmountEffect, 8} {
		t.Fatalf("gapped shop stock seeded unexpectedly: %+v", validated.Vende)
	}

	invalidAmountShop := cloneEditableNPC(source)
	invalidAmountShop.Vende = []model.Item{{Index: 2}}
	if _, err := ValidateEditable(marshalNPC(t, invalidAmountShop), source, items); err == nil {
		t.Fatal("ValidateEditable accepted shop item with out-of-range EF_AMOUNT")
	}
}
