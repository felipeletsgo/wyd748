package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestGameRoomResetRetriesFencedAndRejectedRecall(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	w, p, _ := handlerTestWorld(t)
	w.store = pg
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	w.clearAreas = []model.QuestZone{{Name: "GameRoom", X1: 3570, Y1: 3446, X2: 3965, Y2: 3711}}
	w.nextQuestZoneReset = clock.Now().Add(questZoneResetInterval)
	w.nextAutoSave = clock.Now().Add(time.Hour)
	w.premiumNextPoll = clock.Now().Add(time.Hour)
	p.X, p.Y = 3639, 3639
	p.Char.X, p.Char.Y = p.X, p.Y
	w.updatePlayerSpatial(p)
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	claimCriticalTestPlayers(t, w, p)
	gate, release := criticalGate(t)
	backend := &criticalHeldPostgresStore{PostgresStore: pg, entered: make(chan criticalWrite, 3), release: gate}
	queue := newCriticalTestQueue(t, backend, 1, 3)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.tickQuestZoneGuard(clock.Now())
	if got := questTimerPackets(t, p); len(got) != 1 || got[0] != 600 {
		t.Fatalf("initial Game Room timer = %v", got)
	}
	oldDeadline := p.AreaTimerDeadline
	if _, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{p.Account}}, []*Player{p},
		func(criticalPersistenceResult) error { return nil }); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	clock.Advance(questZoneResetInterval)
	w.tick()
	if !w.clearAreas[0].Contains(p.X, p.Y) || p.AreaTimerDeadline != oldDeadline ||
		len(questTimerPackets(t, p)) != 0 || len(queue.pending) != 1 {
		t.Fatal("reset changed the HUD or admitted a second write for the fenced player")
	}
	if w.nextQuestZoneReset != clock.Now().Add(questZoneResetInterval) {
		t.Fatal("reset did not advance the deadline for future entrants")
	}

	later, _ := networkedTestPlayer(2, "Later", 3650, 3650)
	w.players[later.Session], w.playersByID[later.ID] = later, later
	w.updatePlayerSpatial(later)
	release()
	first := awaitCriticalResult(t, queue)
	if first.err != nil {
		t.Fatal(first.err)
	}
	w.applyCriticalCompletion(first)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts ADD CONSTRAINT reject_game_room_recall
		CHECK (name_key <> 'handleraccount') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)
	w.tick()
	if got := questTimerPackets(t, later); len(got) != 1 || got[0] != 599 {
		t.Fatalf("later entrant countdown = %v, want 599", got)
	}
	if len(queue.pending) != 1 || p.AreaTimerDeadline != oldDeadline || len(questTimerPackets(t, p)) != 0 {
		t.Fatal("guard did not retry the old occupant independently of the new timer")
	}
	awaitCriticalWrite(t, backend.entered)
	rejected := awaitCriticalResult(t, queue)
	if !store.IsWriteRejected(rejected.err) {
		t.Fatalf("expected certified rejection, got %v", rejected.err)
	}
	w.applyCriticalCompletion(rejected)
	w.tickQuestZoneGuard(clock.Now())
	if !w.clearAreas[0].Contains(p.X, p.Y) || p.AreaTimerDeadline != oldDeadline ||
		len(questTimerPackets(t, p)) != 0 || len(queue.pending) != 0 {
		t.Fatal("rejection changed the old stay or started another attempt in the same sweep")
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts DROP CONSTRAINT reject_game_room_recall`); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)
	w.tick()
	awaitCriticalWrite(t, backend.entered)
	committed := awaitCriticalResult(t, queue)
	if committed.err != nil || !w.clearAreas[0].Contains(p.X, p.Y) {
		t.Fatalf("recall changed the live position before acknowledgement: %v", committed.err)
	}
	w.applyCriticalCompletion(committed)
	if got := questTimerPackets(t, p); !nearRecall(p) || len(got) != 1 || got[0] != 0 || p.QuestZoneTimer {
		t.Fatalf("acknowledgement did not finish recall and clear the HUD exactly once: %v", got)
	}
	clock.Advance(time.Second)
	w.tick()
	if len(queue.pending) != 0 || len(questTimerPackets(t, p)) != 0 || !w.clearAreas[0].Contains(later.X, later.Y) {
		t.Fatal("settled recall replayed or affected an occupant of the next cycle")
	}
}
