// Package staffcontent builds the staff-only cross-reference index of the
// static game data (DOCS/server/staff-operations.md): which NPC sells an item,
// which monster drops it and at which slot rate, which quest uses it, where a
// monster spawns, and which references do not resolve.
//
// It is built once at server start from the same loaded inputs the World
// receives, then never changes. It is served only through the authenticated
// panel API: the panel's static assets are also copied to the public site, so
// this data must not be bundled into them.
package staffcontent

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/webcatalog"
)

type SaleRef struct {
	NPC  string `json:"npc"`
	Slot int    `json:"slot"`
}

// DropRef names a monster carry slot. FixedPercent overrides the slot rate.
// For ordinary drops, OneIn is the effective rate the World
// rolls for this monster (model.DropRateForSlot: level band, special slots
// and cap) with drop_rate and before the killer's drop bonus; each kill drops the slot when
// rand()%OneIn == 0. Always marks a slot that drops on every kill (slot 11,
// or an effective rate of zero). BaseOneIn is the unadjusted droprate.json
// value.
type DropRef struct {
	FixedPercent int    `json:"fixedPercent,omitempty"`
	Mob          string `json:"mob"`
	Slot         int    `json:"slot"`
	OneIn        int    `json:"oneIn"`
	Always       bool   `json:"always"`
	BaseOneIn    int    `json:"baseOneIn"`
}

type QuestRef struct {
	Alternatives []uint16 `json:"alternatives,omitempty"`
	Counter      string   `json:"counter,omitempty"`
	Quantity     uint32   `json:"quantity,omitempty"`
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Role         string   `json:"role"`
}

type ItemRefs struct {
	Boot       []BootRef  `json:"boot"`
	TaughtBy   []SaleRef  `json:"taughtBy,omitempty"`
	AuthoredBy []SaleRef  `json:"authoredBy,omitempty"`
	ID         uint16     `json:"id"`
	Name       string     `json:"name"`
	SoldBy     []SaleRef  `json:"soldBy"`
	DroppedBy  []DropRef  `json:"droppedBy"`
	Quests     []QuestRef `json:"quests"`
}

// SpawnRef is one NPCGener entry using the template. Role is "leader",
// "follower" or "both" when the generator uses the template for both.
// Reserved names the feature that owns an enabled generator the World skips
// at boot ("item_instance" or "colosseum"); such entries never spawn in the
// open world.
type SpawnRef struct {
	Generator int    `json:"generator"`
	Enabled   bool   `json:"enabled"`
	Reserved  string `json:"reserved,omitempty"`
	Role      string `json:"role"`
	X         uint16 `json:"x"`
	Y         uint16 `json:"y"`
	MaxMobs   int    `json:"maxMobs"`
}

