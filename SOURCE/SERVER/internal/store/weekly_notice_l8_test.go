package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestL8WeeklyGuildReceiptPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_EMPTY_GUILD_DATABASE_URL")
	if url == "" {
		t.Skip("requires an empty disposable guild database")
	}
	st, err := NewPostgresStore(context.Background(), PostgresConfig{URL: url, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	states, err := st.LoadGuildRowStates(nil)
	if err != nil || len(states) > 1 || len(states) == 1 && (states[0].Header == nil || states[0].Header.FameResetDay != "") {
		t.Fatalf("need fresh schema, rows=%d err=%v", len(states), err)
	}
	reg := &model.GuildRegistry{Version: model.GuildRegistryVersion}
	makeGuild := func(id uint16) model.Guild {
		return model.Guild{ID: id, Name: fmt.Sprintf("Week%d", id), Fame: 77, Members: []model.GuildMember{{Character: fmt.Sprintf("Lead%d", id), Account: fmt.Sprintf("owner%d", id), Rank: model.GuildRankLeader}}}
	}
	const first, last = 1100, 2700
	keys := []GuildParticipant{{}}
	for id := uint16(first); id <= last; id++ {
		reg.Guilds = append(reg.Guilds, makeGuild(id))
		keys = append(keys, GuildParticipant{GuildID: id, Version: -1})
	}
	sunday := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	if !reg.ResetWeeklyGuildFame(sunday.AddDate(0, 0, -7)) {
		t.Fatal("baseline")
	}
	save := func(keys []GuildParticipant) error { return st.SaveCriticalGameStateRows(reg, keys, nil, nil, "", nil) }
	if err := save(keys); err != nil {
		t.Fatal(err)
	}
	rows, err := st.LoadGuildRowStates(nil)
	if err != nil || len(rows) != len(keys) {
		t.Fatalf("seed rows=%d err=%v", len(rows), err)
	}
	for i, row := range rows {
		keys[i].Version = row.Version
	}
	name := "weekly-writer"
	st.leaseProcess.Store(&name)
	st.EnableGuildRowSync()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	subscribe := func(process string) chan []uint16 {
		ch := make(chan []uint16, 8)
		go st.ListenGuildRows(ctx, process, func(ids []uint16) {
			select {
			case ch <- ids:
			case <-ctx.Done():
			}
		})
		waitForGuildRowSubscription(t, ch)
		return ch
	}
	defer cancel()
	peer, self := subscribe("weekly-reader"), subscribe(name)
	if !reg.ResetWeeklyGuildFame(sunday) || reg.ResetWeeklyGuildFame(sunday) {
		t.Fatal("reset must apply once")
	}
	reg.Guilds = append(reg.Guilds[1:], makeGuild(last+1))
	keys = append(keys, GuildParticipant{GuildID: last + 1, Version: -1})
	keys[len(keys)-2].Version++
	if err := save(keys); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale write: %v", err)
	}
	before, err := st.LoadGuildRowStates(nil)
	if err != nil || len(before) != len(rows) {
		t.Fatal("rollback count", err)
	}
	for i, row := range before {
		if row.Version != rows[i].Version || row.Guild.Fame != rows[i].Guild.Fame {
			t.Fatal("partial write", i)
		}
	}
	keys[len(keys)-2].Version--
	if err := save(keys); err != nil {
		t.Fatal(err)
	}
	waitForGuildRowSubscription(t, peer)
	after, err := st.LoadGuildRowStates(nil)
	if err != nil || len(after) != len(rows) || after[0].Header.FameResetDay != "2026-12-13" {
		t.Fatal("weekly header", err)
	}
	for i, row := range after[1:] {
		expected := uint32(0)
		if row.GuildID == last+1 {
			expected = 77
		}
		if row.GuildID != uint16(first+i+1) || row.Guild.Fame != expected || !row.Present {
			t.Fatal("wrong weekly row", row.GuildID)
		}
	}
	if err := save([]GuildParticipant{{GuildID: last + 1, Version: after[len(after)-1].Version}}); err != nil {
		t.Fatal(err)
	}
	select {
	case ids := <-peer:
		if len(ids) != 1 || ids[0] != last+1 {
			t.Fatal("duplicate wildcard or incorrect key", ids)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case ids := <-self:
		t.Fatal("self notice", ids)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestL8SharedGuildExportAfterBidPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_EMPTY_GUILD_DATABASE_URL")
	if url == "" {
		t.Skip("requires a disposable empty guild database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var hosts [2]*PostgresStore
	for i := range hosts {
		db, err := NewPostgresStore(ctx, PostgresConfig{URL: url, MaxConns: 3})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		db.EnableSharedGuildExports()
		hosts[i] = db
	}
	db := hosts[0]
	rows, err := db.LoadGuildRowStates(nil)
	if err != nil || len(rows) > 1 || len(rows) == 1 && (rows[0].Header == nil || rows[0].Header.FameResetDay != "") {
		t.Fatal("need fresh schema", err)
	}
	reg := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: 2, Fame: 90, Name: "North", Members: []model.GuildMember{{Character: "Lead", Account: "north", Rank: model.GuildRankLeader}}}}}
	reg.BindStoredWars(2)
	reg.Wars.Cities = model.CityWarState{Phase: "registration", Day: "2026-12-19", StartsAt: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC), FameBids: true}
	if err := db.SaveCriticalGameState(reg, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.exportSharedGuilds(ctx); err != nil {
		t.Fatal(err)
	}
	if err := reg.Wars.Cities.Register(&reg.Guilds[0], 0, 30); err != nil {
		t.Fatal(err)
	}
	if err := hosts[1].SaveCriticalGameStateRows(reg, []GuildParticipant{{}, {GuildID: 2}}, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	done := make(chan error, len(hosts))
	for _, host := range hosts {
		go func(s *PostgresStore) { <-gate; done <- s.exportSharedGuilds(ctx) }(host)
	}
	close(gate)
	for range hosts {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	var raw []byte
	if err := db.pool.QueryRow(ctx, "SELECT payload FROM guild_state WHERE singleton").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var public model.GuildRegistry
	if err := json.Unmarshal(raw, &public); err != nil {
		t.Fatal(err)
	}
	if len(public.Guilds) != 1 || public.Guilds[0].Fame != 60 || public.ChannelWars[2].Cities.Territories[0].Bid != 30 || public.Wars.Cities.Territories[0].Bid != 0 {
		t.Fatal("stale or cross-channel export")
	}
}
