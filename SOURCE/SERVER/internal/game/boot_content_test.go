package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/staffcontent"
	"wydgo/internal/store"
)

func TestBootContentChannelOverrides(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	gen := []model.NPCGener{{Enabled: true, Leader: "Aki", Follower: "Aki"}}
	build := func(defs []model.NPCDef) *staffcontent.Index {
		return staffcontent.Build(defs, gen, catalog, model.QuestFile{}, model.QuestZoneFile{}, [model.MaxCarry]int{}, 100, nil, time.Unix(123, 0))
	}
	var ix *staffcontent.Index
	for _, channel := range []byte{1, 2} {
		w, _, base := handlerTestWorld(t)
		defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
		if err != nil {
			t.Fatal(err)
		}
		w.npcs, w.items, w.channel = defs, catalog.Items, channel
		if ix == nil {
			ix = build(defs)
		}
		changed := defs[0]
		changed.Vende = slices.Clone(changed.Vende)
		if channel == 2 {
			changed.Vende[0], changed.Vende[1] = changed.Vende[1], changed.Vende[0]
		}
		raw, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		w.store = &npcBootTestStore{craftStore: base, record: store.NPCDefinitionRecord{Channel: channel, Name: "Aki", Version: 2, ChangeID: 4, Definition: raw}}
		loadTestNPCDefinitions(t, w, gen)
		id, live, spawn := w.BootNPCSources()
		ix.AttachBootChannel(id, live, spawn, build(live))
	}
	mob, _ := ix.Mob("Aki")
	n := len(mob.Sells)
	if n < 2 || len(mob.Boot) != 2*n || mob.Sells[0].ItemID == mob.Sells[1].ItemID || mob.Boot[n].ItemID != mob.Sells[1].ItemID || mob.Boot[0].ItemID != mob.Sells[0].ItemID || mob.Boot[n].Channel != 2 {
		t.Fatalf("channel stock %d rows %d", n, len(mob.Boot))
	}
}

func TestBootContentEventDropInventory(t *testing.T) {
	w, _ := detailCatalog(t, 1)
	catalog := model.Catalog{Items: w.items}
	gen, err := data.LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	w.npcRoles, err = LoadNPCRoles("../../data/content/npc-roles.json")
	if err != nil {
		t.Fatal(err)
	}
	w.questFile, err = data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	zones, err := data.LoadQuestZones("../../data/content/quest_zones.json")
	if err != nil {
		t.Fatal(err)
	}
	w.dropRates, err = data.LoadDropRates("../../data/content/droprate.json")
	if err != nil {
		t.Fatal(err)
	}
	WithQuestZones(zones)(w)
	WithUxmal(w.volatiles.Instances["uxmal"])(w)
	if cfg := model.DefaultColosseumConfig(); cfg.Enabled {
		groups, err := data.LoadColosseum("../../data/spawns/instances")
		if err != nil {
			t.Fatal(err)
		}
		WithColosseum(cfg, groups)(w)
	}
	if _, err = w.prepareNPCDefinitions(gen); err != nil {
		t.Fatal(err)
	}
	id, defs, spawn := w.BootNPCSources()
	ix := staffcontent.Build(defs, gen, catalog, model.QuestFile{}, model.QuestZoneFile{}, w.dropRates, 100, w.ReservedGenerators(), time.Now())
	ix.AttachBootChannel(id, defs, spawn, ix)
	var ids []int
	for key := range w.items {
		item, ok := ix.Item(key)
		if !ok || len(item.DroppedBy) == 0 {
			continue
		}
		found := false
		for _, r := range item.Boot {
			if r.Kind != "drop" {
				continue
			}
			if spawn[r.NPC] != (r.Source == "referenced") {
				t.Fatal(r)
			}
			found = found || spawn[r.NPC]
		}
		if !found {
			ids = append(ids, int(key))
		}
	}
	slices.Sort(ids)
	if len(ids) == 0 {
		t.Fatal("missing reference classification")
	}
	t.Logf("items without spawn references %d %v", len(ids), ids)
}
