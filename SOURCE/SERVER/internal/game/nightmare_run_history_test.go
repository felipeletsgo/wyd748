package game

import (
	"context"
	"encoding/json"
	"maps"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestNightmareRunHistoryPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, dsn := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE instance_channel_state (LIKE public.instance_channel_state INCLUDING ALL);
		CREATE TABLE instance_runtime_state (LIKE public.instance_runtime_state INCLUDING ALL);`)
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	queue := newCriticalTestQueue(t, pg, 1, 4)
	start := time.Date(2026, time.November, 30, 10, 59, 0, 0, time.FixedZone("game", -3*3600))
	clock := newFakeClock(start.Add(2 * time.Minute))
	cfg := model.VolatileInstance{
		ID: "normal-party", SharedGroup: "nightmare:normal", Mode: "shared_timed_zone",
		NightmareTier: "normal", PartyRunLimit: 3,
		Schedule: []model.VolatileInstanceWindow{{StartMinute: 59, DurationSeconds: 240}},
	}
	short := cfg
	short.ID = "normal-short"
	short.Schedule = []model.VolatileInstanceWindow{{StartMinute: 59, DurationSeconds: 120}}
	// This untimed key looks exactly like an old occurrence of the same group.
	untimed := nightmarePartyRunKey(&cfg, start.Add(-2*time.Hour))
	legacy := model.VolatileInstance{ID: untimed, PartyRunLimit: 3}
	catalog := model.VolatileCatalog{InstanceConfigs: map[string]model.VolatileInstance{
		cfg.ID: cfg, short.ID: short, legacy.ID: legacy,
	}}
	active := nightmarePartyRunKey(&cfg, clock.Now())
	permanent := map[string]int{
		untimed: 2, "nightmare:normal": 1,
		"removed-tier:" + start.Add(-time.Hour).Format(time.RFC3339):                 2,
		"nightmare:normal:" + start.Add(-time.Hour-time.Minute).Format(time.RFC3339): 1,
		"nightmare:normal:invalid-time":                                              1,
	}
	seed := maps.Clone(permanent)
	for hour := 168; hour >= 0; hour-- {
		key := nightmarePartyRunKey(&cfg, start.Add(-time.Duration(hour)*time.Hour))
		if key != untimed {
			seed[key] = cfg.PartyRunLimit
		}
	}
	neighbor := map[string]int{active: 2}
	initial := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion,
		NightmarePartyRuns: seed, GamblePool: 25,
		Channels: map[byte]*model.InstanceStateSnapshot{2: {Version: model.InstanceStateVersion, NightmarePartyRuns: neighbor}}}
	if err := pg.SaveInstanceState(initial); err != nil {
		t.Fatal(err)
	}
	restore := func() *World {
		t.Helper()
		w := &World{store: pg, clock: clock, volatiles: catalog, channel: 1,
			nightmarePartyRuns: make(map[string]int), criticalWrites: newCriticalPersistenceOwner(queue)}
		if err := w.restoreInstanceState(); err != nil {
			t.Fatal(err)
		}
		return w
	}
	measure := func(label string, counts map[string]int) {
		t.Helper()
		payload, err := json.Marshal(counts)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d counters, %d JSON bytes", label, len(counts), len(payload))
	}
	flush := func(w *World) {
		t.Helper()
		// Reach the periodic flush with no connected players.
		w.autoSaveBucket = uint8(accountAutoSaveBuckets - 1)
		w.autoSaveAccounts(clock.Now())
		if len(queue.pending) > 0 {
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
		}
		if w.shutdownErr != nil || w.instanceStateDirtyAny() {
			t.Fatalf("instance flush did not settle: %v", w.shutdownErr)
		}
	}
	w := restore()
	measure("initial PostgreSQL reload", w.nightmarePartyRuns)
	kept := maps.Clone(permanent)
	kept[active] = cfg.PartyRunLimit
	flush(w)
	w = restore()
	measure("PostgreSQL reload after idle-channel flush", w.nightmarePartyRuns)
	if !maps.Equal(w.nightmarePartyRuns, kept) || w.gamblePool != 25 {
		t.Fatalf("reloaded %d counters, want %d with unchanged Gamble state", len(w.nightmarePartyRuns), len(kept))
	}
	if key, allowed := w.nightmarePartyRunAllowed(&cfg, "party", clock.Now()); key != active || allowed {
		t.Fatalf("active admission across the hour: key=%q allowed=%t", key, allowed)
	}
	clock.current = start.Add(18 * time.Minute)
	flush(w)
	if w.nightmarePartyRuns[active] != cfg.PartyRunLimit {
		t.Fatal("a shorter schedule removed the counter during the recovery window")
	}
	clock.current = start.Add(19 * time.Minute)
	flush(w)
	if !maps.Equal(restore().nightmarePartyRuns, permanent) {
		t.Fatal("the expired recovery counter survived reload")
	}
	for range 48 {
		start = start.Add(time.Hour)
		clock.current = start
		key, allowed := w.nightmarePartyRunAllowed(&cfg, "party", clock.Now())
		if key == "" || !allowed {
			t.Fatalf("new occurrence rejected: key=%q", key)
		}
		w.recordNightmarePartyRun(key)
		flush(w)
		if len(w.nightmarePartyRuns) != len(kept) {
			t.Fatalf("history grew to %d counters during repeated admissions", len(w.nightmarePartyRuns))
		}
	}
	state, err := pg.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	measure("PostgreSQL after 48 further hourly occurrences", state.NightmarePartyRuns)
	if !maps.Equal(state.NightmarePartyRuns, w.nightmarePartyRuns) ||
		!maps.Equal(state.Channels[2].NightmarePartyRuns, neighbor) {
		t.Fatal("persisted history differs from the channel owner or changed its neighbor")
	}
}

func TestNightmareRunHistoryWaitsForGlobalsAndRetriesFullQueue(t *testing.T) {
	base := &criticalTestStore{entered: make(chan criticalWrite, 3)}
	backend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
	queue := newCriticalTestQueue(t, backend, 1, 1)
	start := time.Date(2026, time.November, 30, 10, 0, 0, 0, time.UTC)
	clock := newFakeClock(start.Add(time.Hour))
	cfg := model.VolatileInstance{ID: "nightmare", Mode: "shared_timed_zone", NightmareTier: "normal", PartyRunLimit: 3,
		Schedule: []model.VolatileInstanceWindow{{StartMinute: 0, DurationSeconds: 240}}}
	key := nightmarePartyRunKey(&cfg, start)
	w := &World{clock: clock, volatiles: model.VolatileCatalog{InstanceConfigs: map[string]model.VolatileInstance{cfg.ID: cfg}},
		nightmarePartyRuns: map[string]int{key: 1}, criticalWrites: newCriticalPersistenceOwner(queue)}
	participant := store.InstanceParticipant{Channel: 1}
	submit := func(write criticalWrite) {
		t.Helper()
		if _, err := w.criticalWrites.submit(write, func(result criticalPersistenceResult) error { return result.err }); err != nil {
			t.Fatal(err)
		}
	}
	flush := func() {
		w.autoSaveBucket = uint8(accountAutoSaveBuckets - 1)
		w.autoSaveAccounts(clock.Now())
	}
	settle := func() {
		w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	}
	submit(criticalWrite{instances: w.instanceStateSnapshot(), instanceKeys: []store.InstanceParticipant{participant}})
	flush()
	if !w.criticalInstanceRuntimeReserved("") || w.nightmarePartyRuns[key] != 1 || w.instanceStateDirtyAny() {
		t.Fatal("pruning modified the reserved globals before acknowledgement")
	}
	settle()
	submit(criticalWrite{accounts: []*model.Account{{Name: "occupies-only-slot"}}})
	flush()
	if len(w.nightmarePartyRuns) != 0 || w.instanceDirtyRuntimes[""] == 0 || w.criticalInstanceRuntimeReserved("") {
		t.Fatal("queue rejection lost or submitted the dirty globals")
	}
	settle()
	flush()
	if !w.criticalInstanceRuntimeReserved("") {
		t.Fatal("available queue did not retry the dirty globals")
	}
	settle()
	awaitCriticalWrite(t, backend.entered)
	awaitCriticalWrite(t, backend.entered)
	write := awaitCriticalWrite(t, backend.entered)
	if len(write.instanceKeys) != 1 || write.instanceKeys[0] != participant ||
		len(write.instances.NightmarePartyRuns) != 0 || w.instanceStateDirtyAny() || w.shutdownErr != nil {
		t.Fatal("retry did not acknowledge exactly the pruned channel globals")
	}
}

func TestNightmareRunHistoryKeepsRepeatedClockWindow(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.November, 1, 5, 0, 0, 0, time.UTC).In(zone)
	cfg := model.VolatileInstance{ID: "nightmare", PartyRunLimit: 3,
		Schedule: []model.VolatileInstanceWindow{{StartMinute: 0, DurationSeconds: 240}}}
	if first, second := nightmarePartyRunKey(&cfg, start), nightmarePartyRunKey(&cfg, start.Add(time.Hour)); first != second {
		t.Fatalf("fixture must reproduce the reused local-clock key: first=%q second=%q", first, second)
	}
	if nightmareRunExpired(start, start.Add(time.Hour+18*time.Minute), 240) ||
		!nightmareRunExpired(start, start.Add(time.Hour+19*time.Minute), 240) {
		t.Fatal("expiry did not cover the recovery window of the repeated occurrence")
	}
}
