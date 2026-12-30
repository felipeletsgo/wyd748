package game

import (
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestDropListBossUsesOwnTableAndSharedAreaReward(t *testing.T) {
	level := uint32(4)
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{412: {Index: 412}, 413: {Index: 413}, 414: {Index: 414}},
		npcs: []model.NPCDef{{Name: "Base", DisplayName: "Visible", Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: []model.Item{{Index: 412}}}},
		bossCatalog: model.BossCatalog{Bosses: []model.BossConfig{{Name: "Boss_Config", NPC: "Base", Stats: model.BossStats{Level: &level},
			Drops: []model.BossDrop{{Item: 412, ChancePercent: 20}, {Item: 413, ChancePercent: 25}}, AreaReward: model.BossAreaReward{Item: 414, Amount: 3}}}}})
	w.dropRates[0] = 1000
	var foundBoss, foundArea bool
	relations := w.buildDropListIndex()
	for _, r := range relations {
		if r.flags == 2 && r.item == 412 {
			foundBoss = true
			if len(r.rates) != 0 || dropListChance(r, 100) != 200_000_000 || dropListChance(r, 200) != 200_000_000 {
				t.Fatal("boss inherited ordinary carry or changed its fixed chance with a player bonus")
			}
		}
		if r.flags == 8 && r.item == 414 {
			foundArea = true
			if dropListChance(r, 100) != wire.DropListChanceScale || !strings.Contains(r.nameKey, "boss config") {
				t.Fatal("shared area reward lacks its condition or search alias")
			}
		}
	}
	if !foundBoss || !foundArea {
		t.Fatal("boss drops or shared area reward are missing")
	}
	monsters := newDropListData(relations).catalog[wire.DropListMonsters]
	if len(monsters) != 1 || !strings.HasSuffix(monsters[0].monster, " [boss]") {
		t.Fatalf("boss area rewards did not group under the boss: %+v", monsters)
	}
	for _, r := range relations {
		if r.source != monsters[0].source {
			t.Fatal("the boss details would skip a configured reward")
		}
	}
}

func TestDropListCatalogPaginatesEntitiesAndOpensExactDetails(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Reader", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.items = map[uint16]model.ItemDef{}
	var carry []model.Item
	for id := uint16(422); id < 434; id++ {
		w.items[id] = model.ItemDef{Index: id, Name: "Catalog_Item"}
		carry = append(carry, model.Item{Index: id})
	}
	w.npcDefinitionState = &npcDefinitionRuntime{spawned: map[string]bool{}}
	add := func(name string, drops []model.Item) {
		w.npcDefinitionState.spawned[name] = true
		w.npcs = append(w.npcs, model.NPCDef{Name: name, Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: drops})
	}
	add("Archer", carry)
	add("Archer_Elite", carry[:1])
	for i := 0; i < 11; i++ {
		add("Skeleton"+string(rune('A'+i)), carry[:1])
	}
	query := func(mode byte, text string, offset uint32, selection uint64) []byte {
		t.Helper()
		p.LastDropList = time.Time{}
		request := dropQueryPacket(mode, text, offset)
		request[12] = wire.DropListCatalog
		if selection != 0 {
			binary.LittleEndian.PutUint64(request[24:32], selection)
		}
		w.handle(command{s: p.Session, pkt: request})
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) || packet[12] != wire.DropListCatalog || packet[14] != mode || packet[15] != 0 {
			t.Fatalf("invalid catalog reply for mode %d", mode)
		}
		return packet
	}
	checkPage := func(packet []byte, total, offset uint32, count uint16) {
		t.Helper()
		if binary.LittleEndian.Uint32(packet[24:28]) != total || binary.LittleEndian.Uint32(packet[20:24]) != offset || binary.LittleEndian.Uint16(packet[32:34]) != count {
			t.Fatalf("unexpected page header: %x", packet[20:36])
		}
	}
	checkPage(query(wire.DropListMonsters, "", 10, 0), 13, 10, 3)
	archers := query(wire.DropListMonsters, "archer", 0, 0)
	checkPage(archers, 2, 0, 2)
	if string(archers[56:62]) != "Archer" || archers[62] != 0 || binary.LittleEndian.Uint16(archers[36:38]) != 0 {
		t.Fatal("the monster catalog row contains a relationship")
	}
	selection := uint64(binary.LittleEndian.Uint32(archers[52:56]))<<32 | uint64(binary.LittleEndian.Uint32(archers[40:44]))
	details := query(wire.DropListMonster, "", 10, selection)
	checkPage(details, 12, 10, 2)
	if binary.LittleEndian.Uint16(details[36:38]) != 432 || binary.LittleEndian.Uint32(details[44:48]) == 0 {
		t.Fatal("the exact monster details lost item order or chance")
	}
	checkPage(query(wire.DropListItems, "catalog item", 10, 0), 12, 10, 2)
	items := query(wire.DropListItems, "422", 0, 0)
	checkPage(items, 1, 0, 1)
	if binary.LittleEndian.Uint16(items[36:38]) != 422 || !reflect.DeepEqual(items[38:104], make([]byte, 66)) {
		t.Fatal("the item catalog row contains drop details")
	}
	checkPage(query(wire.DropListItem, "", 10, 422), 13, 10, 3)
	checkPage(query(wire.DropListItem, "", 10, 423), 1, 0, 1)
	// Reordering definitions after invalidation must never retarget a selection.
	w.npcs[0], w.npcs[1] = w.npcs[1], w.npcs[0]
	w.dropListIndex = nil
	checkPage(query(wire.DropListMonster, "", 0, selection), 0, 0, 0)
}

