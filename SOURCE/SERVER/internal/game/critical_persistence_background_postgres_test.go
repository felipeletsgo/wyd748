package game

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestAutosaveRotationPersistsEveryBucketPostgres(t *testing.T) {
	const accountsPerBucket = 2
	st := newIsolatedAccountStore(t)
	var counts [accountAutoSaveBuckets]int
	var players []*Player
	for id := uint16(1); len(players) < accountsPerBucket*accountAutoSaveBuckets; id++ {
		name := fmt.Sprintf("Autosave%d", id)
		p, _ := networkedTestPlayer(id, name, 2100, 2100)
		p.Account.Name = strings.ToLower(name)
		bucket := accountAutoSaveBucket(p.Account.Name)
		if counts[bucket] == accountsPerBucket {
			continue
		}
		p.Char.UID = ""
		if err := st.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		account, err := st.LoadAccount(p.Account.Name)
		if err != nil || account == nil || len(account.Chars) != 1 || account.Chars[0].UID == "" {
			t.Fatalf("load account %s: %v", name, err)
		}
		p.Account, p.Char = account, &account.Chars[0]
		p.Char.Gold = uint32(id) + 500
		p.SpecialCoins = map[string]uint32{"token": uint32(id)}
		players = append(players, p)
		counts[bucket]++
	}
	w := worldWithNetworkedPlayers(players...)
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	start := clock.Now()
	w.clock, w.store = clock, st
	w.nextAutoSave = start.Add(worldTickInterval)
	claimCriticalTestPlayers(t, w, players...)
	queue := newCriticalTestQueue(t, st, 2, 8)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	for bucket, elapsed := range []time.Duration{500, 999, 1501, 2002, 4500, 4999} {
		clock.Advance(start.Add(elapsed * time.Millisecond).Sub(clock.Now()))
		w.tick()
		if len(queue.pending) != accountsPerBucket {
			t.Fatalf("bucket %d queued %d writes; want %d", bucket, len(queue.pending), accountsPerBucket)
		}
		deadline := time.NewTimer(5 * time.Second)
		for range accountsPerBucket {
			select {
			case result := <-queue.results:
				if result.err != nil {
					deadline.Stop()
					t.Fatal(result.err)
				}
				w.applyCriticalCompletion(result)
			case <-deadline.C:
				t.Fatal("timed out waiting for autosave acknowledgement")
			}
		}
		deadline.Stop()
		if len(queue.pending) != 0 {
			t.Fatal("autosave acknowledgement retained pending writes")
		}
	}
	for _, p := range players {
		if gold := durableGold(t, st, p.Account.Name); gold != p.Char.Gold {
			t.Fatalf("account %s reopened with gold %d, want %d", p.Account.Name, gold, p.Char.Gold)
		}
		state, err := st.LoadCharState(p.Char.UID)
		if err != nil || state == nil || state.SpecialCoins["token"] != uint32(p.ID) {
			t.Fatalf("character %s lost its autosave sidecar: %v", p.Char.Name, err)
		}
	}
}

// W7 on PostgreSQL: a row lock holds the autosave in its transaction. A newer
// write of the same account parks, starts after the snapshot commits, and the
// durable row ends with the newer state.
func TestCriticalBackgroundAutosaveOrderPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })

	p, _ := networkedTestPlayer(1, "ParkedPG", 2100, 2100)
	suffix := time.Now().UTC().Format("150405000")
	p.Account.Name, p.Char.Name, p.Char.UID = "parkedpg"+suffix, "ParkedPG"+suffix[len(suffix)-4:], ""
	key := strings.ToLower(p.Account.Name)
	t.Cleanup(func() { _, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, key) })
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	w, err := NewWorld(st, nil, nil, model.Catalog{}, [model.MaxCarry]int{}, model.VolatileCatalog{},
		model.CharacterTemplateFile{}, model.TerrainMap{}, WithCriticalPersistence(2, 16), WithCriticalAccountContainment())
	if err != nil {
		t.Fatal(err)
	}
	w.players[p.Session], w.playersByID[p.ID] = p, p
	w.updatePlayerSpatial(p)
	claimCriticalTestPlayers(t, w, p)
	queue := w.criticalWrites.queue

	lock, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(ctx) }()
	if _, err := lock.Exec(ctx, `SELECT 1 FROM accounts WHERE name_key=$1 FOR UPDATE`, key); err != nil {
		t.Fatal(err)
	}
	p.Char.Gold = 111
	if err := w.queueAccountAutoSave(p, w.now()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond) // let the snapshot reach the locked row
	if w.criticalPlayerReserved(p) {
		t.Fatal("autosave held gameplay input")
	}
	p.Char.Gold = 222
	parked, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{accountPersistenceSnapshot(p.Account)}},
		[]*Player{p}, func(result criticalPersistenceResult) error { return result.err })
	if err != nil {
		t.Fatalf("write behind autosave: %v", err)
	}
	if queue.pending[parked].parked == nil || len(queue.results) != 0 {
		t.Fatal("newer write was not parked behind the held autosave")
	}
	held := &retentionLatency[retentionOther][persistenceParked]
	holds, replayed := latencyObservationCount(&held.held), latencyObservationCount(&held.arrivalToReplay)
	snapshots := latencyObservationCount(&persistenceLatency[persistenceAutosave].worker)
	foreground := latencyObservationCount(&persistenceLatency[persistenceAccount].waitForWorker)
	w.safeHandle(command{s: p.Session, pkt: criticalPKModePacket(true), queuedAt: time.Now()})
	if w.criticalDeferredCount != 1 || p.PKMode {
		t.Fatal("the parked foreground write did not hold input")
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(queue.pending) > 0 && time.Now().Before(deadline) {
		w.processCriticalCompletions(criticalCompletionBatchLimit)
		time.Sleep(5 * time.Millisecond)
	}
	if len(queue.pending) != 0 || p.PersistencePoisoned || w.criticalPlayerWriteReserved(p) {
		t.Fatalf("writes did not settle: pending=%d poisoned=%t", len(queue.pending), p.PersistencePoisoned)
	}
	if w.criticalDeferredCount != 0 || latencyObservationCount(&held.held) != holds+1 ||
		latencyObservationCount(&held.arrivalToReplay) != replayed+1 ||
		latencyObservationCount(&persistenceLatency[persistenceAutosave].worker) != snapshots+1 ||
		latencyObservationCount(&persistenceLatency[persistenceAccount].waitForWorker) != foreground+1 {
		t.Fatal("the autosave, parked foreground wait and replay were not counted separately")
	}
	loaded, err := st.LoadAccount(p.Account.Name)
	if err != nil || loaded == nil {
		t.Fatalf("durable load: %v", err)
	}
	if loaded.Chars[0].Gold != 222 {
		t.Fatalf("durable gold %d, want the newer 222", loaded.Chars[0].Gold)
	}
}
