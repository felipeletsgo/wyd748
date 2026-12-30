package game

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

type instanceIsolationStore struct {
	*store.PostgresStore
	failed  store.InstanceParticipant
	failure error
	entered chan []store.InstanceParticipant
	release <-chan struct{}
}

func (s *instanceIsolationStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if slices.Contains(keys, s.failed) {
		return s.failure
	}
	if s.release != nil {
		s.entered <- slices.Clone(keys)
		<-s.release
	}
	return s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...)
}

func newInstanceIsolationCluster(t *testing.T, suffix string) (*ChannelCluster, *instanceIsolationStore, *pgx.Conn) {
	t.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	failed := store.InstanceParticipant{Channel: 1, RuntimeID: "water-sd-failed-" + suffix}
	backend := &instanceIsolationStore{
		PostgresStore: pg, failed: failed, failure: errors.New("injected unknown runtime outcome"),
		entered: make(chan []store.InstanceParticipant, 8),
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, `DELETE FROM instance_runtime_state WHERE runtime_id=ANY($1)`,
			[]string{failed.RuntimeID, "water-sd-healthy-" + suffix})
		_, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key LIKE $1`, "sd"+suffix+"%")
		_ = conn.Close(ctx)
	})
	cluster, err := NewChannelCluster(backend)
	if err != nil {
		t.Fatal(err)
	}
	cluster.owner = newCriticalPersistenceOwner(newCriticalTestQueue(t, backend, 1, 8))
	for _, channel := range []byte{1, 2} {
		w := newZoneTestWorld()
		w.store, w.channel, w.criticalWrites = backend, channel, cluster.owner
		w.accountSessions = make(map[string]*net.Session)
		claimPlayers(w)
		if err := cluster.attach(w); err != nil {
			t.Fatal(err)
		}
	}
	return cluster, backend, conn
}

func seedInstanceIsolationPlayer(t *testing.T, w *World, backend *instanceIsolationStore, id uint16, name, runtime string) (*Player, *ItemInstance) {
	t.Helper()
	account := newShutdownAccount(name)
	account.PasswordHash = "sd-test-hash"
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	account.Chars[0].UID = uid
	claimPlayers(w)
	if err := backend.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	p := addShutdownPlayer(w, id, account)
	settleWrites(w)
	claimCriticalTestPlayers(t, w, p)
	settleWrites(w)
	if runtime == "" {
		return p, nil
	}
	if w.itemInstances == nil {
		w.itemInstances = make(map[string]*ItemInstance)
	}
	room := &ItemInstance{RuntimeID: runtime, Config: model.VolatileInstance{ID: runtime},
		MemberIDs: []uint16{id}, LeaderID: id, CurrentStage: 1}
	w.itemInstances[runtime] = room
	w.setPlayerInstanceIndex(id, runtime)
	settleWrites(w)
	key := store.InstanceParticipant{Channel: w.channel, RuntimeID: runtime}
	snapshot := w.persistedChannelInstances(w.instanceStateSnapshot())
	settleWrites(w)
	if err := backend.PostgresStore.SaveCriticalInstanceRows(snapshot, []store.InstanceParticipant{key}); err != nil {
		t.Fatal(err)
	}
	w.mergeCommittedChannelInstances(snapshot, []store.InstanceParticipant{key})
	settleWrites(w)
	return p, room
}

func quarantineInstanceIsolationRow(t *testing.T, w *World, backend *instanceIsolationStore) {
	t.Helper()
	w.cluster.enter(w)
	settleWrites(w)
	_, err := w.criticalWrites.submit(criticalWrite{
		instances: w.instanceStateSnapshot(), instanceKeys: []store.InstanceParticipant{backend.failed},
	}, func(result criticalPersistenceResult) error { return result.err })
	settleWrites(w)
	if err != nil {
		t.Fatal(err)
	}
	result := awaitCriticalResult(t, w.criticalWrites.queue)
	w.applyCriticalCompletion(result)
	settleWrites(w)
	if !errors.Is(result.err, backend.failure) || !w.criticalInstanceRuntimeReserved(backend.failed.RuntimeID) ||
		w.shuttingDown || w.criticalInstanceWholeReserved() {
		t.Fatal("fixture failed to quarantine just the selected row")
	}
}

func TestShutdownPersistsHealthyRuntimeRowsAfterOtherRuntimeQuarantinesPostgres(t *testing.T) {
	const suffix = "sdone"
	cluster, backend, conn := newInstanceIsolationCluster(t, suffix)
	one, two := cluster.worlds[0], cluster.worlds[1]
	_, fenced := seedInstanceIsolationPlayer(t, one, backend, 1, "sd"+suffix+"f", backend.failed.RuntimeID)
	_, local := seedInstanceIsolationPlayer(t, one, backend, 2, "sd"+suffix+"l", "water-sd-healthy-"+suffix)
	_, peer := seedInstanceIsolationPlayer(t, two, backend, 1, "sd"+suffix+"p", backend.failed.RuntimeID)
	quarantineInstanceIsolationRow(t, one, backend)
	for _, room := range []*ItemInstance{fenced, local, peer} {
		room.CurrentStage++
	}
	one.markInstanceRuntimeDirty(fenced.RuntimeID)
	one.markInstanceRuntimeDirty(local.RuntimeID)
	two.markInstanceRuntimeDirty(peer.RuntimeID)

	for _, w := range []*World{one, two} {
		cluster.enter(w)
		done := make(chan error, 1)
		w.handle(command{shutdown: done})
		if err := <-done; !errors.Is(err, backend.failure) {
			t.Fatalf("channel %d did not report the quarantine: %v", w.channel, err)
		}
	}
	for _, tc := range []struct {
		channel byte
		id      string
		stage   int
	}{{1, fenced.RuntimeID, 1}, {1, local.RuntimeID, 2}, {2, peer.RuntimeID, 2}} {
		var stage int
		err := conn.QueryRow(context.Background(), `SELECT (payload->>'currentStage')::int
			FROM instance_runtime_state WHERE channel=$1 AND runtime_id=$2`, int16(tc.channel), tc.id).Scan(&stage)
		if err != nil || stage != tc.stage {
			t.Errorf("channel %d runtime %q stage = %d, want %d: %v", tc.channel, tc.id, stage, tc.stage, err)
		}
	}
	if len(one.instanceDirtyRuntimes) != 1 || one.instanceDirtyRuntimes[fenced.RuntimeID] == 0 ||
		len(two.instanceDirtyRuntimes) != 0 {
		t.Fatal("shutdown failed to clear only the committed rows")
	}
}

func TestShutdownKeepsWholeInstanceDirtFencedPostgres(t *testing.T) {
	const suffix = "sdall"
	cluster, backend, conn := newInstanceIsolationCluster(t, suffix)
	w := cluster.worlds[0]
	_, room := seedInstanceIsolationPlayer(t, w, backend, 1, "sd"+suffix+"h", "water-sd-healthy-"+suffix)
	quarantineInstanceIsolationRow(t, w, backend)
	room.CurrentStage++
	w.markInstanceRuntimeDirty(room.RuntimeID)
	w.markInstanceStateDirty()
	done := make(chan error, 1)
	w.handle(command{shutdown: done})
	if err := <-done; !errors.Is(err, backend.failure) || !errors.Is(err, errCriticalPersistenceBusy) {
		t.Fatalf("whole instance dirt escaped the quarantine: %v", err)
	}
	var stage int
	err := conn.QueryRow(context.Background(), `SELECT (payload->>'currentStage')::int
		FROM instance_runtime_state WHERE channel=1 AND runtime_id=$1`, room.RuntimeID).Scan(&stage)
	if err != nil || stage != 1 || !w.instanceStateDirty || len(w.instanceDirtyRuntimes) != 1 {
		t.Fatalf("whole instance dirt was partially written or cleared: stage=%d err=%v", stage, err)
	}
}

func TestDisconnectFencesOnlyItsOwnRuntimeRowsPostgres(t *testing.T) {
	const suffix = "sdtwo"
	cluster, backend, conn := newInstanceIsolationCluster(t, suffix)
	one, two := cluster.worlds[0], cluster.worlds[1]
	fenced, fencedRoom := seedInstanceIsolationPlayer(t, one, backend, 1, "sd"+suffix+"f", backend.failed.RuntimeID)
	public, _ := seedInstanceIsolationPlayer(t, one, backend, 2, "sd"+suffix+"u", "")
	peer, peerRoom := seedInstanceIsolationPlayer(t, two, backend, 1, "sd"+suffix+"p", backend.failed.RuntimeID)
	quarantineInstanceIsolationRow(t, one, backend)
	queue := cluster.owner.queue
	for _, p := range []*Player{fenced, public} {
		one.handle(command{s: p.Session})
		one.applyCriticalCompletion(awaitCriticalResult(t, queue))
	}
	if one.players[public.Session] != nil || one.accountSessions[accountSessionKey(public.Account.Name)] != nil {
		t.Error("public disconnect kept ownership behind an unrelated row")
	}
	if one.players[fenced.Session] != fenced || !itemInstanceHasMember(fencedRoom, fenced.ID) {
		t.Fatal("disconnect removed a member whose runtime is quarantined")
	}

	gate, release := criticalGate(t)
	defer release()
	backend.release = gate
	cluster.enter(two)
	two.handle(command{s: peer.Session})
	two.applyCriticalCompletion(awaitCriticalResult(t, queue))
	select {
	case keys := <-backend.entered:
		if !slices.Equal(keys, []store.InstanceParticipant{{Channel: 2, RuntimeID: peerRoom.RuntimeID}}) {
			t.Fatalf("disconnect declared wrong participant keys: %v", keys)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("independent channel did not start a membership write")
	}
	if two.players[peer.Session] != peer || two.accountSessions[accountSessionKey(peer.Account.Name)] != peer.Session ||
		!itemInstanceHasMember(peerRoom, peer.ID) {
		t.Fatal("disconnect released membership or ownership before the write committed")
	}
	two.handle(command{s: peer.Session})
	release()
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	two.applyCriticalCompletion(result)
	if two.players[peer.Session] != nil || itemInstanceHasMember(peerRoom, peer.ID) ||
		!two.claimAccountSession(net.NewTestSession(9, 8), peer.Account.Name) || len(backend.entered) != 0 {
		t.Fatal("covering commit did not release ownership exactly once")
	}
	var members, leader string
	if err := conn.QueryRow(context.Background(), `SELECT payload->>'memberCharacterUids', payload->>'leaderCharacterUid'
		FROM instance_runtime_state WHERE channel=2 AND runtime_id=$1`, peerRoom.RuntimeID).Scan(&members, &leader); err != nil ||
		!strings.Contains(members, peer.Char.UID) || leader != peer.Char.UID {
		t.Fatalf("durable resumable membership was lost: %v", err)
	}
}

func TestDisconnectRetainsMembershipAfterFailedRuntimeWritePostgres(t *testing.T) {
	for _, scenario := range []struct {
		suffix   string
		failure  error
		reserved bool
	}{
		{"sdreject", store.RejectUnsentWrite("injected certified rejection"), false},
		{"sdunknown", errors.New("injected unknown membership outcome"), true},
	} {
		t.Run(scenario.suffix, func(t *testing.T) {
			cluster, backend, conn := newInstanceIsolationCluster(t, scenario.suffix)
			w := cluster.worlds[0]
			p, room := seedInstanceIsolationPlayer(t, w, backend, 1, "sd"+scenario.suffix+"m", backend.failed.RuntimeID)
			public, _ := seedInstanceIsolationPlayer(t, w, backend, 2, "sd"+scenario.suffix+"p", "")
			backend.failure = scenario.failure
			cluster.enter(w)
			queue := cluster.owner.queue
			w.handle(command{s: p.Session})
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			result := awaitCriticalResult(t, queue)
			if !errors.Is(result.err, scenario.failure) {
				t.Fatalf("instance write did not fail as requested: %v", result.err)
			}
			w.applyCriticalCompletion(result)
			w.handle(command{s: public.Session})
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			if w.players[p.Session] != p || !itemInstanceHasMember(room, p.ID) ||
				w.claimAccountSession(net.NewTestSession(10, 8), p.Account.Name) ||
				w.criticalInstanceRuntimeReserved(room.RuntimeID) != scenario.reserved ||
				w.players[public.Session] != nil || w.shuttingDown || len(queue.pending) != queue.quarantined {
				t.Fatal("failed disconnect published, replayed, or blocked the unrelated account")
			}
			var version int64
			err := conn.QueryRow(context.Background(), `SELECT version FROM instance_runtime_state
				WHERE channel=1 AND runtime_id=$1`, room.RuntimeID).Scan(&version)
			if err != nil || version != 1 {
				t.Fatalf("failed instance write changed PostgreSQL: version=%d err=%v", version, err)
			}
		})
	}
}
