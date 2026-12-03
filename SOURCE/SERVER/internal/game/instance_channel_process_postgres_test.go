package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

const channelProcessWater = "water-in009"
const channelProcessRetired = "water-in009-retired"

func TestStandaloneInstanceChannelRestartPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	conn, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE accounts (LIKE public.accounts INCLUDING ALL);
		CREATE TABLE character_names (LIKE public.character_names INCLUDING ALL);
		CREATE TABLE characters (LIKE public.characters INCLUDING ALL);
		CREATE TABLE character_states (LIKE public.character_states INCLUDING ALL);
		CREATE TABLE item_instances (LIKE public.item_instances INCLUDING ALL);
		CREATE TABLE instance_channel_state (LIKE public.instance_channel_state INCLUDING ALL);
		CREATE TABLE instance_runtime_state (LIKE public.instance_runtime_state INCLUDING ALL);`)
	var version string
	if err := conn.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("PostgreSQL %s, disposable schema", version)

	start := func(channel byte) *npcTestProcess {
		return startAuditChannelProcess(t, ctx, channel, "TestStandaloneInstanceChannelWorker",
			"WYD_IN009_DB="+database, fmt.Sprintf("WYD_IN009_CHANNEL=%d", channel))
	}
	call := func(p *npcTestProcess, action string) model.InstanceStateSnapshot {
		t.Helper()
		var state model.InstanceStateSnapshot
		if err := p.exchange(action, &state); err != nil {
			t.Fatalf("PID %d, %s: %v", p.cmd.Process.Pid, action, err)
		}
		return state
	}
	assertRows := func(one, two int, retiredTwo bool) {
		t.Helper()
		for channel, want := range []int{one, two} {
			var stage int
			err := conn.QueryRow(ctx, `SELECT (payload->>'currentStage')::int
				FROM instance_runtime_state WHERE channel=$1 AND runtime_id=$2`,
				int16(channel+1), channelProcessWater).Scan(&stage)
			if err != nil || stage != want {
				t.Fatalf("channel %d stage=%d, want %d: %v", channel+1, stage, want, err)
			}
		}
		var retired int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM instance_runtime_state WHERE runtime_id=$1",
			channelProcessRetired).Scan(&retired); err != nil || (retired == 2) != retiredTwo || retired == 0 {
			t.Fatalf("retired rows=%d, want both=%t: %v", retired, retiredTwo, err)
		}
	}
	assertRestore := func(p *npcTestProcess, channel byte, stage, runs int, retired bool) {
		t.Helper()
		state := call(p, "inspect")
		want := []string{channelProcessWater, fmt.Sprintf("water-in009-owner-%d", channel)}
		if retired {
			want = append(want, channelProcessRetired)
		}
		var ids []string
		for _, room := range state.Instances {
			ids = append(ids, room.RuntimeID)
			if room.LeaderCharacterUID != in009OwnerUID(channel) {
				t.Fatalf("channel %d restored another owner in %q: %q", channel, room.RuntimeID, room.LeaderCharacterUID)
			}
			if room.RuntimeID == channelProcessWater && room.CurrentStage != stage {
				t.Fatalf("channel %d restored stage %d, want %d", channel, room.CurrentStage, stage)
			}
		}
		if !slices.Equal(ids, want) || state.NightmarePartyRuns["in009-window"] != runs {
			t.Fatalf("channel %d restored runtimes %v, want %v, globals=%v", channel, ids, want, state.NightmarePartyRuns)
		}
		t.Logf("channel %d PID %d restored stage %d, its owner, %d runtimes and counter %d",
			channel, p.cmd.Process.Pid, stage, len(ids), runs)
	}
	stop := func(p *npcTestProcess, action string) {
		t.Helper()
		call(p, action)
		p.stop()
		if p.cmd.ProcessState == nil || !p.cmd.ProcessState.Success() {
			t.Fatalf("channel process shutdown: %v", p.cmd.ProcessState)
		}
	}

	one, two := start(1), start(2)
	t.Logf("initial channel PIDs %d and %d", one.cmd.Process.Pid, two.cmd.Process.Pid)
	call(one, "seed")
	call(two, "seed")
	assertRows(10, 20, true)
	// Submit keyed writes to both workers before waiting for either reply.
	for _, p := range []*npcTestProcess{one, two} {
		if err := p.in.Encode("keyed"); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []*npcTestProcess{one, two} {
		var state model.InstanceStateSnapshot
		if err := p.out.Decode(&state); err != nil {
			t.Fatal(err)
		}
	}
	call(two, "reject-peer")
	call(two, "whole")
	assertRows(11, 21, false)
	stop(two, "shutdown-keyed")
	assertRows(11, 22, false)
	two = start(2)
	assertRestore(two, 2, 22, 12, false)
	stop(one, "shutdown-whole")
	assertRows(12, 22, false)
	one = start(1)
	assertRestore(one, 1, 12, 11, true)
	assertRestore(two, 2, 22, 12, false)
	stop(one, "shutdown")
	stop(two, "shutdown")
}

func in009OwnerUID(channel byte) string {
	return fmt.Sprintf("f144c454ab354e7f8431e5df656a342%d", channel)
}

func TestStandaloneInstanceChannelWorker(t *testing.T) {
	value := os.Getenv("WYD_IN009_CHANNEL")
	if value == "" {
		return
	}
	// Reserve stdout for the parent process protocol.
	out := json.NewEncoder(os.Stdout)
	fail := func(message any) {
		t.Helper()
		fmt.Fprintln(os.Stderr, message)
		t.Fatal(message)
	}
	id, err := strconv.ParseUint(value, 10, 8)
	if err != nil || id < 1 || id > 2 {
		fail("invalid instance fixture channel")
	}
	channel := byte(id)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{
		URL: os.Getenv("WYD_IN009_DB"), MaxConns: 4, InstanceChannel: channel,
	})
	if err != nil {
		fail(err)
	}
	defer pg.Close()
	cfg := model.VolatileInstance{ID: channelProcessWater, Mode: "private_chain"}
	w := newZoneTestWorld()
	w.store, w.channel = pg, channel
	w.itemInstances = make(map[string]*ItemInstance)
	w.nightmarePartyRuns = make(map[string]int)
	w.volatiles.InstanceConfigs = map[string]model.VolatileInstance{cfg.ID: cfg}
	WithCriticalPersistence(1, 4)(w)
	if err := w.restoreInstanceState(); err != nil {
		fail(err)
	}
	if err := w.startCriticalPersistence(); err != nil {
		fail(err)
	}
	defer w.criticalWrites.queue.closeAdmission()
	drain := func() {
		t.Helper()
		result := awaitCriticalResult(t, w.criticalWrites.queue)
		w.applyCriticalCompletion(result)
		if result.err != nil || len(w.criticalWrites.queue.pending) != 0 {
			fail(fmt.Errorf("instance write did not settle: %v", result.err))
		}
	}
	account := newShutdownAccount(fmt.Sprintf("in009ch%d", channel))
	account.PasswordHash = "fixture"
	account.Chars[0].UID = in009OwnerUID(channel)
	in := json.NewDecoder(os.Stdin)
	if err := out.Encode(os.Getpid()); err != nil {
		fail(err)
	}
	for {
		var action string
		if err := in.Decode(&action); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			fail(err)
		}
		switch action {
		case "seed":
			if err := pg.CreateAccount(account); err != nil {
				fail(fmt.Errorf("seed account: %w", err))
			}
			for _, runtime := range []string{w.nextItemInstanceRuntimeID(&cfg),
				fmt.Sprintf("water-in009-owner-%d", channel), channelProcessRetired} {
				w.itemInstances[runtime] = &ItemInstance{RuntimeID: runtime, Config: cfg,
					CurrentStage: int(channel) * 10, State: "exit_grace",
					ExitAt: w.now().Add(time.Hour), MemberCharacterUIDs: []string{account.Chars[0].UID},
					LeaderCharacterUID: account.Chars[0].UID}
			}
			w.nightmarePartyRuns["in009-window"] = int(channel)
			account.Chars[0].Gold = 25
			if _, err := w.criticalWrites.submit(criticalWrite{instances: w.instanceStateSnapshot(),
				accounts: []*model.Account{account}, character: &criticalCharacterState{uid: account.Chars[0].UID}},
				func(result criticalPersistenceResult) error { return result.err }); err != nil {
				fail(fmt.Errorf("submit seeded state: %w", err))
			}
			drain()
		case "keyed":
			w.itemInstances[channelProcessWater].CurrentStage++
			w.markInstanceRuntimeDirty(channelProcessWater)
			w.queueInstanceState()
			drain()
		case "reject-peer":
			account.Chars[0].Gold = 99
			peer := store.InstanceParticipant{Channel: 3 - channel, RuntimeID: channelProcessWater}
			err := pg.SaveCriticalInstanceRows(w.persistedChannelInstances(w.instanceStateSnapshot()),
				[]store.InstanceParticipant{peer}, account)
			if err == nil {
				fail("cross-channel write succeeded")
			}
			saved, err := pg.LoadAccount(account.Name)
			if err != nil || saved == nil || saved.Chars[0].Gold != 25 {
				fail(fmt.Errorf("rejected write changed the account: %v", err))
			}
		case "whole":
			delete(w.itemInstances, channelProcessRetired)
			w.nightmarePartyRuns["in009-window"] += 10
			w.markInstanceStateDirty()
			w.queueInstanceState()
			drain()
		case "shutdown", "shutdown-keyed", "shutdown-whole":
			if action == "shutdown-keyed" {
				w.itemInstances[channelProcessWater].CurrentStage++
				w.markInstanceRuntimeDirty(channelProcessWater)
			}
			if action == "shutdown-whole" {
				w.itemInstances[channelProcessWater].CurrentStage++
				w.nightmarePartyRuns["in009-window"] += 10
				w.markInstanceStateDirty()
			}
			done := make(chan error, 1)
			w.handle(command{shutdown: done})
			if err := <-done; err != nil {
				fail(err)
			}
		case "inspect":
		default:
			fail(fmt.Errorf("unknown instance fixture action %q", action))
		}
		if err := out.Encode(w.instanceStateSnapshot()); err != nil {
			fail(err)
		}
	}
}
