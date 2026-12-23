package data

import (
	"path/filepath"
	"testing"
)

// A player can create a character, sell its equipment, delete it and repeat.
// The limit records the present resale, so a content change cannot raise it.
func TestNewCharacterResaleDoesNotGrow(t *testing.T) {
	const limit = 5212 // resale gold of one new character
	root := filepath.Join("..", "..", "data")
	file := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	catalog, err := LoadCatalog(file("catalog/itemlist.csv"), file("catalog/Itemname.csv"), file("catalog/SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := LoadCharacterTemplates(file("content/character_templates.json"), catalog.Items)
	if err != nil {
		t.Fatal(err)
	}
	if len(templates.Classes) != 4 {
		t.Fatalf("templates=%d", len(templates.Classes))
	}
	for _, class := range templates.Classes {
		char := class.NewCharacter("Value", templates.Spawn)
		resale := uint64(char.Gold)
		for _, item := range append(char.Equip[:], char.Inv[:]...) {
			resale += uint64(catalog.Items[item.Index].Price) / 4
		}
		t.Logf("%s: %d gold", class.Name, resale)
		if resale > limit {
			t.Errorf("%s resells for %d gold, limit %d", class.Name, resale, limit)
		}
	}
}
