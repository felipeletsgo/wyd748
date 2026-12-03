package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestWarMedalSweepAfterCharacterDeletionPostgres(t *testing.T) {
	ctx := context.Background()
	_, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE accounts (LIKE public.accounts INCLUDING ALL);
		CREATE TABLE character_names (LIKE public.character_names INCLUDING ALL);
		CREATE TABLE characters (LIKE public.characters INCLUDING ALL);
		CREATE TABLE character_states (LIKE public.character_states INCLUDING ALL);
		CREATE TABLE item_instances (LIKE public.item_instances INCLUDING ALL);
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`)
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	kept := model.Char{Name: "Offline", Score: &model.Score{Version: model.ScoreVersion}}
	for i := range model.PlayerCarrySlots {
		kept.Inv[i] = model.Item{Index: 400}
	}
	w, p, s := newDeleteWorld(t, model.Char{Name: "ToDelete", Score: &model.Score{Version: model.ScoreVersion}}, kept)
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	deletedUID, keptUID := p.Account.Chars[0].UID, p.Account.Chars[1].UID
	oldUID, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	claim := func(uid string) model.WarMedalClaim {
		return model.WarMedalClaim{Event: "tower/test/finish/1", Account: p.Account.Name, CharacterUID: uid, Item: model.WarMedalGreen}
	}
	claims := []model.WarMedalClaim{claim(deletedUID), claim(keptUID), claim(oldUID)}
	otherChannel := []model.WarMedalClaim{claim(deletedUID), claim(keptUID)}
	registry := &model.GuildRegistry{Version: model.GuildRegistryVersion,
		Wars: model.GuildWarState{Medals: claims}, ChannelWars: map[byte]model.GuildWarState{2: {Medals: otherChannel}}}
	if err := pg.SaveCriticalGameState(registry, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	w.store, w.guildVersioning, w.channel = pg, true, 1
	if err := w.loadGuildRowVersions(); err != nil {
		t.Fatal(err)
	}
	w.guilds.SelectWarChannel(w.channel)
	q := newCriticalTestQueue(t, pg, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	handleDeleteRequest(t, w, s, deleteCharacterPacket(0, "ToDelete", deleteTestPassword))
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	if p.Account.Chars[0].Name != "" || !slices.Equal(w.guilds.Wars.Medals, claims) {
		t.Fatal("deletion did not clear the slot or removed claims outside the sweep")
	}
	now := w.now()
	if err := w.sweepWarMedals(now); err != nil || w.warMedalSweep.result == nil {
		t.Fatalf("sweep did not start: %v", err)
	}
	waitFor(t, func() bool { return len(w.warMedalSweep.result) == 1 })
	if err := w.sweepWarMedals(now); err != nil || !w.criticalGuildReserved() {
		t.Fatalf("sweep did not queue cleanup: %v", err)
	}
	if !slices.Equal(w.guilds.Wars.Medals, claims) {
		t.Fatal("cleanup published before durable acknowledgment")
	}
	result = awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	durable, err := pg.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []*model.GuildRegistry{w.guilds, durable} {
		if !slices.Equal(view.Wars.Medals, []model.WarMedalClaim{claim(keptUID)}) ||
			!slices.Equal(view.ChannelWars[2].Medals, otherChannel) {
			t.Fatalf("cleanup changed live recipients or the other channel: %+v", view)
		}
	}
	// A repeated result is harmless, and regular ticks respect the sweep cadence.
	if err := w.removeOrphanWarMedals(map[string]bool{deletedUID: true, oldUID: true}); err != nil || w.criticalGuildReserved() {
		t.Fatalf("repeated cleanup changed the ledger: %v", err)
	}
	if err := w.sweepWarMedals(now.Add(time.Second)); err != nil || w.warMedalSweep.result != nil {
		t.Fatalf("cleanup ignored its polling interval: %v", err)
	}
}
