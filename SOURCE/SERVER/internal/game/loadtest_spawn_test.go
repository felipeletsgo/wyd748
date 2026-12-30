package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestLoadtestSpawnPointsCoverPublicMonsterSectors(t *testing.T) {
	w := inlineWorld(&World{mobs: []*Mob{
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 100, Y: 100, HP: 500},
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 120, Y: 120, HP: 500}, // same sector
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 256, Y: 100, HP: 500},
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 384, Y: 100, HP: 500, InstanceID: "private"},
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 2221, Y: 3666, HP: 500}, // access requires a pass
		{Def: &model.NPCDef{Tipo: model.TipoNPC}, X: 512, Y: 100, HP: 500},
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 640, Y: 100, Dead: true, HP: 0},
	}})
	points := w.publicMonsterSpawnPoints()
	if len(points) != 2 || points[0] != (model.CharacterSpawn{X: 100, Y: 100}) ||
		points[1] != (model.CharacterSpawn{X: 256, Y: 100}) {
		t.Fatalf("public spawn sectors=%+v", points)
	}
	if w.publicMonsterSpawnPoints()[0] != points[0] {
		t.Fatal("cached spawn sectors changed between bots")
	}
}

func TestLoadtestSpawnPointIndexCyclesAccountOrdinals(t *testing.T) {
	for _, tc := range []struct {
		account string
		want    int
	}{{"bot0001", 0}, {"bot0002", 1}, {"bot0003", 2}, {"bot0004", 0}, {"other", 0}} {
		if got := loadtestSpawnPointIndex(tc.account, "bot", 3); got != tc.want {
			t.Fatalf("account %q selected sector %d, want %d", tc.account, got, tc.want)
		}
	}
}

func TestLoadtestSpawnGroupsTenConsecutiveAccounts(t *testing.T) {
	for account, expected := range map[string]int{
		"bot0001": 0, "bot0010": 0, "bot0011": 1,
		"bot0020": 1, "bot0021": 2, "bot0041": 0, "bot0900": 1,
	} {
		if got := loadtestGroupedSpawnPointIndex(account, "bot", 4, 10); got != expected {
			t.Errorf("%s selected %d, want %d", account, got, expected)
		}
	}
}
