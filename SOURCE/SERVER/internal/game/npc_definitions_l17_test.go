package game

import (
	"context"
	"encoding/json"
	"expvar"
	"strconv"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

type l17NPCBootStore struct {
	*craftStore
	store.NPCDefinitionStore
	records []store.NPCDefinitionRecord
}

func (s *l17NPCBootStore) SyncNPCDefinitions(context.Context, uint8, []store.NPCDefinitionSeed) error {
	return nil
}

func (s *l17NPCBootStore) NPCDefinitionChangeCursor(context.Context, uint8) (int64, error) {
	return 10, nil
}

func (s *l17NPCBootStore) LoadNPCDefinitions(context.Context, uint8) ([]store.NPCDefinitionRecord, error) {
	return s.records, nil
}

func l17NPCApplyDelayMicros(t *testing.T, channel uint8) (int64, bool) {
	t.Helper()
	raw := metricNPCDefinitionApplyDelayMicros.Get(strconv.Itoa(int(channel)))
	if raw == nil {
		return 0, false
	}
	v, ok := raw.(*expvar.Int)
	if !ok {
		t.Fatalf("channel %d apply delay is %T, want *expvar.Int", channel, raw)
	}
	return v.Value(), true
}

func TestL17NPCDefinitionBootstrapExcludedFromApplyDelay(t *testing.T) {
	defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}

	// Preserve any prior process-global expvar observations on channels 1 and 2.
	prevCh1, hadCh1 := l17NPCApplyDelayMicros(t, 1)
	prevCh2, hadCh2 := l17NPCApplyDelayMicros(t, 2)
	t.Cleanup(func() {
		if hadCh1 {
			v := new(expvar.Int)
			v.Set(prevCh1)
			metricNPCDefinitionApplyDelayMicros.Set("1", v)
		} else {
			metricNPCDefinitionApplyDelayMicros.Delete("1")
		}
		if hadCh2 {
			v := new(expvar.Int)
			v.Set(prevCh2)
			metricNPCDefinitionApplyDelayMicros.Set("2", v)
		} else {
			metricNPCDefinitionApplyDelayMicros.Delete("2")
		}
	})

	// Seed preceding live observations on both channels.
	seedNow := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	observeNPCDefinitionApply(1, seedNow.Add(-123456*time.Microsecond), seedNow)
	observeNPCDefinitionApply(2, seedNow.Add(-654321*time.Microsecond), seedNow)

	bootDef := data.CloneNPCs(defs)[0]
	bootDef.Vende = []model.Item{{Index: 411}}
	bootRaw, err := json.Marshal(bootDef)
	if err != nil {
		t.Fatal(err)
	}
	oldSnapshotAt := time.Now().Add(-72 * time.Hour)

	worlds := make([]*World, 2)
	for i := range worlds {
		ch := uint8(i + 1)
		w, _, base := handlerTestWorld(t)
		w.npcs = data.CloneNPCs(defs)
		w.items = catalog.Items
		w.channel = ch
		w.store = &l17NPCBootStore{
			craftStore: base,
			records: []store.NPCDefinitionRecord{{
				Channel:    ch,
				Name:       "Aki",
				Version:    2,
				ChangeID:   11,
				Definition: bootRaw,
				UpdatedAt:  oldSnapshotAt,
			}},
		}
		loadTestNPCDefinitions(t, w, []model.NPCGener{{Enabled: true, Leader: "Aki"}})
		if w.npcDefinitionState.versions["Aki"] != 2 {
			t.Fatalf("channel %d bootstrap version = %d, want 2", ch, w.npcDefinitionState.versions["Aki"])
		}
		worlds[i] = w
	}

	// Loading old bootstrap snapshots on both channels must not change preceding live observations.
	if got, ok := l17NPCApplyDelayMicros(t, 1); !ok || got != 123456 {
		t.Fatalf("channel 1 delay after bootstrap = (%d, %t), want (123456, true)", got, ok)
	}
	if got, ok := l17NPCApplyDelayMicros(t, 2); !ok || got != 654321 {
		t.Fatalf("channel 2 delay after bootstrap = (%d, %t), want (654321, true)", got, ok)
	}

	// Rejected live revisions (stale version and invalid definition) must not change delay metrics.
	invalid := data.CloneNPCs(defs)[0]
	invalid.Name = "WrongIdentity"
	invalidRaw, err := json.Marshal(invalid)
	if err != nil {
		t.Fatal(err)
	}
	worlds[0].handleNPCDefinitionEvent(&npcDefinitionEvent{
		poll: true,
		entries: []store.NPCDefinitionRecord{
			{Channel: 1, Name: "Aki", Version: 2, ChangeID: 12, Definition: bootRaw, UpdatedAt: oldSnapshotAt},
			{Channel: 1, Name: "Aki", Version: 3, ChangeID: 13, Definition: invalidRaw, UpdatedAt: oldSnapshotAt},
		},
	})
	if got, ok := l17NPCApplyDelayMicros(t, 1); !ok || got != 123456 {
		t.Fatalf("channel 1 delay changed after rejected live revisions = (%d, %t), want (123456, true)", got, ok)
	}

	// Apply a fresh accepted live revision on channel 1 and verify measured delay.
	liveDef := data.CloneNPCs(defs)[0]
	liveDef.Vende = []model.Item{{Index: 412}}
	liveRaw, err := json.Marshal(liveDef)
	if err != nil {
		t.Fatal(err)
	}
	freshUpdatedAt := time.Now().Add(-250 * time.Millisecond)
	worlds[0].handleNPCDefinitionEvent(&npcDefinitionEvent{
		poll: true,
		entries: []store.NPCDefinitionRecord{{
			Channel:    1,
			Name:       "Aki",
			Version:    3,
			ChangeID:   14,
			Definition: liveRaw,
			UpdatedAt:  freshUpdatedAt,
		}},
	})
	if worlds[0].npcDefinitionState.versions["Aki"] != 3 {
		t.Fatalf("channel 1 live version = %d, want 3", worlds[0].npcDefinitionState.versions["Aki"])
	}
	gotCh1, ok := l17NPCApplyDelayMicros(t, 1)
	if !ok || gotCh1 < 200_000 || gotCh1 > 10_000_000 {
		t.Fatalf("channel 1 live apply delay = (%d, %t), want measured delay near 250ms", gotCh1, ok)
	}
	if gotCh2, ok := l17NPCApplyDelayMicros(t, 2); !ok || gotCh2 != 654321 {
		t.Fatalf("channel 2 delay changed on channel 1 apply = (%d, %t), want (654321, true)", gotCh2, ok)
	}

	// Apply an accepted live revision with future timestamp (clock skew) on channel 2 and verify zero clamp.
	worlds[1].handleNPCDefinitionEvent(&npcDefinitionEvent{
		poll: true,
		entries: []store.NPCDefinitionRecord{{
			Channel:    2,
			Name:       "Aki",
			Version:    3,
			ChangeID:   15,
			Definition: liveRaw,
			UpdatedAt:  time.Now().Add(time.Minute),
		}},
	})
	if worlds[1].npcDefinitionState.versions["Aki"] != 3 {
		t.Fatalf("channel 2 live version = %d, want 3", worlds[1].npcDefinitionState.versions["Aki"])
	}
	if gotCh2, ok := l17NPCApplyDelayMicros(t, 2); !ok || gotCh2 != 0 {
		t.Fatalf("channel 2 clock-skew delay = (%d, %t), want (0, true)", gotCh2, ok)
	}

	// Zero UpdatedAt leaves the existing channel observation untouched.
	observeNPCDefinitionApply(1, time.Time{}, time.Now())
	if afterZero, ok := l17NPCApplyDelayMicros(t, 1); !ok || afterZero != gotCh1 {
		t.Fatalf("zero UpdatedAt mutated channel 1 delay: got (%d, %t), want (%d, true)", afterZero, ok, gotCh1)
	}
}
