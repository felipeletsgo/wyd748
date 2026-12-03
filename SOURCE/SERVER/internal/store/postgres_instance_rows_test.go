package store

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

// W8 instance rows. Tests use channel 250 or a rolled-back transaction, so
// concurrent packages writing channel 1 on the shared test database are safe.
const instanceRowsTestChannel byte = 250

func instanceRowsStore(t *testing.T) (*PostgresStore, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := NewPostgresStore(ctx, PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		_, _ = conn.Exec(ctx, `DELETE FROM instance_runtime_state WHERE channel=$1`, int16(instanceRowsTestChannel))
		_, _ = conn.Exec(ctx, `DELETE FROM instance_channel_state WHERE channel=$1`, int16(instanceRowsTestChannel))
	}
	cleanup()
	t.Cleanup(func() { cleanup(); _ = conn.Close(ctx) })
	return st, conn
}

func instanceRowsSnapshot(runtimes ...model.InstanceRuntimeState) *model.InstanceStateSnapshot {
	return &model.InstanceStateSnapshot{Version: model.InstanceStateVersion,
		Channels: map[byte]*model.InstanceStateSnapshot{instanceRowsTestChannel: {
			Version: model.InstanceStateVersion, Instances: runtimes,
			NightmarePartyRuns: map[string]int{"window": 2}, GambleJackpot: 7,
		}}}
}

func instanceRowsRuntime(id string, stage int) model.InstanceRuntimeState {
	return model.InstanceRuntimeState{RuntimeID: id, ConfigID: "nightmare_normal", State: "combat",
		CurrentStage: stage, MemberCharacterUIDs: []string{"uid-" + id}, LeaderCharacterUID: "uid-" + id,
		HardDeadline: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}
}

func TestValidInstanceRuntimeIDBoundaries(t *testing.T) {
	for _, test := range []struct {
		name string
		id   string
		want bool
	}{
		{name: "empty", id: "", want: false},
		{name: "trimmed whitespace", id: " run-1", want: false},
		{name: "trailing whitespace", id: "run-1\t", want: false},
		{name: "maximum byte length", id: strings.Repeat("x", 160), want: true},
		{name: "too long", id: strings.Repeat("x", 161), want: false},
		{name: "UTF-8 identifier", id: "雪", want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := validInstanceRuntimeID(test.id); got != test.want {
				t.Fatalf("validInstanceRuntimeID(%q)=%t, want %t", test.id, got, test.want)
			}
		})
	}
}

func channelRows(t *testing.T, st *PostgresStore) *model.InstanceStateSnapshot {
	t.Helper()
	state, err := st.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	return state.Channels[instanceRowsTestChannel]
}

func TestInstanceRowsKeyedWriteTouchesOnlyDeclaredRows(t *testing.T) {
	st, _ := instanceRowsStore(t)
	a, b := InstanceParticipant{instanceRowsTestChannel, "run-a"}, InstanceParticipant{instanceRowsTestChannel, "run-b"}
	globals := InstanceParticipant{Channel: instanceRowsTestChannel}
	if err := st.SaveCriticalInstanceRows(instanceRowsSnapshot(instanceRowsRuntime("run-a", 1), instanceRowsRuntime("run-b", 1)),
		[]InstanceParticipant{a, b, globals}); err != nil {
		t.Fatal(err)
	}
	// A stale snapshot of run-b travels with a write that declares only run-a.
	if err := st.SaveCriticalInstanceRows(instanceRowsSnapshot(instanceRowsRuntime("run-a", 2), instanceRowsRuntime("run-b", 9)),
		[]InstanceParticipant{a}); err != nil {
		t.Fatal(err)
	}
	got := channelRows(t, st)
	if got == nil || len(got.Instances) != 2 || got.Instances[0].CurrentStage != 2 || got.Instances[1].CurrentStage != 1 ||
		got.NightmarePartyRuns["window"] != 2 || got.GambleJackpot != 7 {
		t.Fatalf("keyed write changed an undeclared row: %+v", got)
	}
	// Declaring a runtime that the snapshot no longer holds removes its row.
	if err := st.SaveCriticalInstanceRows(instanceRowsSnapshot(instanceRowsRuntime("run-a", 2)), []InstanceParticipant{b}); err != nil {
		t.Fatal(err)
	}
	if got := channelRows(t, st); len(got.Instances) != 1 || got.Instances[0].RuntimeID != "run-a" {
		t.Fatalf("declared removal kept the row: %+v", got)
	}
}

func TestInstanceRowsConcurrentWritesOfDifferentRuntimes(t *testing.T) {
	st, _ := instanceRowsStore(t)
	const runtimes = 8
	var wg sync.WaitGroup
	errs := make(chan error, runtimes*5)
	for i := range runtimes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := string(rune('a'+i)) + "-run"
			for stage := 1; stage <= 5; stage++ {
				errs <- st.SaveCriticalInstanceRows(instanceRowsSnapshot(instanceRowsRuntime(id, stage)),
					[]InstanceParticipant{{instanceRowsTestChannel, id}})
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent participant write failed: %v", err)
		}
	}
	got := channelRows(t, st)
	if got == nil || len(got.Instances) != runtimes {
		t.Fatalf("rows after concurrent writes: %+v", got)
	}
	for _, runtime := range got.Instances {
		if runtime.CurrentStage != 5 {
			t.Fatalf("runtime %s ended at stage %d", runtime.RuntimeID, runtime.CurrentStage)
		}
	}
}
