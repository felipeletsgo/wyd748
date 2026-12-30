package data

import (
	"fmt"

	"wydgo/internal/model"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

// ValidateNPCGenerators rejects enabled spawn records without an exact template.
func ValidateNPCGenerators(npcs []model.NPCDef, generators []model.NPCGener) error {
	known := make(map[string]bool, len(npcs))
	for _, npc := range npcs {
		known[npc.Name] = true
	}
	for _, g := range generators {
		if !g.Enabled {
			continue
		}
		for _, name := range []string{g.Leader, g.Follower} {
			if !known[name] {
				return fmt.Errorf("NPCGener[%d]: missing template %q", g.Index, name)
			}
		}
	}
	return nil
}

func setGenerField(g *model.NPCGener, key, value string) error {
	return setGenerFieldValue(g, key, value, true)
}

// LoadVolatiles reads ordinary volatile rules and discovers EF_VOLATILE items
// directly from the catalog, avoiding a second manually maintained registry.
func LoadVolatiles(path string, items map[uint16]model.ItemDef,
	skills map[int]model.SkillDef) (model.VolatileCatalog, error) {
	file, err := readVolatileDataFile(path)
	if err != nil {
		return model.VolatileCatalog{}, err
	}
	return loadVolatileData(file, items, skills)
}
