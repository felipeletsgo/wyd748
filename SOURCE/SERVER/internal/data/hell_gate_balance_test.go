package data

import (
	"path/filepath"
	"testing"
)

func TestHellGateBossBalanceUsesMagicCastCadence(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	npcs, err := LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]struct {
		monster bool
		maxHP   uint32
		curHP   uint32
	})
	for _, npc := range npcs {
		if npc.Score == nil {
			continue
		}
		byName[npc.Name] = struct {
			monster bool
			maxHP   uint32
			curHP   uint32
		}{monster: npc.IsMonster(), maxHP: npc.Score.MaxHP, curHP: npc.Score.CurHP}
	}

	playerBosses := []struct {
		name  string
		maxHP uint32
	}{
		{name: "HG_Spider", maxHP: 400000},
		{name: "HG_Corridor", maxHP: 400000},
		{name: "HG_Lich", maxHP: 400000},
	}
	for _, tc := range playerBosses {
		got, ok := byName[tc.name]
		if !ok || !got.monster || got.maxHP != tc.maxHP || got.curHP != tc.maxHP {
			t.Fatalf("%s calibration = %+v, want monster=true maxHP=curHP=%d", tc.name, got, tc.maxHP)
		}
	}

	protector, ok := byName["HG_Dionys"]
	if !ok || protector.monster || protector.maxHP != 150000 {
		t.Fatalf("HG_Dionys calibration = %+v, want monster=false maxHP=150000", protector)
	}
}
