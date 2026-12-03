package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestNoatumFinalSealSamplePostgres(t *testing.T) {
	ctx := context.Background()
	_, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`)
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)

	w, _, leader, _, clock := scheduledWarWorld(t, "2026-11-29 20:00")
	w.npcRoles.NoatumTowers = []warNPCSpawn{{"Tower", 1046, 1690}}
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	w.guilds.Wars.Castle = model.CastleWarState{
		Phase: model.CastleSeal, Day: "2026-11-29", StartsAt: clock.Now(), Owner: 2,
	}
	w.guilds.FindByID(1).Fame = 100
	w.guilds.FindByID(2).Fame = 850
	if err := pg.SaveCriticalGameState(w.guilds, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	w.store, w.guildVersioning, w.channel = pg, true, 1
	if err := w.loadGuildRowVersions(); err != nil {
		t.Fatal(err)
	}
	w.guilds.SelectWarChannel(w.channel)
	q := newCriticalTestQueue(t, pg, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	step := func() {
		t.Helper()
		if err := w.sampleNoatumSeal(clock.Now()); err != nil {
			t.Fatal(err)
		}
		clock.Advance(castleSealInterval)
	}
	move := func(x uint16) {
		leader.X, leader.Y = x, 1690
		w.updatePlayerSpatial(leader)
	}
	clock.Advance(15 * time.Minute)
	move(1046)
	for range model.CastleSealSteps - 1 {
		step()
	}
	move(1047)
	step()
	if _, retained := w.noatumSeals[leader]; retained || w.criticalGuildReserved() {
		t.Fatal("an ineligible final observation retained progress or queued a capture")
	}
	move(1046)
	for range model.CastleSealSteps - 1 {
		step()
	}
	if w.criticalGuildReserved() {
		t.Fatal("capture queued before the final eligible observation")
	}
	step()
	if !w.criticalGuildReserved() || w.guilds.Wars.Castle.Owner != 2 {
		t.Fatal("the final observation did not queue an unpublished capture")
	}
	move(1047)
	setPlayerCurHP(leader.Char, 0)
	leader.Session.Close()
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if w.guilds.Wars.Castle.Owner != 2 || w.guilds.FindByID(1).Fame != 100 {
		t.Fatal("the result was published before the actor acknowledged it")
	}
	w.applyCriticalCompletion(result)
	if w.shutdownErr != nil {
		t.Fatalf("the committed capture put the world in maintenance: %v", w.shutdownErr)
	}
	for range model.CastleSealSteps {
		step()
	}
	durable, err := pg.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	durable.SelectWarChannel(w.channel)
	for _, registry := range []*model.GuildRegistry{w.guilds, durable} {
		castle := registry.Wars.Castle
		winner, defender := registry.FindByID(1), registry.FindByID(2)
		if castle.Phase != model.CastleFinished || !castle.Captured || castle.Owner != 1 ||
			winner.Fame != 750 || defender.Fame != 200 {
			t.Fatalf("capture did not settle exactly once: %+v, fame %d/%d", castle, winner.Fame, defender.Fame)
		}
	}
	if w.criticalGuildReserved() {
		t.Fatal("the finished round queued another capture")
	}
}
