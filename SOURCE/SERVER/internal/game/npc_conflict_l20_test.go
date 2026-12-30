package game

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestL20ConflictActorVersions(t *testing.T) {
	for _, primary := range []uint8{1, 2} {
		first, second, backend, next := npcEditorFixture(t)
		next.Gold++
		change, _ := json.Marshal(next)
		cmd := control.NPCDefinitionCommand{Version: 1, Channel: 1, ExpectedVersion: 1, Name: "Aki", Reason: "Edit both shops", Definition: change,
			Targets: []control.NPCDefinitionTarget{{Channel: 2, ExpectedVersion: 4}, {Channel: 1, ExpectedVersion: 1}}}

		cmd.Channel = primary
		if primary == 2 {
			cmd.ExpectedVersion = 4
		}
		// Both rows advanced after the read. Only the second actor has caught up.
		for id, row := range backend.entries {
			row.Version++
			backend.entries[id] = row
		}
		second.npcDefinitionState.versions["Aki"] = 5
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stop := make(chan struct{})
		stopped := make(chan struct{}, 2)
		for _, w := range []*World{first, second} {
			go func() { defer func() { stopped <- struct{}{} }(); runStaffQueue(w, stop); settleWrites(w) }()
		}

		result, err := first.SaveNPCDefinition(ctx, "editor", cmd, func() bool { return true })
		close(stop)
		<-stopped
		<-stopped
		if err != nil || result.Code != "stale_version" || len(result.NPCs) != 2 || result.NPC.Channel != primary || backend.saves != 1 {
			t.Fatalf("primary %d conflict %s err %v", primary, result.Code, err)
		}
		for _, v := range append(result.NPCs, result.NPC) {
			if v.ApplicationUnknown || v.AppliedVersion != map[uint8]uint32{1: 1, 2: 5}[v.Channel] || v.Version != backend.entries[v.Channel].Version || backend.entries[v.Channel].Overridden {
				t.Fatalf("channel %d reported %d/%d", v.Channel, v.AppliedVersion, v.Version)
			}
		}
		second.staffOps.pending.Store(maxStaffInFlight)
		if versions, err := first.npcActorVersions(ctx, 2, second); err == nil || versions != nil {
			t.Fatal("busy actor returned a measurement")
		}
	}
}

func TestL20StockRejectionBeforeWrite(t *testing.T) {
	first, _, backend, next := npcEditorFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); runStaffQueue(first, stop); settleWrites(first) }()
	defer func() { close(stop); <-done }()
	for _, slot := range []int{1, 3, 64} {
		next.Vende = make([]model.Item, slot)
		next.Vende[slot-1].Index = 65000
		raw, err := json.Marshal(next)
		if err != nil {
			t.Fatal(err)
		}
		cmd := control.NPCDefinitionCommand{Version: 1, Channel: 1, ExpectedVersion: 1, Name: "Aki", Reason: "Check stock", Definition: raw, Targets: []control.NPCDefinitionTarget{{Channel: 1, ExpectedVersion: 1}, {Channel: 2, ExpectedVersion: 4}}}
		result, err := first.SaveNPCDefinition(ctx, "editor", cmd, func() bool { return true })
		if err != nil || result.Code != "invalid_definition" || result.InvalidStockSlot != slot || result.InvalidSlot != 0 || backend.saves != 0 {
			t.Fatalf("slot %d got %+v %v", slot, result, err)
		}
	}
}

func npcEditorFixture(t *testing.T) (*World, *World, *npcBatchTestStore, model.NPCDef) {
	t.Helper()
	first, _, base := handlerTestWorld(t)
	second, _, _ := handlerTestWorld(t)
	defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(defs[0])
	backend := &npcBatchTestStore{craftStore: base, entries: map[uint8]store.NPCDefinitionRecord{}}
	cluster := &ChannelCluster{store: backend, worlds: []*World{first, second}}
	for i, w := range cluster.worlds {
		channel, version := uint8(i+1), uint32(1+i*3)
		w.store, w.cluster, w.channel, w.items = backend, cluster, channel, catalog.Items
		w.npcs, w.commands = data.CloneNPCs(defs), make(chan command, 8)
		w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{"Aki": raw}, active: map[string]bool{"Aki": true}, versions: map[string]uint32{"Aki": version}}
		backend.entries[channel] = store.NPCDefinitionRecord{Channel: channel, Name: "Aki", Version: version, Active: true, Definition: raw, Source: raw}
	}
	next := data.CloneNPCs(defs)[0]

	return first, second, backend, next
}

func TestL20NPCReasonContract(t *testing.T) {
	cmd := control.NPCDefinitionCommand{Version: 1, Channel: 2, ExpectedVersion: 4, Name: "Aki"}
	for _, restore := range []bool{false, true} {
		cmd.RestoreSource = restore
		cmd.Definition = nil
		if !restore {
			cmd.Definition = json.RawMessage("{}")
		}
		for input, valid := range map[string]bool{"😀é": false, "ok\u0080x": false, strings.Repeat("😀", 201): false, "\u0085 \u0085": false, "á😀é": true, "\u0085" + strings.Repeat("😀", 200) + "\u3000": true} {
			cmd.Reason = strings.TrimSpace(input)
			if (cmd.Validate() == nil) != valid {
				t.Errorf("restore %t, reason %q", restore, input)
			}
		}
	}
}

type npcBusySnapshotStore struct {
	*npcBatchTestStore
	target *World
}

func (s *npcBusySnapshotStore) LoadNPCDefinition(ctx context.Context, ch uint8, name string) (store.NPCDefinitionRecord, error) {
	if ch == s.target.channel {
		s.target.staffOps.pending.Store(maxStaffInFlight)
	}
	return s.npcBatchTestStore.LoadNPCDefinition(ctx, ch, name)
}

func TestL20ConflictWithoutObservation(t *testing.T) {
	first, second, backend, _ := npcEditorFixture(t)
	busy := &npcBusySnapshotStore{backend, second}
	first.store, second.store = busy, busy
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stop, done := make(chan struct{}), make(chan struct{}, 2)
	for _, w := range []*World{first, second} {
		go func() { runStaffQueue(w, stop); settleWrites(w); done <- struct{}{} }()
	}
	defer func() { close(stop); <-done; <-done }()
	cmd := control.NPCDefinitionCommand{Version: 1, Channel: 2, ExpectedVersion: 3, Name: "Aki", Reason: "Restore shop", RestoreSource: true, Targets: []control.NPCDefinitionTarget{{Channel: 2, ExpectedVersion: 3}, {Channel: 1, ExpectedVersion: 1}}}
	r, err := first.SaveNPCDefinition(ctx, "editor", cmd, func() bool { return true })
	if err != nil || r.Code != "stale_version" || !r.NPC.ApplicationUnknown || r.NPC.Version != 4 || len(r.NPCs) != 2 || r.NPCs[1].ApplicationUnknown || r.NPCs[1].AppliedVersion != 1 {
		t.Fatalf("conflict %s, snapshot missing %t, err %v", r.Code, r.NPC.ApplicationUnknown, err)
	}
}
