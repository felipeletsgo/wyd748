package game

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"wydgo/internal/model"
)

// NPCRoles binds mechanics to configured template keys.
type warNPCSpawn struct {
	Template string `json:"template"`
	X        uint16 `json:"x"`
	Y        uint16 `json:"y"`
}

type NPCRoles struct {
	HellGateMage      string        `json:"hellGateMage"`
	HellGateProtector string        `json:"hellGateProtector"`
	HellGateShop      string        `json:"hellGateShop"`
	TowerWar          warNPCSpawn   `json:"towerWar"`
	NoatumTowers      []warNPCSpawn `json:"noatumTowers"`
	NoatumGate        string        `json:"noatumGate"`
	ThornWall         string        `json:"thornWall"`
	HonorShop         honorShopRole `json:"honorShop"`
}

func LoadNPCRoles(path string) (NPCRoles, error) {
	var roles NPCRoles
	raw, err := os.ReadFile(path)
	if err != nil {
		return roles, err
	}
	err = json.Unmarshal(raw, &roles)
	return roles, err
}

func WithNPCRoles(roles NPCRoles) WorldOption {
	return func(w *World) { w.npcRoles = roles; w.validateNPCRolesAtBoot = true }
}

func (w *World) npcTemplate(name string) *model.NPCDef {
	if name != "" {
		for i := range w.npcs {
			if w.npcs[i].Name == name {
				return &w.npcs[i]
			}
		}
	}
	return nil
}

func (w *World) validateNPCRoles() error {
	seen := make(map[string]string)
	for _, role := range []struct{ field, template, kind string }{
		{"hellGateMage", w.npcRoles.HellGateMage, model.TipoMonstro},
		{"hellGateProtector", w.npcRoles.HellGateProtector, model.TipoNPC},
		{"hellGateShop", w.npcRoles.HellGateShop, model.TipoNPC},
		{"towerWar", w.npcRoles.TowerWar.Template, ""},
		{"thornWall", w.npcRoles.ThornWall, ""},
	} {
		def := w.npcTemplate(role.template)
		if def == nil || def.Score == nil || (role.kind != "" && def.Tipo != role.kind) {
			return fmt.Errorf("%s has an invalid template reference %q", role.field, role.template)
		}
		if other := seen[role.template]; other != "" {
			return fmt.Errorf("%s and %s reference the same template %q", other, role.field, role.template)
		}
		seen[role.template] = role.field
	}
	if err := w.npcRoles.HonorShop.validate(w); err != nil {
		return err
	}
	for _, instance := range w.volatiles.Instances {
		hell := instance.HellGate
		if hell == nil {
			continue
		}
		if hell.Population759 != nil && !containsRoleSpawn(hell.Population759.Spawns(), w.npcRoles.HellGateMage) {
			return fmt.Errorf("hellGateMage template %q is absent from the configured combat population", w.npcRoles.HellGateMage)
		}
		if len(hell.FinalNPCs) > 0 && !containsRoleSpawn(hell.FinalNPCs, w.npcRoles.HellGateProtector) {
			return fmt.Errorf("hellGateProtector template %q is absent from the protection encounter", w.npcRoles.HellGateProtector)
		}
	}
	tower := w.npcRoles.TowerWar
	if !towerWarArena.contains(tower.X, tower.Y) || !w.terrain.Walkable(tower.X, tower.Y) {
		return fmt.Errorf("towerWar position (%d,%d) must be walkable inside the arena", tower.X, tower.Y)
	}
	if len(w.npcRoles.NoatumTowers) != 0 && len(w.npcRoles.NoatumTowers) != 4 {
		return fmt.Errorf("noatumTowers requires four spawns")
	}
	if len(w.npcRoles.NoatumTowers) != 0 {
		def := w.npcTemplate(w.npcRoles.NoatumGate)
		if def == nil || def.Score == nil || def.Score.MaxHP == 0 {
			return fmt.Errorf("noatumGate has an invalid template reference %q", w.npcRoles.NoatumGate)
		}
	}
	positions := make(map[[2]uint16]bool)
	for _, spawn := range w.npcRoles.NoatumTowers {
		pos := [2]uint16{spawn.X, spawn.Y}
		def := w.npcTemplate(spawn.Template)
		if def == nil || def.Score == nil || def.Score.MaxHP == 0 ||
			!noatumArena.contains(spawn.X, spawn.Y) || !w.terrain.Walkable(spawn.X, spawn.Y) || positions[pos] {
			return fmt.Errorf("invalid noatumTowers spawn %q at (%d,%d)", spawn.Template, spawn.X, spawn.Y)
		}
		positions[pos] = true
	}
	return nil
}

func containsRoleSpawn(spawns []model.VolatileInstanceSpawn, template string) bool {
	return slices.ContainsFunc(spawns, func(spawn model.VolatileInstanceSpawn) bool {
		return spawn.NPC == template
	})
}

func mobHasTemplate(m *Mob, name string) bool {
	return name != "" && m != nil && m.Def != nil && m.Def.Name == name
}