func TestQuestCarryPercentMatchesLootAndDropList(t *testing.T) {
	defs, _ := officialNPCDataset(t)
	catalog, _ := fairyDustCatalog(t)
	for _, tc := range []struct {
		item    uint16
		percent int
		names   []string
	}{
		{4038, 10, []string{"Rei_Gremlin", "Rei_Gremlin_", "Chefe_Krill", "Chefe_Krill_", "Javali", "Lobo"}},
		{4039, 10, []string{"Dreadtaurs", "Dreadtaurs_", "Carb_High", "Carb_High_"}},
		{4080, 30, []string{"Rei_Taurus@"}},
	} {
		for _, name := range tc.names {
			t.Run(name, func(t *testing.T) {
				if defs[name] == nil {
					t.Fatal("missing monster")
				}
				def := *defs[name]
				p, _ := networkedTestPlayer(1, "Hunter", 2100, 2100)
				w := worldWithNetworkedPlayers(p)
				w.items, w.npcs = catalog.Items, []model.NPCDef{def}
				w.npcDefinitionState = &npcDefinitionRuntime{spawned: map[string]bool{name: true}}
				found := false
				for _, row := range w.buildDropListIndex() {
					if row.item == tc.item {
						found = true
						if len(row.fixed) != 1 || len(row.rates) != 0 ||
							dropListChance(row, 200) != uint32(tc.percent)*(wire.DropListChanceScale/100) {
							t.Fatalf("unexpected quest item chances: %+v", row)
						}
					}
				}
				if !found {
					t.Fatal("missing quest item in drop list")
				}
				// Isolate the quest item without changing any of its slot positions.
				def.Carry = append([]model.Item(nil), def.Carry...)
				for i, item := range def.Carry {
					if item.Index != tc.item {
						def.Carry[i] = model.Item{}
					}
				}
				for roll := 0; roll < 100; roll++ {
					w.rng = fixedRNG{value: roll}
					clear(p.Char.Inv[:])
					drops := w.planMobDrops(p, &Mob{Def: &def})
					if roll < tc.percent {
						if len(drops) != 1 || drops[0].item.Index != tc.item || drops[0].inventoryPos < 0 {
							t.Fatalf("roll %d: expected exactly one inventory reward, got %+v", roll, drops)
						}
					} else if len(drops) != 0 {
						t.Fatalf("roll %d: unexpected reward", roll)
					}
				}
			})
		}
	}
}

