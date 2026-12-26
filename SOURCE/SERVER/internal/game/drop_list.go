package game

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

type dropListRelation struct {
	monster, nameKey, itemKey, suffix, labelKey string
	source                                      uint32
	item                                        uint16
	rates                                       []int
	fixed                                       []float64
	flags                                       uint16
}

type dropListData struct {
	relations []dropListRelation
	catalog   [2][]dropListRelation
	bySource  map[uint32][]uint32
	byItem    map[uint16][]uint32
}

func sortDropRelations(rows []dropListRelation) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.nameKey != b.nameKey {
			return a.nameKey < b.nameKey
		}
		if a.item != b.item {
			return a.item < b.item
		}
		return a.source < b.source
	})
}

func (r dropListRelation) label(name string) string {
	encoded := dropListName(name)
	return encoded[:min(len(encoded), 47-len(r.suffix))] + r.suffix
}

func newDropListData(relations []dropListRelation) *dropListData {
	data := &dropListData{relations: relations}
	// Detect collisions after the wire conversion. Keep search and sort keys separate.
	owners := make(map[string]uint32)
	collisions := make(map[uint32]bool)
	for _, r := range relations {
		name := r.monster
		if r.flags&8 != 0 {
			name = strings.TrimSuffix(name, " [area]") + " [boss]"
		}
		key := dropListName(name)
		if prior, ok := owners[key]; ok && prior != r.source {
			collisions[prior], collisions[r.source] = true, true
		}
		owners[key] = r.source
	}
	for i := range relations {
		r := &relations[i]
		r.suffix, r.labelKey = "", ""
		if collisions[r.source] {
			r.suffix = " #" + strconv.FormatUint(uint64(r.source), 10)
			r.labelKey = dropSearchKey(r.monster + r.suffix)
		}
	}
	data.bySource = make(map[uint32][]uint32)
	data.byItem = make(map[uint16][]uint32)
	for i, r := range relations {
		if len(data.byItem[r.item]) == 0 {
			data.catalog[wire.DropListItems] = append(data.catalog[wire.DropListItems], r)
		}
		if len(data.bySource[r.source]) == 0 {
			if r.flags&8 != 0 {
				r.monster = strings.TrimSuffix(r.monster, " [area]") + " [boss]"
				r.nameKey = strings.Replace(r.nameKey, " [area] ", " [boss] ", 1)
				if r.suffix != "" {
					r.labelKey = dropSearchKey(r.monster + r.suffix)
				}
			}
			data.catalog[wire.DropListMonsters] = append(data.catalog[wire.DropListMonsters], r)
		}
		data.bySource[r.source] = append(data.bySource[r.source], uint32(i))
		data.byItem[r.item] = append(data.byItem[r.item], uint32(i))
	}
	itemCatalog := data.catalog[wire.DropListItems]
	sort.Slice(itemCatalog, func(i, j int) bool {
		a, b := itemCatalog[i], itemCatalog[j]
		if a.itemKey != b.itemKey {
			return a.itemKey < b.itemKey
		}
		return a.item < b.item
	})
	return data
}

func (w *World) rebuildDropListData() {
	w.dropListGeneration++
	if w.dropListGeneration == 0 {
		w.dropListGeneration++
	}
	w.dropListIndex = newDropListData(w.buildDropListIndex())
	w.dropListEvent = nil
	w.dropListEventIndex = nil
}

func dropSearchKey(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "_", " ")
	folded := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(s))
	return strings.Join(strings.Fields(folded), " ")
}

