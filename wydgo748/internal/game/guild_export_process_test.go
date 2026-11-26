package game

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type guildExportProcessWrite struct {
	Registry *model.GuildRegistry
	Keys     []store.GuildParticipant
}

func TestGuildExportProcessWorker(t *testing.T) {
	database := os.Getenv("WYD_GUILD_EXPORT_PROCESS_DB")
	if database == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 6,
		GuildsTxtPath: os.Getenv("WYD_GUILD_EXPORT_PROCESS_PATH")})
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	process, err := pg.RegisterGameProcess()
	if err != nil {
		t.Fatal(err)
	}
	pg.EnableGuildRowSync()
	pg.EnableSharedGuildExports()
	done := make(chan struct{})
	go func() { defer close(done); pg.RunSharedGuildExports(ctx) }()
	defer func() { cancel(); <-done }()
	go pg.ListenGuildRows(ctx, process, func([]uint16) { pg.WakeSharedGuildExport() })
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	if err := out.Encode(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	for {
		var req guildExportProcessWrite
		if err := in.Decode(&req); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		var result string
		if err := pg.SaveCriticalGameStateRows(req.Registry, req.Keys, nil, nil, "", nil); err != nil {
			result = err.Error()
		}
		if err := out.Encode(result); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGuildExportsAcrossOSProcessesPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	conn, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE game_processes (LIKE public.game_processes INCLUDING ALL);
		CREATE TABLE account_leases (LIKE public.account_leases INCLUDING ALL);`)
	dir := t.TempDir()
	paths := [2]string{filepath.Join(dir, "public", "Guilds.txt"), filepath.Join(dir, "private", "Guilds-ch2.txt")}
	start := func(channel uint8) *npcTestProcess {
		t.Helper()
		return startAuditChannelProcess(t, ctx, channel, "TestGuildExportProcessWorker", "WYD_GUILD_EXPORT_PROCESS_DB="+database,
			"WYD_GUILD_EXPORT_PROCESS_PATH="+paths[channel-1])
	}
	one, two := start(1), start(2)
	write := func(p *npcTestProcess, registry *model.GuildRegistry, keys ...store.GuildParticipant) {
		t.Helper()
		var result string
		if err := p.exchange(guildExportProcessWrite{Registry: registry, Keys: keys}, &result); err != nil || result != "" {
			t.Fatalf("guild mutation failed: %q %v", result, err)
		}
	}
	fixture := func(fame1, fame2 uint32) *model.GuildRegistry {
		name1, name2 := "GuildOne", "GuildTwo"
		if fame1 >= 10 {
			name1 = "GuildAlpha"
		}
		switch {
		case fame2 >= 40:
			name2 = "GuildDelta"
		case fame2 >= 30:
			name2 = "GuildGamma"
		case fame2 >= 20:
			name2 = "GuildBeta"
		}
		return &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{
			{ID: 1001, Name: name1, Fame: fame1,
				Members: []model.GuildMember{{Character: "LeaderA", Account: "guild-a", Rank: model.GuildRankLeader}}},
			{ID: 1002, Name: name2, Fame: fame2,
				Members: []model.GuildMember{{Character: "LeaderB", Account: "guild-b", Rank: model.GuildRankLeader}}},
		}}
	}
	// The unqualified singleton is the isolated counterpart of public.guild_state.
	dbState := func() (*model.GuildRegistry, int64, error) {
		var version int64
		var data []byte
		if err := conn.QueryRow(ctx, `SELECT payload,version FROM guild_state WHERE singleton`).Scan(&data, &version); err != nil {
			return nil, 0, err
		}
		var got model.GuildRegistry
		if err := json.Unmarshal(data, &got); err != nil {
			return nil, 0, err
		}
		return &got, version, nil
	}
	wait := func(want *model.GuildRegistry, files ...string) int64 {
		t.Helper()
		deadline := time.Now().Add(13 * time.Second)
		wantFile := want.GuildsTxt(0, 0)
		for {
			got, version, err := dbState()
			converged := err == nil && reflect.DeepEqual(got.Guilds, want.Guilds)
			for _, path := range files {
				body, err := os.ReadFile(path)
				converged = converged && err == nil && bytes.Equal(body, wantFile)
			}
			if converged {
				return version
			}
			if time.Now().After(deadline) {
				t.Fatalf("projection did not converge to %s: database=%+v error=%v", wantFile, got, err)
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
	write(two, fixture(1, 2))
	wait(fixture(1, 2), paths[:]...)
	// Both processes start with a stale copy of the other process's guild.
	left := guildExportProcessWrite{Registry: fixture(10, 2), Keys: []store.GuildParticipant{{GuildID: 1001, Version: 1}}}
	right := guildExportProcessWrite{Registry: fixture(1, 20), Keys: []store.GuildParticipant{{GuildID: 1002, Version: 1}}}
	pending := []guildExportProcessWrite{left, right}
	results := make(chan error, 2)
	for i, peer := range []*npcTestProcess{one, two} {
		go func() {
			var result string
			err := peer.exchange(pending[i], &result)
			if err == nil && result != "" {
				err = fmt.Errorf("guild mutation failed: %s", result)
			}
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	wait(fixture(10, 20), paths[:]...)

	// A filesystem error cannot roll back the authoritative write or block the
	// public database. Leave the publisher offline for another committed edit.
	one.stop()
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths[0], 0o755); err != nil {
		t.Fatal(err)
	}
	write(two, fixture(10, 30), store.GuildParticipant{GuildID: 1002, Version: 2})
	wait(fixture(10, 30), paths[1])
	one = start(1)
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	wait(fixture(10, 30), paths[:]...)

	// A committed change without an outbox notification must still publish.
	if _, err := conn.Exec(ctx, `UPDATE guild_rows SET payload=payload || '{"fame":40,"name":"GuildDelta"}',version=version+1 WHERE guild_id=1002`); err != nil {
		t.Fatal(err)
	}
	version := wait(fixture(10, 40), paths[:]...)
	// Restarting a publisher causes a full reconciliation but no redundant
	// write or notification loop.
	two.stop()
	if err := os.Remove(paths[1]); err != nil {
		t.Fatal(err)
	}
	two = start(2)
	if got := wait(fixture(10, 40), paths[:]...); got != version {
		t.Fatalf("identical snapshot changed the public revision from %d to %d", version, got)
	}
}