func TestLaunchCarryPolicyMatchesDropListAndMobLoot(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Hunter", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.items = map[uint16]model.ItemDef{
		412: {Index: 412}, 413: {Index: 413}, 419: {Index: 419}, 420: {Index: 420},
		2310: {Index: 2310}, 2400: {Index: 2400}, 2370: {Index: 2370, ReqLevel: 200},
		2319: {Index: 2319}, 2409: {Index: 2409}, 2379: {Index: 2379, ReqLevel: 255},
	}
	carry := []model.Item{{Index: 412}, {Index: 413}, {Index: 2310}, {Index: 2400}, {Index: 2319}, {Index: 2409}}
	w.npcs = []model.NPCDef{{Name: "Ordinary", Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: carry}}
	w.npcDefinitionState = &npcDefinitionRuntime{spawned: map[string]bool{"Ordinary": true}}
	want := []uint16{419, 420, 2310, 2400}
	var listed, planned []uint16
	for _, row := range w.buildDropListIndex() {
		listed = append(listed, row.item)
	}
	for _, drop := range w.planMobDrops(p, &Mob{Def: &w.npcs[0]}) {
		planned = append(planned, drop.item.Index)
	}
	if !reflect.DeepEqual(listed, want) || !reflect.DeepEqual(planned, want) {
		t.Fatalf("listed %v, planned %v, want %v", listed, planned, want)
	}
	if carry[0].Index != 412 || carry[4].Index != 2319 {
		t.Fatal("drop rules mutated the authored or stored carry")
	}
	if got := model.LaunchCarryDropIndex(&model.NPCDef{Name: "HG_Lich"}, w.items, 413); got != 413 {
		t.Fatalf("Hell Gate boss powder changed to %d", got)
	}
	for _, name := range []string{"RT_LichKing", "HellAmonChief", "COL_Lugefer"} {
		npc := &model.NPCDef{Name: name, CombatRole: "boss"}
		for powder, scrap := range map[uint16]uint16{412: 419, 413: 420, 4141: 420} {
			if got := model.LaunchCarryDropIndex(npc, w.items, powder); got != scrap {
				t.Errorf("%s item %d: got %d, want %d", name, powder, got, scrap)
			}
		}
	}
}

func dropQueryPacket(mode byte, query string, offset uint32) []byte {
	b := inboundPacket(wire.OpDropListQuery, wire.DropListQuerySize)
	binary.LittleEndian.PutUint16(b[12:14], 1)
	b[14] = mode
	binary.LittleEndian.PutUint32(b[16:20], 17)
	binary.LittleEndian.PutUint32(b[20:24], offset)
	copy(b[24:88], query)
	return b
}

func TestDropListProbabilityCombinesRollsAndExactBonus(t *testing.T) {
	r := dropListRelation{rates: []int{4, 4}}
	if got := dropListChance(r, 100); got != 437_500_000 {
		t.Fatalf("two 25%% rolls: %d", got)
	}
	if got := dropListChance(r, 200); got != 750_000_000 {
		t.Fatalf("exact rate 2 with +100%%: %d", got)
	}
	if dropListChance(dropListRelation{rates: []int{32000}}, 100) != 31250 {
		t.Fatal("rare chance lost precision")
	}
	if dropListChance(dropListRelation{rates: []int{0, 32000}}, 100) != wire.DropListChanceScale {
		t.Fatal("guaranteed slot lost")
	}
}