func (w *World) buildDropListIndex() []dropListRelation {
	result := make([]dropListRelation, 0)
	appendMob := func(source uint32, def *model.NPCDef, label string, extras []model.BossDrop) {
		if def == nil || def.Score == nil || def.Tipo != model.TipoMonstro {
			return
		}
		byItem := map[uint16]*dropListRelation{}
		get := func(id uint16) *dropListRelation {
			if id == 0 || id >= 6500 {
				return nil
			}
			item, ok := w.items[id]
			if !ok {
				return nil
			}
			if byItem[id] == nil {
				byItem[id] = &dropListRelation{source: source, monster: strings.ReplaceAll(label, "_", " "), nameKey: dropSearchKey(label + " " + def.Name), itemKey: dropSearchKey(item.Name), item: id}
			}
			return byItem[id]
		}
		for slot := range def.Carry {
			if slot >= model.MaxCarry {
				break
			}
			index, percent := model.CarryDropForSlot(def, w.items, slot)
			r := get(index)
			if r == nil {
				continue
			}
			if percent > 0 {
				r.fixed = append(r.fixed, float64(percent)/100)
			} else {
				rate, _ := model.DropRateForSlot(w.dropRates, slot, int(def.Score.Level))
				r.rates = append(r.rates, rate)
			}
			r.flags |= 1
		}
		for _, extra := range extras {
			if r := get(extra.Item); r != nil {
				r.fixed = append(r.fixed, float64(extra.ChancePercent)/100)
				r.flags |= 2
			}
		}
		for _, r := range byItem {
			result = append(result, *r)
		}
	}
	for i := range w.npcs {
		if w.npcDefinitionState == nil || !w.npcDefinitionState.spawned[w.npcs[i].Name] {
			continue
		}
		appendMob(uint32(i+1), &w.npcs[i], w.npcs[i].VisibleName(), nil)
	}
	for i, boss := range w.bossCatalog.Bosses {
		base := w.npcDefByName(boss.NPC)
		if base == nil {
			continue
		}
		def := bossDefFrom(base, boss)
		name := def.VisibleName()
		source := uint32(len(w.npcs) + i + 1)
		appendMob(source, def, name+" [boss]", boss.Drops)
		if boss.AreaReward.Item != 0 && boss.AreaReward.Item < 6500 && boss.AreaReward.Amount > 0 {
			if item, ok := w.items[boss.AreaReward.Item]; ok {
				result = append(result, dropListRelation{source: source, monster: strings.ReplaceAll(name, "_", " ") + " [area]", nameKey: dropSearchKey(name + " [area] " + def.Name), itemKey: dropSearchKey(item.Name), item: boss.AreaReward.Item, fixed: []float64{1}, flags: 8})
			}
		}
	}
	sortDropRelations(result)
	return result
}

func dropListName(name string) string {
	encoded := make([]byte, 0, 47)
	for _, r := range name {
		value, ok := charmap.Windows1252.EncodeRune(r)
		if !ok || r < 32 || r == 127 {
			value = '?'
		}
		encoded = append(encoded, value)
		if len(encoded) == 47 {
			break
		}
	}
	return string(encoded)
}

func (w *World) dropListData(now time.Time) *dropListData {
	if w.dropListIndex == nil {
		w.rebuildDropListData()
	}
	e := w.globalDrop
	if e == nil || !e.status.Active || (e.status.EndsAt != nil && !now.Before(*e.status.EndsAt)) ||
		(e.status.MaxDrops > 0 && e.status.Dropped+e.reserved >= e.status.MaxDrops) {
		return w.dropListIndex
	}
	item, known := w.items[e.status.ItemID]
	if !known || e.status.ItemID == 0 || e.status.ItemID >= 6500 {
		return w.dropListIndex
	}
	if w.dropListEvent == e {
		return w.dropListEventIndex
	}
	rows := append([]dropListRelation(nil), w.dropListIndex.relations...)
	eligible := func(name string) bool {
		state := w.npcDefinitionState
		return state != nil && state.spawned[name] && (state.eventLoot == nil || state.eventLoot[name])
	}
	sources := map[uint32]bool{}
	chance := float64(e.status.RatePercent) / 100
	for i := range rows {
		r := &rows[i]
		if r.flags&8 != 0 || r.source > 0 && int(r.source) <= len(w.npcs) && !eligible(w.npcs[r.source-1].Name) {
			continue
		}
		if r.item == e.status.ItemID {
			r.fixed = append(append([]float64(nil), r.fixed...), chance)
			r.flags |= 4
			sources[r.source] = true
		}
	}
	add := func(source uint32, name, alias string) {
		name = strings.ReplaceAll(name, "_", " ")
		if sources[source] {
			return
		}
		sources[source] = true
		rows = append(rows, dropListRelation{source: source, monster: name, nameKey: dropSearchKey(name + " " + alias), itemKey: dropSearchKey(item.Name), item: e.status.ItemID, fixed: []float64{chance}, flags: 4})
	}
	for i, npc := range w.npcs {
		if eligible(npc.Name) && npc.Tipo == model.TipoMonstro {
			add(uint32(i+1), npc.VisibleName(), npc.Name)
		}
	}
	for i, boss := range w.bossCatalog.Bosses {
		if base := w.npcDefByName(boss.NPC); base != nil {
			def := bossDefFrom(base, boss)
			add(uint32(len(w.npcs)+i+1), def.VisibleName()+" [boss]", def.Name)
		}
	}
	sortDropRelations(rows)
	w.dropListEvent, w.dropListEventIndex = e, newDropListData(rows)
	return w.dropListEventIndex
}

