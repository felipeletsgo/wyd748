package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wydgo/internal/disposabledb/dbtest"
	"wydgo/internal/model"
)

// guildTestStore opens an empty schema, so a test can write the whole registry.
func guildTestStore(t *testing.T, guildsTxt string) *PostgresStore {
	t.Helper()
	st, err := NewPostgresStore(context.Background(), PostgresConfig{URL: dbtest.Schema(t), MaxConns: 3, GuildsTxtPath: guildsTxt})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st
}

func TestGuildWarFameAndCompletionPersistTogether(t *testing.T) {
	s := guildTestStore(t, "")
	r := sampleGuild()
	r.Guilds[0].Fame = 100
	r.Wars.Tower = model.TowerWarState{
		Day: "2026-09-14", StartsAt: time.Date(2026, 9, 15, 0, 5, 0, 0, time.UTC), EndsAt: time.Date(2026, 9, 15, 0, 35, 0, 0, time.UTC),
		Owner: 1, Started: true, Finished: true, Notices: 15,
	}
	if err := s.SaveCriticalGameState(r, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	if got.Guilds[0].Fame != 100 || got.Wars.Tower != r.Wars.Tower {
		t.Fatal("fame/completion split on reload")
	}
	got.Wars.Cities.Territories[0].Owner = 1
	got.Wars.Cities.Territories[0].Treasury = 5_500_000_000
	if err := s.SaveCriticalGameState(got, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	again, err := s.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	if again.Guilds[0].Fame != 100 || !again.Wars.Tower.Finished || again.Wars.Cities.Territories[0] != got.Wars.Cities.Territories[0] {
		t.Fatal("state lost")
	}
}

func TestKefraDefeatPersistsWithGuildFame(t *testing.T) {
	s := guildTestStore(t, "")
	r := sampleGuild()
	r.Guilds[0].Fame = 100
	r.Wars.Kefra = model.KefraState{Defeated: true, Guild: r.Guilds[0].ID,
		DefeatedAt: time.Date(2026, 9, 14, 21, 0, 0, 0, time.UTC)}
	if err := s.SaveCriticalGameState(r, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	if got.Guilds[0].Fame != 100 || got.Wars.Kefra.Guild != r.Wars.Kefra.Guild ||
		!got.Wars.Kefra.Defeated || !got.Wars.Kefra.DefeatedAt.Equal(r.Wars.Kefra.DefeatedAt) {
		t.Fatalf("Kefra defeat lost on reload: %+v", got.Wars.Kefra)
	}
}

func sampleGuild() *model.GuildRegistry {
	return &model.GuildRegistry{
		Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{{
			ID:   1,
			Name: "Alfa",
			Members: []model.GuildMember{
				{Character: "Felipe", Account: "account1", Rank: model.GuildRankLeader},
			},
		}},
	}
}

func TestLoadGuildsWithoutRowsReturnsEmptyRegistry(t *testing.T) {
	registry, err := guildTestStore(t, "").LoadGuilds()
	if err != nil || registry.Version != model.GuildRegistryVersion || len(registry.Guilds) != 0 {
		t.Fatalf("a new server has no empty registry: %+v error=%v", registry, err)
	}
}

// The 7.48 client reads "./Guilds.txt" locally (WYD.exe opens it "rb" and
// parses %d %d %d %s). Without that file no guild name shows. The export is a
// full rewrite: a dissolved guild must leave the file.
func TestGuildsTxtFollowsTheRegistryInNativeFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Guilds.txt")
	st := guildTestStore(t, path)
	registry := sampleGuild()
	registry.Guilds = append(registry.Guilds, model.Guild{ID: 2, Name: "Beta", Members: []model.GuildMember{
		{Character: "B", Account: "c2", Rank: model.GuildRankLeader}}})
	for _, guilds := range [][]model.Guild{registry.Guilds, registry.Guilds[:1]} {
		registry.Guilds = guilds
		if err := st.SaveCriticalGameState(registry, nil, "", nil); err != nil {
			t.Fatal(err)
		}
		st.Flush()
		data, err := os.ReadFile(path)
		if err != nil || !strings.HasPrefix(string(data), "0 0 1 Alfa") || strings.Contains(string(data), "0 0 2 Beta") != (len(guilds) == 2) {
			t.Fatalf("export of %d guilds=%q error=%v", len(guilds), data, err)
		}
	}
}

func TestGuildSaveRejectsNamesThatDifferOnlyInCase(t *testing.T) {
	registry := sampleGuild()
	registry.Guilds = append(registry.Guilds, model.Guild{ID: 2, Name: "ALFA", Members: []model.GuildMember{
		{Character: "B", Account: "c2", Rank: model.GuildRankLeader}}})
	if err := (&PostgresStore{}).SaveCriticalGameState(registry, nil, "", nil); !IsWriteRejected(err) {
		t.Fatalf("a repeated name was accepted: %v", err)
	}
}