func TestDropListSearchPagingLocalizedMaskAndReadOnly(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Reader", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.items = map[uint16]model.ItemDef{419: {Index: 419, Name: "Oriharukon_Scrap"}}
	spawned := make(map[string]bool)
	for i := 0; i < 13; i++ {
		name := "Skeleton" + string(rune('A'+i))
		spawned[name] = true
		w.npcs = append(w.npcs, model.NPCDef{Name: name, Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: []model.Item{{Index: 419}}})
	}
	w.npcs[0].DisplayName = "Undead_Archer"
	w.npcs = append(w.npcs, model.NPCDef{Name: "Shop", Tipo: model.TipoNPC, Score: &model.Score{}, Carry: []model.Item{{Index: 419}}})
	w.npcs = append(w.npcs, model.NPCDef{Name: "RemovedFromNPCGener", Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: []model.Item{{Index: 419}}})
	w.npcDefinitionState = &npcDefinitionRuntime{spawned: spawned}
	before := accountStateSnapshot(p.Account)
	query := dropQueryPacket(0, "skeleton", 10)
	w.handle(command{s: p.Session, pkt: query})
	packet, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) {
		t.Fatal("no response through ingress")
	}
	if len(packet) != wire.DropListResultSize || binary.LittleEndian.Uint32(packet[24:28]) != 13 || binary.LittleEndian.Uint16(packet[32:34]) != 3 {
		t.Fatal("paging includes NPC shops or loses monsters")
	}
	if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
		t.Fatal("search changed economic state")
	}
	p.LastDropList = time.Time{}
	w.onDropListQuery(p.Session, dropQueryPacket(0, "undead archer", 0))
	packet, ok = p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || binary.LittleEndian.Uint32(packet[24:28]) != 1 {
		t.Fatal("the visible monster name cannot be searched")
	}
	p.LastDropList = time.Time{}
	w.onDropListQuery(p.Session, dropQueryPacket(0, "removedfromnpcgener", 0))
	packet, ok = p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || binary.LittleEndian.Uint32(packet[24:28]) != 0 || binary.LittleEndian.Uint16(packet[32:34]) != 0 {
		t.Fatal("an NPC template without an active spawn source appeared in the drop list")
	}
	query = dropQueryPacket(1, "po inexistente", 0)
	query[88+419/8] |= 1 << uint(419%8)
	p.LastDropList = time.Time{}
	w.onDropListQuery(p.Session, query)
	packet, ok = p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || binary.LittleEndian.Uint32(packet[24:28]) != 13 {
		t.Fatal("localized item mask did not resolve known ID")
	}
	w.onDropListQuery(p.Session, query)
	packet, ok = p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || packet[15] != 1 {
		t.Fatal("repeated searches were not throttled")
	}
	p.LastDropList = time.Time{}
	p.InWorld = false
	w.onDropListQuery(p.Session, query)
	if p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("search outside world was served")
	}
}

func TestDropListEventExpiryAndCacheIsolation(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{419: {Index: 419, Name: "Scrap"}, 413: {Index: 413, Name: "Event reward"}},
		npcs: []model.NPCDef{{Name: "Skeleton", Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}, Carry: []model.Item{{Index: 419}}},
			{Name: "RemovedFromNPCGener", Tipo: model.TipoMonstro, Score: &model.Score{Level: 100}}},
		npcDefinitionState: &npcDefinitionRuntime{spawned: map[string]bool{"Skeleton": true}}})
	w.dropRates[0] = 100
	now := time.Unix(100, 0)
	end := now.Add(time.Second)
	w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 419, RatePercent: 50, EndsAt: &end}}
	rows := w.dropListData(now).relations
	if len(rows) != 1 || rows[0].monster != "Skeleton" || rows[0].flags != 5 || len(rows[0].fixed) != 1 {
		t.Fatal("active event was not combined")
	}
	rows = w.dropListData(end).relations
	if len(rows) != 1 || rows[0].flags != 1 || len(rows[0].fixed) != 0 {
		t.Fatal("event mutated cached ordinary drops")
	}
	ordinary := w.dropListData(end)
	selection := w.dropListMonsterSelection(ordinary.catalog[wire.DropListMonsters][0].source)
	w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 413, RatePercent: 25, EndsAt: &end}}
	event := w.dropListData(now)
	if len(event.catalog[wire.DropListItems]) != 2 || len(event.catalog[wire.DropListMonsters]) != 1 ||
		w.dropListMonsterSelection(event.catalog[wire.DropListMonsters][0].source) != selection ||
		len(w.dropListData(end).catalog[wire.DropListItems]) != 1 {
		t.Fatal("event-only items must appear and expire without changing the monster selection")
	}
	if dropSearchKey("Poção_MÁGICA") != "pocao magica" {
		t.Fatal("name folding failed")
	}
	if dropSearchKey("  Poção_\t_MÁGICA \r\n") != "pocao magica" {
		t.Fatal("query whitespace normalization differs from the localized client mask")
	}
}