// dropListChance uses the total drop percentage: drop_rate and player bonus.
func dropListChance(r dropListRelation, percent int) uint32 {
	miss := 1.0
	for _, base := range r.rates {
		rate := model.ScaleDropRate(base, percent)
		if rate <= 1 {
			return wire.DropListChanceScale
		}
		miss *= 1 - 1/float64(rate)
	}
	for _, chance := range r.fixed {
		miss *= 1 - chance
	}
	return uint32(math.Round((1 - miss) * wire.DropListChanceScale))
}

func (w *World) onDropListQuery(s *gameNet.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld {
		return
	}
	q, ok := wire.ParseDropListQuery(pkt)
	if !ok {
		return
	}
	now := w.now()
	if !p.LastDropList.IsZero() && now.Sub(p.LastDropList) < 250*time.Millisecond {
		q.Offset = 0
		s.Send(wire.DropListResult(q, 0, 0, 1, nil))
		return
	}
	p.LastDropList = now
	bonus := w.dropBonusFor(p)
	data := w.dropListData(now)
	catalog := q.Version == wire.DropListCatalog && q.Mode <= wire.DropListItems
	var page [wire.DropListPageSize]dropListRelation
	var count int
	var total uint32
	if q.Mode == wire.DropListMonster || q.Mode == wire.DropListItem {
		var positions []uint32
		if q.Mode == wire.DropListItem {
			positions = data.byItem[uint16(q.Selection)]
		} else if uint32(q.Selection>>32) == w.dropListGeneration {
			positions = data.bySource[uint32(q.Selection)]
		}
		total = uint32(len(positions))
		if q.Offset >= total {
			q.Offset = 0
		}
		positions = positions[q.Offset:]
		count = min(len(page), len(positions))
		for i, pos := range positions[:count] {
			page[i] = data.relations[pos]
		}
	} else {
		decoded, _ := charmap.Windows1252.NewDecoder().String(q.Query)
		key := dropSearchKey(strings.TrimSpace(decoded))
		list := data.relations
		if catalog {
			list = data.catalog[q.Mode]
		}
		numeric, numericErr := strconv.ParseUint(key, 10, 16)
		match := func(r dropListRelation) bool {
			switch q.Mode {
			case wire.DropListItems:
				if catalog && numericErr == nil {
					return uint64(r.item) == numeric
				}
				return key == "" || strings.Contains(r.itemKey, key) || (numericErr == nil && uint64(r.item) == numeric) || q.Items[r.item/8]&(1<<uint(r.item%8)) != 0
			default:
				return key == "" || strings.Contains(r.nameKey, key) || strings.Contains(r.labelKey, key)
			}
		}
		var first [wire.DropListPageSize]dropListRelation
		for _, r := range list {
			if match(r) {
				if total < wire.DropListPageSize {
					first[total] = r
				}
				if total >= q.Offset && count < len(page) {
					page[count] = r
					count++
				}
				total++
			}
		}
		if q.Offset >= total {
			q.Offset = 0
			page, count = first, int(min(total, wire.DropListPageSize))
		}
	}
	rows := make([]wire.DropListRow, 0, wire.DropListPageSize)
	for _, r := range page[:count] {
		if catalog {
			if q.Mode == wire.DropListMonsters {
				rows = append(rows, wire.DropListRow{Selection: w.dropListMonsterSelection(r.source), Monster: r.label(r.monster)})
			} else {
				rows = append(rows, wire.DropListRow{Item: r.item})
			}
		} else {
			name := r.monster
			if q.Mode == wire.DropListItem && r.flags&8 != 0 {
				name = strings.TrimSuffix(name, " [area]")
			}
			rows = append(rows, wire.DropListRow{Item: r.item, Flags: r.flags, Base: dropListChance(r, w.totalDropPercent(0)), Current: dropListChance(r, w.totalDropPercent(bonus)), Monster: r.label(name)})
		}
	}
	s.Send(wire.DropListResult(q, total, int32(bonus), 0, rows))
}

func (w *World) dropListMonsterSelection(source uint32) uint64 {
	return uint64(w.dropListGeneration)<<32 | uint64(source)
}
