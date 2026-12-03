package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestNoatumEvictionRetriesRejectedRecallPostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	w, p, _ := handlerTestWorld(t)
	w.store, w.terrain = pg, loadedFlatTerrain()
	clock := newFakeClock(time.Date(2026, 11, 1, 21, 6, 0, 0, time.UTC))
	w.clock = clock
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion}
	w.guilds.Wars.Castle = model.CastleWarState{
		Phase: model.CastleAssault, Day: "2026-11-01", StartsAt: clock.Now().Add(-6 * time.Minute), Owner: 42,
	}
	p.X, p.Y, p.Char.X, p.Char.Y = 1047, 1691, 1047, 1691
	p.Char.GuildID, p.Char.GuildRank = 0, 0
	w.updatePlayerSpatial(p)
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	claimCriticalTestPlayers(t, w, p)
	gate, release := criticalGate(t)
	backend := &criticalHeldPostgresStore{PostgresStore: pg, entered: make(chan criticalWrite, 4), release: gate}
	queue := newCriticalTestQueue(t, backend, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	inside := func(player *Player) bool { return noatumArena.contains(player.X, player.Y) }
	sweep := func() {
		clock.Advance(time.Second)
		w.syncNoatumActors(clock.Now())
	}
	if _, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{p.Account}}, []*Player{p},
		func(criticalPersistenceResult) error { return nil }); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	w.publishNoatumPhase()
	if len(queue.pending) != 1 || !inside(p) || len(backend.entered) != 0 {
		t.Fatal("the assault tried to evict an account with a write in flight")
	}
	release()
	first := awaitCriticalResult(t, queue)
	if first.err != nil {
		t.Fatal(first.err)
	}
	w.applyCriticalCompletion(first)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts ADD CONSTRAINT reject_noatum_eviction
		CHECK (name_key <> 'handleraccount') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	sweep()
	if len(queue.pending) != 1 {
		t.Fatal("the eviction did not retry after the account fence cleared")
	}
	awaitCriticalWrite(t, backend.entered)
	late, _ := networkedTestPlayer(2, "LaterArrival", 1050, 1691)
	late.Char.UID = ""
	if err := pg.CreateAccount(late.Account); err != nil {
		t.Fatal(err)
	}
	w.players[late.Session], w.playersByID[late.ID] = late, late
	claimCriticalTestPlayers(t, w, late)
	w.updatePlayerSpatial(late)
	sweep()
	if !inside(p) || len(queue.pending) != 1 || len(backend.entered) != 0 {
		t.Fatal("an unsettled recall moved the player or queued duplicate work")
	}
	rejected := awaitCriticalResult(t, queue)
	if !store.IsWriteRejected(rejected.err) {
		t.Fatalf("expected certified recall rejection, got %v", rejected.err)
	}
	w.applyCriticalCompletion(rejected)
	if !inside(p) || w.shuttingDown || w.criticalPlayerReserved(p) {
		t.Fatal("rejection changed the position or left the account fenced")
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts DROP CONSTRAINT reject_noatum_eviction`); err != nil {
		t.Fatal(err)
	}
	sweep()
	if len(queue.pending) != 1 {
		t.Fatalf("expected one retry for the original occupant after rejection, found %d", len(queue.pending))
	}
	awaitCriticalWrite(t, backend.entered)
	committed := awaitCriticalResult(t, queue)
	if committed.err != nil || !inside(p) {
		t.Fatalf("recall moved before acknowledgement or rejected again: %v", committed.err)
	}
	w.applyCriticalCompletion(committed)
	if inside(p) || !inside(late) || p.Char.X != p.X || p.Char.Y != p.Y {
		t.Fatalf("recall settled at the wrong positions: original=(%d,%d) character=(%d,%d) late=(%d,%d)",
			p.X, p.Y, p.Char.X, p.Char.Y, late.X, late.Y)
	}
	loaded, err := pg.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	// The durable account pins entry coordinates independently of live movement.
	want := accountPersistenceSnapshot(p.Account).Chars[p.CharSlot]
	got := loaded.Chars[p.CharSlot]
	if got.X != want.X || got.Y != want.Y || playerHomeCity(&got) != playerHomeCity(p.Char) {
		t.Fatalf("persisted entry state=(%d,%d) city=%d, want (%d,%d) city=%d",
			got.X, got.Y, playerHomeCity(&got), want.X, want.Y, playerHomeCity(p.Char))
	}
	// Re-entry after acknowledgement belongs to the current phase, not its eviction sweep.
	p.X, p.Y, p.Char.X, p.Char.Y = 1047, 1691, 1047, 1691
	w.updatePlayerSpatial(p)
	sweep()
	if len(queue.pending) != 0 || !inside(p) || !inside(late) {
		t.Fatal("the settled eviction replayed or targeted a later arrival")
	}
}
