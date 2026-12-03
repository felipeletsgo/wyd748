package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/model"
)

func TestCityWarDissolutionReseedsPaidChallengerPostgres(t *testing.T) {
	backend, conn := newIsolatedAccountStoreWithConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`); err != nil {
		t.Fatal(err)
	}
	leader, _ := networkedTestPlayer(1, "LastBidder", 2100, 2100)
	leader.Char.UID, leader.Char.GuildID, leader.Char.GuildRank = "", 1, model.GuildRankLeader
	if err := backend.CreateAccount(leader.Account); err != nil {
		t.Fatal(err)
	}
	registry := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{
		{ID: 1, Name: "HighBidder", Fame: 200, Members: []model.GuildMember{{
			Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader,
		}}},
		{ID: 2, Name: "LaterBid", Fame: 200, Members: []model.GuildMember{{
			Character: "LaterLead", Account: "later-lead", Rank: model.GuildRankLeader,
		}}},
		{ID: 3, Name: "EarlierBid", Fame: 200, Members: []model.GuildMember{{
			Character: "EarlierLead", Account: "earlier-lead", Rank: model.GuildRankLeader,
		}}},
		{ID: 4, Name: "Defender", Members: []model.GuildMember{{
			Character: "DefenderLead", Account: "defender-lead", Rank: model.GuildRankLeader,
		}}},
	}}
	start := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC)
	war := model.GuildWarState{Cities: model.CityWarState{
		Day: "2026-11-01", Phase: "registration", StartsAt: start, FameBids: true, Notices: 4,
		Territories: [4]model.CityTerritory{{Owner: 4, Victories: 2}},
	}}
	for _, bid := range []struct {
		guild uint16
		bid   uint32
	}{{1, 70}, {3, 30}, {2, 30}} {
		if err := war.Cities.Register(registry.FindByID(bid.guild), 0, bid.bid); err != nil {
			t.Fatal(err)
		}
	}
	registry.Wars = war.Clone()
	registry.Wars.Cities.Phase = "waiting"
	war.Cities.Phase = "battle"
	registry.ChannelWars = map[byte]model.GuildWarState{2: war}
	if err := backend.SaveCriticalGameState(registry, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	w, _ := guildFlowWorld(leader)
	w.store, w.channel, w.guildVersioning = backend, 1, true
	w.clock = newFakeClock(start.Add(3 * time.Minute))
	if err := w.loadGuildRowVersions(); err != nil {
		t.Fatal(err)
	}
	w.guilds.SelectWarChannel(1)
	queue := newCriticalTestQueue(t, backend, 1, 8)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.criticalWrites.versioned = w
	if !w.claimAccountSession(leader.Session, leader.Account.Name) {
		t.Fatal("last member could not claim the account")
	}
	settle := func() error {
		t.Helper()
		if len(queue.pending) != 1 {
			t.Fatal("expected one guild write")
		}
		result := awaitCriticalResult(t, queue)
		w.applyCriticalCompletion(result)
		if w.shuttingDown || len(queue.pending) != 0 {
			t.Fatal("guild write did not settle")
		}
		return result.err
	}
	load := func() *model.GuildRegistry {
		t.Helper()
		loaded, err := backend.LoadGuilds()
		if err != nil || loaded == nil {
			t.Fatalf("load committed war state: %v", err)
		}
		return loaded
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_registry_state ADD CONSTRAINT keep_original_challenger
		CHECK (COALESCE(payload #>> '{wars,cities,territories,0,challenger}', '0') = '1')`); err != nil {
		t.Fatal(err)
	}
	w.guildCommandLeave(leader.Session, leader, "")
	var rejected *pgconn.PgError
	if err := settle(); !errors.As(err, &rejected) || rejected.ConstraintName != "keep_original_challenger" {
		t.Fatalf("departure did not reach the intended database rejection: %v", err)
	}
	if stored := load(); leader.Char.GuildID != 1 || stored.FindByID(1) == nil ||
		stored.Wars.Cities.Territories[0].Challenger != 1 || w.guilds.Wars.Cities.Territories[0].Challenger != 1 ||
		stored.ChannelWars[2].Cities.Territories[0].Challenger != 1 || w.guilds.ChannelWars[2].Cities.Territories[0].Challenger != 1 {
		t.Fatal("the rejected departure changed a challenger or guild")
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_registry_state DROP CONSTRAINT keep_original_challenger`); err != nil {
		t.Fatal(err)
	}
	w.guildCommandLeave(leader.Session, leader, "")
	if err := settle(); err != nil {
		t.Fatal(err)
	}
	stored := load()
	for _, state := range []*model.GuildRegistry{w.guilds, stored} {
		waiting, battle := state.Wars.Cities, state.ChannelWars[2].Cities
		if waiting.Territories[0].Challenger != 3 || waiting.Territories[0].Bid != 30 ||
			battle.Territories[0].Challenger != 0 || battle.Territories[0].Bid != 0 ||
			len(waiting.Entries) != 2 || len(battle.Entries) != 2 || state.FindByID(1) != nil ||
			state.FindByID(2).Fame != 170 || state.FindByID(3).Fame != 170 {
			t.Fatalf("departure picked the wrong challengers or changed paid fame: waiting=%+v battle=%+v", waiting, battle)
		}
	}
	if err := w.tickCityWar(w.now()); err != nil {
		t.Fatal(err)
	}
	if err := settle(); err != nil {
		t.Fatal(err)
	}
	if city := load().Wars.Cities; city.Phase != "preparing" || city.Territories[0].Challenger != 3 {
		t.Fatal("preparation did not lock the replacement challenger")
	}
	w.guilds.SelectWarChannel(2)
	w.cityWarScores[0] = map[uint16]uint64{1: 500, 3: 500}
	if err := w.finishCityWar(); err != nil {
		t.Fatal(err)
	}
	if err := settle(); err != nil {
		t.Fatal(err)
	}
	stored = load()
	city := stored.ChannelWars[2].Cities
	if city.Phase != "finished" || city.Territories[0].Owner != 4 || city.Territories[0].Victories != 3 ||
		len(city.Entries) != 0 || stored.FindByID(2).Fame != 170 || stored.FindByID(3).Fame != 170 {
		t.Fatal("settlement changed the owner, advanced a standby bid, or refunded fame")
	}
}
