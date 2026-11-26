package store

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestPostgresPersistLoopProcessesBatchesBarriersAndLatestSnapshots(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	ctx := context.Background()
	st, err := NewPostgresStore(ctx, PostgresConfig{URL: databaseURL, MaxConns: 4})
	if err != nil {
		t.Fatal("open isolated persistence test database")
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	if len(suffix) > 8 {
		suffix = suffix[len(suffix)-8:]
	}
	accountName := "loop" + suffix
	account := postgresTestAccount(accountName, "Loop"+suffix, model.Item{Index: 4011})
	if err := st.CreateAccount(account); err != nil {
		st.Close()
		t.Fatal("create isolated persistence account")
	}
	stateUID := account.Chars[0].UID
	var releases []func()
	var releaseMu sync.Mutex
	releaseAll := func() {
		releaseMu.Lock()
		defer releaseMu.Unlock()
		for _, release := range releases {
			release()
		}
	}
	holdWorker := func() func() {
		t.Helper()
		started, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		if err := st.enqueue(postgresWriteJob{label: "coverage worker hold", run: func() error {
			close(started)
			<-release
			return nil
		}}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("persistence worker did not enter the holding job")
		}
		releaseMu.Lock()
		releases = append(releases, releaseOnce)
		releaseMu.Unlock()
		return releaseOnce
	}
	t.Cleanup(func() {
		releaseAll()
		st.Flush()
		_, _ = st.pool.Exec(ctx, `DELETE FROM character_states WHERE character_uid=$1`, stateUID)
		_, _ = st.pool.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(accountName))
		st.Close()
	})

	// Hold the worker so the account snapshot, an older overflow state row, and
	// its later flush barrier reach the worker in a controlled order.
	release := holdWorker()
	account.Chars[0].Gold = 111
	if err := st.SaveAccountAsync(account); err != nil {
		t.Fatal(err)
	}
	stateKey, err := postgresStateFenceKey(stateUID)
	if err != nil {
		t.Fatal(err)
	}
	statePayload, err := charStatePayload(stateKey, &model.CharState{
		Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	stateJob := st.stampWriteJob(postgresWriteJob{
		seq:       st.writeSeq.Add(1),
		charState: &postgresCharStateSnapshot{uid: stateKey, payload: statePayload},
	})
	st.overflowMu.Lock()
	st.overflowState[stateKey] = stateJob
	st.overflowMu.Unlock()
	barrierDone := make(chan struct{})
	barrier := st.stampWriteJob(postgresWriteJob{done: barrierDone})
	st.writeQueue <- barrier
	release()
	select {
	case <-barrierDone:
	case <-time.After(5 * time.Second):
		t.Fatal("flush barrier did not wait for its earlier overflow snapshot")
	}
	loaded, err := st.LoadAccount(accountName)
	if err != nil || loaded.Chars[0].Gold != 111 {
		t.Fatalf("batched account snapshot gold=%v err=%v", loaded, err)
	}
	loadedState, err := st.LoadCharState(stateUID)
	if err != nil || loadedState.SpecialCoins["fame"] != 1 {
		t.Fatalf("overflow character snapshot=%v err=%v", loadedState, err)
	}

	// A later snapshot with the same key wins within one account batch.
	releaseLatest := holdWorker()
	account.Chars[0].Gold = 222
	if err := st.SaveAccountAsync(account); err != nil {
		t.Fatal(err)
	}
	account.Chars[0].Gold = 333
	if err := st.SaveAccountAsync(account); err != nil {
		t.Fatal(err)
	}
	releaseLatest()
	st.Flush()
	loaded, err = st.LoadAccount(accountName)
	if err != nil || loaded.Chars[0].Gold != 333 {
		t.Fatalf("coalesced account snapshot gold=%v err=%v", loaded, err)
	}

	// A single queued snapshot reaches the collection timer when no barrier
	// follows it immediately.
	account.Chars[0].Gold = 444
	if err := st.SaveAccountAsync(account); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * postgresAutosaveCollectWindow)
	st.Flush()
	loaded, err = st.LoadAccount(accountName)
	if err != nil || loaded.Chars[0].Gold != 444 {
		t.Fatalf("timed account snapshot gold=%v err=%v", loaded, err)
	}

	if err := st.SaveCharStateAsync(stateUID, &model.CharState{
		Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 2},
	}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * postgresAutosaveCollectWindow)
	st.Flush()
	loadedState, err = st.LoadCharState(stateUID)
	if err != nil || loadedState.SpecialCoins["fame"] != 2 {
		t.Fatalf("timed character snapshot=%v err=%v", loadedState, err)
	}

	// Duplicate queued character states keep the newest complete snapshot.
	releaseStateLatest := holdWorker()
	for _, fame := range []uint32{3, 4} {
		if err := st.SaveCharStateAsync(stateUID, &model.CharState{
			Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": fame},
		}); err != nil {
			t.Fatal(err)
		}
	}
	releaseStateLatest()
	st.Flush()
	loadedState, err = st.LoadCharState(stateUID)
	if err != nil || loadedState.SpecialCoins["fame"] != 4 {
		t.Fatalf("coalesced character snapshot=%v err=%v", loadedState, err)
	}

	// Invalid JSON forces each batch writer to report its database error. The
	// worker must keep processing the following flush barriers.
	failuresBefore := metricPostgresFailures.Value()
	if err := st.enqueue(postgresWriteJob{account: &accountSnapshot{
		key: "coverage-invalid-json-" + suffix, payload: []byte("{"),
	}}); err != nil {
		t.Fatal(err)
	}
	st.Flush()
	if got := metricPostgresFailures.Value(); got <= failuresBefore {
		t.Fatalf("invalid account snapshot did not report failure: before=%d after=%d", failuresBefore, got)
	}
	failuresBefore = metricPostgresFailures.Value()
	if err := st.enqueue(postgresWriteJob{charState: &postgresCharStateSnapshot{
		uid: stateUID, payload: []byte("{"),
	}}); err != nil {
		t.Fatal(err)
	}
	st.Flush()
	if got := metricPostgresFailures.Value(); got <= failuresBefore {
		t.Fatalf("invalid character snapshot did not report failure: before=%d after=%d", failuresBefore, got)
	}
}