type MobRefs struct {
	Boot     []BootRef  `json:"boot"`
	Lessons  []DropItem `json:"lessons,omitempty"`
	Stock    []DropItem `json:"stock,omitempty"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Level    uint32     `json:"level"`
	Gold     uint32     `json:"gold"`
	Drops    []DropItem `json:"drops"`
	Sells    []DropItem `json:"sells"`
	Spawns   []SpawnRef `json:"spawns"`
	Merchant bool       `json:"merchant"`
}

type DropItem struct {
	FixedPercent int    `json:"fixedPercent,omitempty"`
	ItemID       uint16 `json:"itemId"`
	Name         string `json:"name"`
	Slot         int    `json:"slot"`
	OneIn        int    `json:"oneIn,omitempty"`
	Always       bool   `json:"always,omitempty"`
	// BaseOneIn is the unadjusted droprate.json value; see DropRef.
	BaseOneIn int `json:"baseOneIn,omitempty"`
}

// Issue is one unresolved reference. Severity "error" would also fail the
// boot for an enabled, unreserved generator; "warning" is reachable data that
// is unused or inconsistent but does not stop the server.
type Issue struct {
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	Subject  string `json:"subject"`
	Detail   string `json:"detail"`
}

type Index struct {
	buildID string
	BuiltAt time.Time
	items   map[uint16]*ItemRefs
	mobs    map[string]*MobRefs
	names   []nameEntry
	Issues  []Issue
}

type nameEntry struct {
	SearchHit
	label, alias string
}

func normalizeSearch(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(generName(s)), " "))
}

func itemName(catalog model.Catalog, id uint16) string {
	if def, ok := catalog.Items[id]; ok && def.Name != "NULL" {
		return strings.ReplaceAll(def.Name, "_", " ")
	}
	return ""
}

func generName(s string) string { return strings.ReplaceAll(s, "_", " ") }

// Build indexes the loaded data. It reports issues instead of failing: the
// World's own loaders remain the authority for what may boot. reserved is the
// World's set of enabled generators skipped before the template check
// (game.World.ReservedGenerators); nil means none.
func Build(npcs []model.NPCDef, geners []model.NPCGener, catalog model.Catalog, quests model.QuestFile,
	zones model.QuestZoneFile, dropRates [model.MaxCarry]int, dropPercent int, reserved map[int]string, now time.Time) *Index {
	ix := &Index{buildID: rand.Text(), BuiltAt: now.UTC(), items: map[uint16]*ItemRefs{}, mobs: map[string]*MobRefs{}, Issues: []Issue{}}
	item := func(id uint16) *ItemRefs {
		refs := ix.items[id]
		if refs == nil {
			refs = &ItemRefs{Boot: []BootRef{}, ID: id, Name: itemName(catalog, id), SoldBy: []SaleRef{}, DroppedBy: []DropRef{}, Quests: []QuestRef{}}
			ix.items[id] = refs
		}
		return refs
	}
	for id, def := range catalog.Items {
		if id != 0 && def.Name != "NULL" && strings.TrimSpace(def.Name) != "" {
			item(id)
		}
	}
	templates := map[string]*MobRefs{}
	for _, npc := range npcs {
		// The persisted type values are legacy identifiers; the API uses English.
		kind := "npc"
		if npc.Tipo == model.TipoMonstro {
			kind = "monster"
		}
		mob := &MobRefs{Boot: []BootRef{}, Name: npc.Name, Kind: kind, Gold: npc.Gold, Drops: []DropItem{}, Sells: []DropItem{}, Spawns: []SpawnRef{}, Merchant: npc.StockService() == model.NormalStock}
		if npc.Score != nil {
			mob.Level = npc.Score.Level
		}
		for slot, carried := range npc.Carry {
			var percent int
			carried.Index, percent = model.CarryDropForSlot(&npc, catalog.Items, slot)
			if carried.Index == 0 || slot >= model.MaxCarry {
				continue
			}
			var oneIn int
			var always bool
			if percent == 0 {
				oneIn, always = model.DropRateForSlot(dropRates, slot, int(mob.Level))
				oneIn = model.DisplayDropRate(oneIn, dropPercent)
				always = always || oneIn <= 0
			}
			if _, known := catalog.Items[carried.Index]; !known {
				ix.Issues = append(ix.Issues, Issue{"warning", "drop_unknown_item", npc.Name, fmt.Sprintf("carry slot %d holds unknown item %d", slot, carried.Index)})
				continue
			}
			mob.Drops = append(mob.Drops, DropItem{ItemID: carried.Index, Name: itemName(catalog, carried.Index), Slot: slot,
				OneIn: oneIn, Always: always, BaseOneIn: dropRates[slot], FixedPercent: percent})
			item(carried.Index).DroppedBy = append(item(carried.Index).DroppedBy,
				DropRef{Mob: npc.Name, Slot: slot, OneIn: oneIn, Always: always, BaseOneIn: dropRates[slot], FixedPercent: percent})
		}
		service := npc.StockService()
		for slot, stock := range npc.Vende {
			if stock.Index == 0 {
				continue
			}
			if _, known := catalog.Items[stock.Index]; !known {
				ix.Issues = append(ix.Issues, Issue{"warning", "sale_unknown_item", npc.Name, fmt.Sprintf("sale slot %d holds unknown item %d", slot, stock.Index)})
				continue
			}
			entry := DropItem{ItemID: stock.Index, Name: itemName(catalog, stock.Index), Slot: slot}
			mob.Stock = append(mob.Stock, entry)
			refs := item(stock.Index)
			refs.AuthoredBy = append(refs.AuthoredBy, SaleRef{NPC: npc.Name, Slot: slot})
			if service == model.SkillStock && slot < model.ShopDisplaySlots && stock.Index >= 5000 && stock.Index <= 5095 {
				mob.Lessons = append(mob.Lessons, entry)
				refs.TaughtBy = append(refs.TaughtBy, SaleRef{NPC: npc.Name, Slot: slot})
			}
		}
		if service == model.NormalStock {
			for slot, sold := range model.CompactShopStock(npc.Vende) {
				if _, known := catalog.Items[sold.Index]; !known {
					continue
				}
				mob.Sells = append(mob.Sells, DropItem{ItemID: sold.Index, Name: itemName(catalog, sold.Index), Slot: slot})
				refs := item(sold.Index)
				refs.SoldBy = append(refs.SoldBy, SaleRef{NPC: npc.Name, Slot: slot})
			}
		}
		if _, duplicate := ix.mobs[npc.Name]; duplicate {
			ix.Issues = append(ix.Issues, Issue{"warning", "duplicate_template", npc.Name, "two NPC templates share this name"})
			ix.names = slices.DeleteFunc(ix.names, func(n nameEntry) bool { return n.Key == npc.Name })
		}
		ix.mobs[npc.Name] = mob
		templates[npc.Name] = mob
		ix.names = append(ix.names, nameEntry{SearchHit: SearchHit{Kind: "mob", Key: npc.Name, Name: npc.VisibleName()}, label: normalizeSearch(npc.VisibleName()), alias: normalizeSearch(npc.Name)})
		templates[generName(npc.Name)] = mob
	}
	for _, g := range geners {
		reservedBy := ""
		if g.Enabled {
			reservedBy = reserved[g.Index]
		}
		var leader *MobRefs
		for _, part := range []struct{ role, name string }{{"leader", g.Leader}, {"follower", g.Follower}} {
			mob := templates[part.name]
			if mob == nil {
				mob = templates[generName(part.name)]
			}
			if mob == nil {
				// Only an enabled generator the World actually loads fails the boot.
				severity, detail := "warning", fmt.Sprintf("%s %q has no NPC template", part.role, part.name)
				if g.Enabled && reservedBy == "" {
					severity = "error"
				}
				if reservedBy != "" {
					detail += fmt.Sprintf(" (reserved for %s; skipped at boot)", strings.ReplaceAll(reservedBy, "_", " "))
				}
				ix.Issues = append(ix.Issues, Issue{severity, "generator_missing_template", fmt.Sprintf("NPCGener[%d]", g.Index), detail})
				continue
			}
			if part.role == "follower" && mob == leader {
				mob.Spawns[len(mob.Spawns)-1].Role = "both"
				continue
			}
			if part.role == "leader" {
				leader = mob
			}
			mob.Spawns = append(mob.Spawns, SpawnRef{Generator: g.Index, Enabled: g.Enabled, Reserved: reservedBy, Role: part.role,
				X: g.Segments[0].X, Y: g.Segments[0].Y, MaxMobs: g.MaxNumMob})
		}
	}
	if projected, err := webcatalog.ProjectQuests(quests, zones, catalogItems(catalog)); err != nil {
		ix.Issues = append(ix.Issues, Issue{"warning", "quest_projection", "quests.json", err.Error()})
	} else {
		exchanges := make(map[int]map[uint16]uint16)
		for _, def := range quests.Quests {
			if len(def.Rewards.WeaponExchange) > 0 {
				exchanges[def.ID] = def.Rewards.WeaponExchange
			}
		}
		for _, quest := range projected {
			if r := quest.Recharge; r != nil {
				refs := item(r.ItemID)
				refs.Quests = append(refs.Quests, QuestRef{ID: quest.ID, Name: quest.Name, Role: "recharge", Counter: r.Counter, Quantity: r.Quantity})
			}
			if pairs := exchanges[quest.ID]; len(pairs) > 0 {
				inputs := map[uint16][]uint16{}
				for _, from := range slices.Sorted(maps.Keys(pairs)) {
					to := pairs[from]
					inputs[to] = append(inputs[to], from)
					refs := item(from)
					refs.Quests = append(refs.Quests, QuestRef{ID: quest.ID, Name: quest.Name, Role: "exchange_input", Alternatives: []uint16{to}})
				}
				for _, to := range slices.Sorted(maps.Keys(inputs)) {
					refs := item(to)
					refs.Quests = append(refs.Quests, QuestRef{ID: quest.ID, Name: quest.Name, Role: "exchange_output", Alternatives: inputs[to]})
				}
			}
			for _, part := range []struct {
				role  string
				items []webcatalog.QuestItem
			}{{"required", quest.RequiredItems}, {"consumed", quest.ConsumedItems}, {"reward", quest.RewardItems}} {
				for _, used := range part.items {
					if _, known := catalog.Items[used.ID]; !known {
						ix.Issues = append(ix.Issues, Issue{"warning", "quest_unknown_item", quest.Name, fmt.Sprintf("%s item %d is not in the catalog", part.role, used.ID)})
						continue
					}
					refs := item(used.ID)
					refs.Quests = append(refs.Quests, QuestRef{ID: quest.ID, Name: quest.Name, Role: part.role})
				}
			}
		}
	}
	for id, refs := range ix.items {
		ix.names = append(ix.names, nameEntry{SearchHit: SearchHit{Kind: "item", Key: strconv.Itoa(int(id)), Name: refs.Name}, label: normalizeSearch(refs.Name)})
	}
	sort.Slice(ix.names, func(i, j int) bool {
		a, b := ix.names[i], ix.names[j]
		if a.label != b.label {
			return a.label < b.label
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Key < b.Key
	})
	sort.Slice(ix.Issues, func(i, j int) bool {
		if ix.Issues[i].Severity != ix.Issues[j].Severity {
			return ix.Issues[i].Severity == "error"
		}
		return ix.Issues[i].Subject < ix.Issues[j].Subject
	})
	return ix
}

func catalogItems(catalog model.Catalog) []webcatalog.Item {
	items := make([]webcatalog.Item, 0, len(catalog.Items))
	for id, def := range catalog.Items {
		if id != 0 && def.Name != "NULL" {
			items = append(items, webcatalog.Item{ID: id, Name: itemName(catalog, id)})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (ix *Index) Item(id uint16) (ItemRefs, bool) {
	refs, ok := ix.items[id]
	if !ok {
		return ItemRefs{}, false
	}
	return *refs, true
}

func (ix *Index) Mob(name string) (MobRefs, bool) {
	refs, ok := ix.mobs[name]
	if !ok {
		return MobRefs{}, false
	}
	return *refs, true
}

type SearchHit struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Search returns the first page for callers that need a smaller preview.
func (ix *Index) Search(query string, limit int) []SearchHit {
	hits, _, _ := ix.SearchPage(query, "", limit)
	return hits
}

func (ix *Index) continuation(query string, pos int) string {
	prefix := strconv.Itoa(pos)
	sum := sha256.Sum256([]byte(ix.buildID + "|" + prefix + "|" + query))
	return fmt.Sprintf("%s.%x", prefix, sum[:16])
}

// SearchPage scans exact matches first, then substrings. The cursor points
// at the first unread match in this two-pass order.
func (ix *Index) SearchPage(query, cursor string, limit int) ([]SearchHit, string, bool) {
	q := normalizeSearch(query)
	size := len(ix.names)
	start := 0
	if cursor != "" {
		raw, _, ok := strings.Cut(cursor, ".")
		n, err := strconv.Atoi(raw)
		if !ok || err != nil || n < 1 || n >= size*2 || cursor != ix.continuation(q, n) {
			return nil, "", false
		}
		start = n
	}
	limit = min(50, max(0, limit))
	hits := []SearchHit{}
	if q == "" || limit == 0 {
		return hits, "", true
	}
	for pos := start; pos < size*2; pos++ {
		n := &ix.names[pos%size]
		exact := n.label == q || n.alias == q
		if exact != (pos < size) {
			continue
		}
		if !exact && !strings.Contains(n.label, q) && !strings.Contains(n.alias, q) {
			continue
		}
		if len(hits) == limit {
			return hits, ix.continuation(q, pos), true
		}
		hits = append(hits, n.SearchHit)
	}
	return hits, "", true
}
