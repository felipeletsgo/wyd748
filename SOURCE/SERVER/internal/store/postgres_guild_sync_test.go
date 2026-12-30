package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

// W9 phase 3: versioned guild rows and change notifications.

func TestVersionedGuildWritesRejectStaleCopies(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	const a, b = 60011, 60012
	registry := func(fame uint32, withB bool) *model.GuildRegistry {
		r := &model.GuildRegistry{Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{{ID: a, Name: "W9A", Fame: fame}}}
		if withB {
			r.Guilds = append(r.Guilds, model.Guild{ID: b, Name: "W9B"})
		}
		return r
	}
	// A new guild expects no row.
	if err := writeGuildRows(ctx, tx, registry(1, false), []GuildParticipant{{GuildID: a, Version: -1}}); err != nil {
		t.Fatal(err)
	}
	if err := writeGuildRows(ctx, tx, registry(1, false), []GuildParticipant{{GuildID: a, Version: -1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("second creation of one guild: %v", err)
	}
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_rows WHERE guild_id=$1`, a).Scan(&version); err != nil || version != 1 {
		t.Fatalf("new row version %d err=%v", version, err)
	}
	if err := writeGuildRows(ctx, tx, registry(2, false), []GuildParticipant{{GuildID: a, Version: 1}}); err != nil {
		t.Fatalf("write with the read version: %v", err)
	}
	// Another process read version 1 too; its write is now stale.
	if err := writeGuildRows(ctx, tx, registry(9, false), []GuildParticipant{{GuildID: a, Version: 1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale write: %v", err)
	}
	if fame, _ := guildRowFame(t, tx, ctx, a); fame != 2 {
		t.Fatalf("stale write changed the row: fame %d", fame)
	}
	// A stale removal is refused; a current one removes the row.
	empty := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{}}
	if err := writeGuildRows(ctx, tx, empty, []GuildParticipant{{GuildID: a, Version: 1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale removal: %v", err)
	}
	if err := writeGuildRows(ctx, tx, empty, []GuildParticipant{{GuildID: a, Version: 2}}); err != nil {
		t.Fatalf("current removal: %v", err)
	}
	if _, present := guildRowFame(t, tx, ctx, a); present {
		t.Fatal("current removal kept the row")
	}
	// An absent guild that another process created is a conflict.
	if err := writeGuildRows(ctx, tx, registry(1, true), []GuildParticipant{{GuildID: b, Version: -1}}); err != nil {
		t.Fatal(err)
	}
	if err := writeGuildRows(ctx, tx, empty, []GuildParticipant{{GuildID: b, Version: -1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("absent copy of a created guild: %v", err)
	}
}

func TestGuildRowStatesAndNotifications(t *testing.T) {
	st, conn := instanceRowsStore(t)
	ctx := context.Background()
	const a = 4093
	cleanup := func() { _, _ = conn.Exec(ctx, `DELETE FROM guild_rows WHERE guild_id=$1`, a) }
	cleanup()
	t.Cleanup(cleanup)
	name := "w9-test/guild-writer"
	st.leaseProcess.Store(&name)
	st.EnableGuildRowSync()
	listenCtx, stop := context.WithCancel(ctx)
	defer stop()
	notified := make(chan []uint16, 4)
	go st.ListenGuildRows(listenCtx, "w9-test/guild-reader", func(ids []uint16) { notified <- ids })
	waitForGuildRowSubscription(t, notified)
	registry, err := st.LoadGuilds()
	if err != nil {
		t.Fatal(err)
	}
	if registry == nil {
		registry = &model.GuildRegistry{Version: model.GuildRegistryVersion}
	}
	headerRows, err := st.LoadGuildRowStates([]uint16{0})
	if err != nil || len(headerRows) > 1 {
		t.Fatalf("initial header: rows=%+v err=%v", headerRows, err)
	}
	var header GuildRowState
	if len(headerRows) == 1 {
		header = headerRows[0]
	}
	registry.Guilds = append(registry.Guilds, model.Guild{ID: a, Name: "W9Notify", Fame: 5,
		Members: []model.GuildMember{{Character: "W9NotifyLead", Account: "w9notify", Rank: model.GuildRankLeader}}})
	if err := st.SaveCriticalGameStateRows(registry, []GuildParticipant{{GuildID: a, Version: -1}}, nil, nil, "", nil); err != nil {
		t.Fatalf("guild write: %v", err)
	}
	select {
	case ids := <-notified:
		if len(ids) != 1 || ids[0] != a {
			t.Fatalf("notification ids %v", ids)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no guild row notification")
	}
	states, err := st.LoadGuildRowStates([]uint16{a, 4094, 0})
	if err != nil {
		t.Fatal(err)
	}
	found := map[uint16]GuildRowState{}
	for _, state := range states {
		found[state.GuildID] = state
	}
	if s := found[a]; !s.Present || s.Version != 1 || s.Guild.Fame != 5 {
		t.Fatalf("guild state %+v", s)
	}
	if s, ok := found[4094]; !ok || s.Present {
		t.Fatalf("missing guild state %+v", s)
	}
	if actual := found[0]; !reflect.DeepEqual(actual, header) {
		t.Fatalf("scoped guild write changed the header: before=%+v after=%+v", header, actual)
	}
	// The writer ignores its own notifications.
	selfNotified := make(chan []uint16, 1)
	go st.ListenGuildRows(listenCtx, name, func(ids []uint16) { selfNotified <- ids })
	waitForGuildRowSubscription(t, selfNotified)
	registry.Guilds[len(registry.Guilds)-1].Fame = 6
	if err := st.SaveCriticalGameStateRows(registry, []GuildParticipant{{GuildID: a, Version: 1}}, nil, nil, "", nil); err != nil {
		t.Fatalf("second guild write: %v", err)
	}
	<-notified
	select {
	case ids := <-selfNotified:
		t.Fatalf("writer received its own notification %v", ids)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestGuildRowListenerFiltersMalformedSelfAndOutOfRangeIDs(t *testing.T) {
	st, conn := instanceRowsStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	notifications := make(chan []uint16, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		st.ListenGuildRows(ctx, "w9-test/filter-reader", func(ids []uint16) { notifications <- ids })
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("guild row listener did not stop after cancellation")
		}
	})

	waitForGuildRowSubscription(t, notifications)
	if _, err := conn.Exec(context.Background(), `SELECT pg_notify($1,$2)`, guildRowsChannel, "other|*"); err != nil {
		t.Fatal(err)
	}
	select {
	case ids := <-notifications:
		if ids != nil {
			t.Fatalf("whole-registry notification IDs=%v, want nil", ids)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("listener did not receive the whole-registry notification")
	}

	for _, payload := range []string{"missing-separator", "w9-test/filter-reader|1,2"} {
		if _, err := conn.Exec(context.Background(), `SELECT pg_notify($1,$2)`, guildRowsChannel, payload); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case ids := <-notifications:
		t.Fatalf("malformed or self notification was delivered: %v", ids)
	case <-time.After(75 * time.Millisecond):
	}

	if _, err := conn.Exec(context.Background(), `SELECT pg_notify($1,$2)`, guildRowsChannel, "other|4,not-an-id,65536,5"); err != nil {
		t.Fatal(err)
	}
	select {
	case ids := <-notifications:
		if len(ids) != 2 || ids[0] != 4 || ids[1] != 5 {
			t.Fatalf("partial notification IDs=%v, want [4 5]", ids)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("listener did not deliver valid IDs from a partial notification")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("listener did not stop after cancellation")
	}
}

func TestGuildRowListenerReconnectRequestsWholeRegistryRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls, waits := 0, 0
	var updates [][]uint16
	listenGuildRows(ctx, "reader", func(ids []uint16) { updates = append(updates, ids) },
		func(gotCtx context.Context, self string, handle func([]uint16)) error {
			calls++
			if self != "reader" || gotCtx != ctx {
				t.Fatalf("listener arguments: self=%q same context=%t", self, gotCtx == ctx)
			}
			if calls == 1 {
				return errors.New("connection lost")
			}
			if len(updates) != 0 {
				t.Fatalf("reconciliation ran before the subscription succeeded: %v", updates)
			}
			handle(nil)
			cancel()
			return nil
		},
		func(gotCtx context.Context) {
			waits++
			if gotCtx != ctx {
				t.Error("retry wait received a different context")
			}
		})
	if calls != 2 || waits != 1 || len(updates) != 1 || updates[0] != nil {
		t.Fatalf("calls=%d waits=%d updates=%v", calls, waits, updates)
	}
}

func TestGuildRowListenerSkipsRetryAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls, waits := 0, 0
	listenGuildRows(ctx, "reader", func([]uint16) {},
		func(context.Context, string, func([]uint16)) error {
			calls++
			cancel()
			return errors.New("connection lost during shutdown")
		}, func(context.Context) { waits++ })
	if calls != 1 || waits != 0 {
		t.Fatalf("calls=%d waits=%d after cancellation", calls, waits)
	}
}

func TestGuildRowListenerRetryWaitHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waitGuildRowsRetry(ctx)
}

// W9 phase 5: a guild name taken by another process's commit refuses the
// second creation in the database.
func TestGuildNamesAreUniqueInTheDatabase(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	first := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: 4085, Name: "W9Same"}}}
	if err := writeGuildRows(ctx, tx, first, []GuildParticipant{{GuildID: 4085, Version: -1}}); err != nil {
		t.Fatal(err)
	}
	second := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: 4086, Name: "w9same"}}}
	if err := writeGuildRows(ctx, tx, second, []GuildParticipant{{GuildID: 4086, Version: -1}}); !isUniqueViolation(err) {
		t.Fatalf("second guild with one name: %v", err)
	}
}

func waitForGuildRowSubscription(t *testing.T, notifications <-chan []uint16) {
	t.Helper()
	select {
	case ids := <-notifications:
		if ids != nil {
			t.Fatalf("subscription should request every guild row: %v", ids)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("guild listener did not request reconciliation after subscribing")
	}
}

func TestGuildRowListenerReconcilesPeerWriteBeforeFirstSubscribePostgres(t *testing.T) {
	st, conn := instanceRowsStore(t)
	ctx := context.Background()
	const id = 4078
	cleanup := func() { _, _ = conn.Exec(ctx, `DELETE FROM guild_rows WHERE guild_id=$1`, id) }
	cleanup()
	t.Cleanup(cleanup)
	rows, err := st.LoadGuildRowStates([]uint16{id})
	if err != nil || len(rows) != 1 || rows[0].Present {
		t.Fatalf("reader did not start before guild creation: %+v err=%v", rows, err)
	}
	writer := "w9-test/guild-before-subscribe-writer"
	st.leaseProcess.Store(&writer)
	st.EnableGuildRowSync()
	registry := &model.GuildRegistry{Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{{ID: id, Name: "BeforeSub", Fame: 23,
			Members: []model.GuildMember{{Character: "BeforeSubLead", Account: "beforesub", Rank: model.GuildRankLeader}}}}}
	if err := st.SaveCriticalGameStateRows(registry, []GuildParticipant{{GuildID: id, Version: -1}}, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}

	listenCtx, cancel := context.WithCancel(ctx)
	updates := make(chan []uint16, 2)
	finishReconciliation := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		st.ListenGuildRows(listenCtx, "w9-test/guild-before-subscribe-reader", func(ids []uint16) {
			updates <- ids
			if ids == nil {
				select {
				case <-finishReconciliation:
				case <-listenCtx.Done():
				}
			}
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("guild listener did not stop")
		}
	})
	waitForGuildRowSubscription(t, updates)
	rows, err = st.LoadGuildRowStates(nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row.GuildID == id && row.Present && row.Version == 1 && row.Guild.Fame == 23 {
			found = true
		}
	}
	if !found {
		t.Fatal("initial reconciliation missed the committed row")
	}

	// A commit while the reconciliation callback is still running must
	// also arrive as a notification on the already-subscribed connection.
	registry.Guilds[0].Fame = 24
	if err := st.SaveCriticalGameStateRows(registry, []GuildParticipant{{GuildID: id, Version: 1}}, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	close(finishReconciliation)
	select {
	case ids := <-updates:
		if len(ids) != 1 || ids[0] != id {
			t.Fatalf("notification after subscription: %v", ids)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("commit during reconciliation did not reach the listener")
	}
}
