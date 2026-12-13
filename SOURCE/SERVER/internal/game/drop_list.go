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
	monster, nameKey, itemKey string
	source                    uint32
	item                      uint16
	rates                     []int
	fixed                     []float64
	flags                     uint16
}

type dropListData struct {
	relations []dropListRelation
	catalog   [2][]dropListRelation
}

func newDropListData(relations []dropListRelation) *dropListData {
	data := &dropListData{relations: relations}
	sources := make(map[uint32]bool)
	items := make(map[uint16]bool)
	for _, r := range relations {
		if !items[r.item] {
			items[r.item] = true
			data.catalog[wire.DropListItems] = append(data.catalog[wire.DropListItems], r)
		}
		if !sources[r.source] {
			sources[r.source] = true
			if r.flags&8 != 0 {
				r.monster = strings.TrimSuffix(r.monster, " [area]") + " [boss]"
				r.nameKey = strings.Replace(r.nameKey, " [area] ", " [boss] ", 1)
			}
			data.catalog[wire.DropListMonsters] = append(data.catalog[wire.DropListMonsters], r)
		}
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
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.nameKey != b.nameKey {
			return a.nameKey < b.nameKey
		}
		return a.item < b.item
	})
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
	sources := map[uint32]bool{}
	chance := float64(e.status.RatePercent) / 100
	for i := range rows {
		r := &rows[i]
		if r.flags&8 != 0 {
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
		if w.npcDefinitionState != nil && w.npcDefinitionState.spawned[npc.Name] && npc.Tipo == model.TipoMonstro {
			add(uint32(i+1), npc.VisibleName(), npc.Name)
		}
	}
	for i, boss := range w.bossCatalog.Bosses {
		if base := w.npcDefByName(boss.NPC); base != nil {
			def := bossDefFrom(base, boss)
			add(uint32(len(w.npcs)+i+1), def.VisibleName()+" [boss]", def.Name)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].nameKey != rows[j].nameKey {
			return rows[i].nameKey < rows[j].nameKey
		}
		return rows[i].item < rows[j].item
	})
	w.dropListEvent, w.dropListEventIndex = e, newDropListData(rows)
	return w.dropListEventIndex
}

func dropListChance(r dropListRelation, bonus int) uint32 {
	miss := 1.0
	for _, base := range r.rates {
		rate := applyDropBonus(base, bonus)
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
	decoded, _ := charmap.Windows1252.NewDecoder().String(q.Query)
	key := dropSearchKey(strings.TrimSpace(decoded))
	bonus := w.dropBonusFor(p)
	data := w.dropListData(now)
	list := data.relations
	catalog := q.Version == wire.DropListCatalog && q.Mode <= wire.DropListItems
	if catalog {
		list = data.catalog[q.Mode]
	}
	numeric, numericErr := strconv.ParseUint(key, 10, 16)
	match := func(r dropListRelation) bool {
		switch q.Mode {
		case wire.DropListMonster:
			return q.Selection == w.dropListMonsterSelection(r.source)
		case wire.DropListItem:
			return uint64(r.item) == q.Selection
		case wire.DropListItems:
			if catalog && numericErr == nil {
				return uint64(r.item) == numeric
			}
			return key == "" || strings.Contains(r.itemKey, key) || (numericErr == nil && uint64(r.item) == numeric) || q.Items[r.item/8]&(1<<uint(r.item%8)) != 0
		default:
			return key == "" || strings.Contains(r.nameKey, key)
		}
	}
	var total uint32
	var first, page [wire.DropListPageSize]dropListRelation
	var count int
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
	rows := make([]wire.DropListRow, 0, wire.DropListPageSize)
	for _, r := range page[:count] {
		if catalog {
			if q.Mode == wire.DropListMonsters {
				rows = append(rows, wire.DropListRow{Selection: w.dropListMonsterSelection(r.source), Monster: dropListName(r.monster)})
			} else {
				rows = append(rows, wire.DropListRow{Item: r.item})
			}
		} else {
			name := r.monster
			if q.Mode == wire.DropListItem && r.flags&8 != 0 {
				name = strings.TrimSuffix(name, " [area]")
			}
			rows = append(rows, wire.DropListRow{Item: r.item, Flags: r.flags, Base: dropListChance(r, 0), Current: dropListChance(r, bonus), Monster: dropListName(name)})
		}
	}
	s.Send(wire.DropListResult(q, total, int32(bonus), 0, rows))
}

func (w *World) dropListMonsterSelection(source uint32) uint64 {
	return uint64(w.dropListGeneration)<<32 | uint64(source)
}
