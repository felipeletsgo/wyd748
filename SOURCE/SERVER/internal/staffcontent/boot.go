package staffcontent

import (
	"slices"
	"wydgo/internal/model"
)

// BootRef records one restored template slot. A template without slots
// still receives a classification in the NPC detail.
type BootRef struct {
	Channel byte     `json:"channel"`
	NPC     string   `json:"npc"`
	Source  string   `json:"source"`
	Owners  []string `json:"owners,omitempty"`
	Kind    string   `json:"kind"`
	Slot    int      `json:"slot"`
	ItemID  uint16   `json:"itemId"`
}

// AttachBootChannel runs before serving the immutable authored index.
// Reuse the stock projection and drop rules for the restored channel.
func (ix *Index) AttachBootChannel(channel byte, definitions []model.NPCDef, spawned map[string]bool, projection *Index) {
	for _, def := range definitions {
		live, raw := projection.mobs[def.Name], ix.mobs[def.Name]
		if live == nil || raw == nil {
			continue
		}
		ref := BootRef{Channel: channel, NPC: def.Name, Source: "unreferenced", Kind: "template"}
		for _, spawn := range live.Spawns {
			if spawn.Enabled && spawn.Reserved != "" && !slices.Contains(ref.Owners, spawn.Reserved) {
				ref.Owners = append(ref.Owners, spawn.Reserved)
			}
		}
		if spawned[def.Name] {
			ref.Source = "referenced"
		} else if len(ref.Owners) > 0 {
			ref.Source = "reserved"
		}
		start := len(raw.Boot)
		add := func(kind string, rows []DropItem) {
			for _, row := range rows {
				entry := ref
				entry.Kind, entry.ItemID, entry.Slot = kind, row.ItemID, row.Slot
				raw.Boot = append(raw.Boot, entry)
				if item := ix.items[row.ItemID]; item != nil {
					item.Boot = append(item.Boot, entry)
				}
			}
		}
		add("drop", live.Drops)
		add("sale", live.Sells)
		add("lesson", live.Lessons)
		if !live.Merchant && len(live.Lessons) == 0 {
			add("stock", live.Stock)
		}
		if len(raw.Boot) == start {
			raw.Boot = append(raw.Boot, ref)
		}
	}
}
