package game

import (
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

// The server must refuse the same combinations as BASE_CanEquip in the client.
func TestCanEquipRefusesClientForbiddenCombinations(t *testing.T) {
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w := inlineWorld(&World{items: catalog.Items})
	find := func(match func(model.ItemDef) bool) uint16 {
		for index := uint16(1); index < 6500; index++ {
			if def, ok := w.items[index]; ok && match(def) {
				return index
			}
		}
		t.Fatal("the catalog has no item for this case")
		return 0
	}
	twoHanded := find(func(d model.ItemDef) bool { return d.Pos == 64 && d.Unique != throwingWeaponUnique })
	throwing := find(func(d model.ItemDef) bool { return d.Pos == 64 && d.Unique == throwingWeaponUnique })
	shield := find(func(d model.ItemDef) bool { return d.Pos == 128 })
	paired := find(func(d model.ItemDef) bool { return d.Pos == 192 })
	helmet := find(func(d model.ItemDef) bool { return d.Pos == 2 && !advancedHelmet(d.Index) && d.Unique%10 != 9 })
	armorOf := func(index uint16) byte {
		for pos := byte(0); pos < 16; pos++ {
			if w.items[index].Pos == 1<<pos {
				return pos
			}
		}
		t.Fatalf("item %d has no single slot", index)
		return 0
	}
	for _, tc := range []struct {
		name        string
		advanced    bool
		main, other uint16
		item        uint16
		pos         byte
		want        bool
	}{
		{"shield with a two-handed weapon", true, twoHanded, 0, shield, 7, false},
		{"second weapon with a two-handed weapon", true, twoHanded, 0, paired, 7, false},
		{"two-handed weapon with a shield", true, 0, shield, twoHanded, 6, false},
		{"two-handed weapon with a second weapon", true, 0, paired, twoHanded, 6, false},
		{"shield with a throwing weapon", true, throwing, 0, shield, 7, true},
		{"throwing weapon with a shield", true, 0, shield, throwing, 6, true},
		{"second weapon with a throwing weapon", true, throwing, 0, paired, 7, false},
		{"shield with a one-handed weapon", true, paired, 0, shield, 7, true},
		{"two one-handed weapons", true, paired, 0, paired, 7, true},
		{"two-handed weapon alone", true, 0, 0, twoHanded, 6, true},
		{"common helmet after Mortal", true, 0, 0, helmet, 1, false},
		{"advanced helmet after Mortal", true, 0, 0, 3500, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ch := &model.Char{Score: testScore(model.Score{Level: 399, Str: 5000, Int: 5000, Dex: 5000, Con: 5000})}
			if tc.advanced {
				ch.Evolution = archEvolution
				ch.Equip[0] = model.Item{Index: 6}
			}
			ch.Equip[6], ch.Equip[7] = model.Item{Index: tc.main}, model.Item{Index: tc.other}
			ch.Equip[tc.pos] = model.Item{Index: tc.item}
			if got := w.canEquip(ch, ch.Equip[tc.pos], tc.pos); got != tc.want {
				t.Fatalf("item %d in slot %d: equippable=%t, want %t", tc.item, tc.pos, got, tc.want)
			}
		})
	}
	for _, first := range []uint16{1221, 1356, 1506, 1656} {
		for index := first; index < first+4; index++ {
			class := byte(0)
			for ; class < 3 && staticAbility(w.items[index], "EF_CLASS")&(1<<class) == 0; class++ {
			}
			ch := &model.Char{Class: class, Score: testScore(model.Score{Level: 399, Str: 5000, Int: 5000, Dex: 5000, Con: 5000})}
			if w.canEquip(ch, model.Item{Index: index}, armorOf(index)) {
				t.Errorf("a Mortal character equipped advanced set item %d", index)
			}
			ch.Evolution = archEvolution
			ch.Equip[0] = model.Item{Index: uint16(class)*10 + 6}
			if !w.canEquip(ch, model.Item{Index: index}, armorOf(index)) {
				t.Errorf("an Arch character was refused set item %d", index)
			}
		}
	}
}