func TestPostgresPersistLoopHandlesClosedQueuesAndOverflowBeforePendingJobs(t *testing.T) {
	t.Run("account batch stops on closed queue", func(t *testing.T) {
		store := &PostgresStore{
			writeQueue:       make(chan postgresWriteJob, 1),
			latestAccountSeq: map[string]uint64{"stale": 2},
		}
		store.writeQueue <- postgresWriteJob{seq: 1, account: &accountSnapshot{key: "stale"}}
		close(store.writeQueue)
		store.persistLoop()
	})

	t.Run("character batch stops on closed queue", func(t *testing.T) {
		store := &PostgresStore{
			writeQueue:     make(chan postgresWriteJob, 1),
			latestStateSeq: map[string]uint64{"stale-uid": 2},
		}
		store.writeQueue <- postgresWriteJob{
			seq: 1, charState: &postgresCharStateSnapshot{uid: "stale-uid"},
		}
		close(store.writeQueue)
		store.persistLoop()
	})

	t.Run("older overflow runs before pending barrier", func(t *testing.T) {
		order := make([]string, 0, 2)
		store := &PostgresStore{
			writeQueue:       make(chan postgresWriteJob, 2),
			latestAccountSeq: map[string]uint64{"stale": 4},
			overflowRuns: map[string]postgresWriteJob{
				"older": {seq: 2, label: "older overflow", run: func() error {
					order = append(order, "overflow")
					return nil
				}},
			},
		}
		pendingDone := make(chan struct{})
		store.writeQueue <- postgresWriteJob{seq: 1, account: &accountSnapshot{key: "stale"}}
		store.writeQueue <- postgresWriteJob{seq: 3, label: "pending barrier", done: pendingDone, run: func() error {
			order = append(order, "pending")
			return nil
		}}
		close(store.writeQueue)
		store.persistLoop()
		select {
		case <-pendingDone:
		default:
			t.Fatal("pending job barrier did not complete")
		}
		if got := strings.Join(order, ","); got != "overflow,pending" {
			t.Fatalf("job order=%q, want older overflow before pending job", got)
		}
	})
}
