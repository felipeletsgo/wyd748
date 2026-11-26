package game

import (
	"strings"
	"testing"

	"wydgo/internal/model"
)

const (
	hellStoreNPCName                      = "Hell_Store"
	towerWarSpawnX, towerWarSpawnY uint16 = 2507, 1873
)

func testNPCRoles() NPCRoles {
	roles := NPCRoles{
		HellGateMage: "HG_SkelMage", HellGateProtector: "HG_Dionys",
		HellGateShop: hellStoreNPCName, ThornWall: "Vinha",
	}
	roles.TowerWar.Template = "Torre"
	roles.TowerWar.X, roles.TowerWar.Y = towerWarSpawnX, towerWarSpawnY
	return roles
}

func TestNPCRoleReferencesAndReplacements(t *testing.T) {
	w := newZoneTestWorld()
	w.terrain = loadedFlatTerrain()
	w.npcRoles.HellGateMage, w.npcRoles.HellGateProtector = "ReplacementMage", "ReplacementProtector"
	w.npcRoles.HellGateShop, w.npcRoles.ThornWall = "ReplacementShop", "ReplacementWall"
	w.npcRoles.TowerWar.Template, w.npcRoles.TowerWar.X = "ReplacementTower", 2508
	w.npcs = []model.NPCDef{
		{Name: "ReplacementMage", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 200}},
		{Name: "ReplacementProtector", Tipo: model.TipoNPC, Score: &model.Score{MaxHP: 200}},
		{Name: "ReplacementShop", Tipo: model.TipoNPC, Score: &model.Score{MaxHP: 100}},
		{Name: "ReplacementTower", Tipo: model.TipoNPC, Score: &model.Score{MaxHP: 500}},
		{Name: "ReplacementWall", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 200}},
	}
	if err := w.validateNPCRoles(); err != nil {
		t.Fatal(err)
	}
	if err := w.spawnWarTower(); err != nil {
		t.Fatal(err)
	}
	if m := w.warTower(); m == nil || m.Def.Name != "ReplacementTower" || m.X != 2508 {
		t.Fatal("tower did not use the configured template and anchor")
	}
	if !w.isHellStoreNPC(&Mob{Def: &w.npcs[2]}) || w.isHellStoreNPC(&Mob{Def: &model.NPCDef{Name: hellStoreNPCName}}) {
		t.Fatal("store role did not follow its configured key")
	}
	w.npcRoles.HellGateMage = "Missing"
	if err := w.validateNPCRoles(); err == nil || !strings.Contains(err.Error(), "hellGateMage") {
		t.Fatalf("missing mage template was accepted: %v", err)
	}
	w.npcRoles.HellGateMage, w.npcRoles.TowerWar.X = "ReplacementMage", 20
	if err := w.validateNPCRoles(); err == nil || !strings.Contains(err.Error(), "towerWar position") {
		t.Fatalf("invalid tower position was accepted: %v", err)
	}
}