func TestL6EventDropCatalogOrigins(t *testing.T) {
	catalog, vol := fairyDustCatalog(t)
	npcs, err := data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	roles, err := LoadNPCRoles("../../data/content/npc-roles.json")
	if err != nil {
		t.Fatal(err)
	}
	generators, err := data.LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(500, 0)
	for _, channel := range []uint8{1, 2} {
		w := newZoneTestWorld()
		w.npcs, w.items, w.volatiles, w.npcRoles, w.channel = npcs, catalog.Items, vol, roles, channel
		if _, err := w.prepareNPCDefinitions(generators); err != nil {
			t.Fatal(err)
		}
		for i := range w.dropRates {
			w.dropRates[i] = 1000
		}
		state := w.npcDefinitionState
		excluded := 0
		for _, npc := range npcs {
			if npc.Tipo == model.TipoMonstro && state.spawned[npc.Name] && !state.eventLoot[npc.Name] {
				excluded++
			}
		}
		w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 419, RatePercent: 20, MaxDrops: 1}}
		active := w.dropListData(now)
		ordinary := w.dropListIndex
		seen := map[uint32]bool{}
		for _, row := range active.relations {
			if row.flags&4 == 0 {
				continue
			}
			if seen[row.source] || !state.eventLoot[npcs[row.source-1].Name] {
				t.Fatal("duplicate or ineligible event reward")
			}
			seen[row.source] = true
		}
		for i, npc := range npcs {
			if npc.Tipo == model.TipoMonstro && state.eventLoot[npc.Name] && !seen[uint32(i+1)] {
				t.Fatal("missing", npc.Name)
			}
		}
		for _, index := range []*dropListData{ordinary, active} {
			labels := map[string]bool{}
			for _, row := range index.catalog[wire.DropListMonsters] {
				label := row.label(row.monster)
				if labels[label] || len(label) > 47 {
					t.Fatal("ambiguous label", label)
				}
				labels[label] = true
			}
		}
		w.globalDrop.reserved = 1
		if w.dropListData(now) != ordinary {
			t.Fatal("reserved")
		}
		w.globalDrop.reserved = 0
		if w.dropListData(now) != active {
			t.Fatal("release")
		}
		old := w.dropListMonsterSelection(1)
		w.rebuildDropListData()
		if old == w.dropListMonsterSelection(1) || !reflect.DeepEqual(ordinary, w.dropListIndex) || !reflect.DeepEqual(active, w.dropListData(now)) {
			t.Fatal("unstable rebuild")
		}
		t.Logf("channel=%d excluded=%d eligible=%d", channel, excluded, len(seen))
		if excluded != 65 {
			t.Errorf("unexpected excluded count %d", excluded)
		}
	}
}

func TestL6DropSourceTies(t *testing.T) {
	rows := []dropListRelation{{monster: "Twin", nameKey: "twin", source: 22, item: 412}, {monster: "Twin", nameKey: "twin", source: 9, item: 412}, {monster: "Only", nameKey: "only", source: 1, item: 412}}
	sortDropRelations(rows)
	data := newDropListData(rows)
	for _, list := range [][]dropListRelation{data.relations, data.catalog[wire.DropListMonsters]} {
		for i, want := range []string{"Only", "Twin #9", "Twin #22"} {
			if list[i].label(list[i].monster) != want || i > 0 && list[i].labelKey != dropSearchKey(want) {
				t.Fatal(want)
			}
		}
	}
}
