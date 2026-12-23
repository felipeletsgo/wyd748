package game

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func openHellGateFixture(t *testing.T, ctx context.Context, url string) *pgx.Conn {
	t.Helper()
	// Bootstrap without fencing either channel before the occupancy check.
	bootstrap, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	bootstrap.Close()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	return conn
}

func hellGateChannelsOccupied(ctx context.Context, conn *pgx.Conn, channel, peerChannel byte) (bool, error) {
	var occupied bool
	err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM instance_channel_state WHERE channel IN ($1,$2))
		OR EXISTS(SELECT 1 FROM instance_runtime_state WHERE channel IN ($1,$2))`, int16(channel), int16(peerChannel)).Scan(&occupied)
	return occupied, err
}

func TestHellGateRewardSurvivesReplacementAndSettlesOncePostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	const channel byte = 241
	const peerChannel byte = 242
	conn := openHellGateFixture(t, ctx, url)
	if occupied, err := hellGateChannelsOccupied(ctx, conn, channel, peerChannel); err != nil || occupied {
		t.Fatalf("fixture channels %d/%d unavailable: occupied=%t err=%v", channel, peerChannel, occupied, err)
	}
	open := func() (*store.PostgresStore, *AccountLeases) {
		t.Helper()
		backend, err := store.NewPostgresStore(ctx, store.PostgresConfig{
			URL: url, MaxConns: 3, FenceGameInstance: true, FenceChannel: channel,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(backend.Close)
		leases, err := NewAccountLeases(backend)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = backend.ReleaseProcessLeases(leases.Process()) })
		return backend, leases
	}
	attach := func(w *World, backend *store.PostgresStore, leases *AccountLeases) *criticalPersistence {
		t.Helper()
		cluster, err := NewChannelCluster(backend)
		if err != nil {
			t.Fatal(err)
		}
		queue := newCriticalTestQueue(t, backend, 1, 4)
		cluster.owner = newCriticalPersistenceOwner(queue)
		w.store, w.channel, w.criticalWrites, w.leases = backend, channel, cluster.owner, leases
		w.nightmarePartyRuns = make(map[string]int)
		if err := cluster.attach(w); err != nil {
			t.Fatal(err)
		}
		return queue
	}
	newUID := func() string {
		t.Helper()
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		return uid
	}
	claim := func(backend *store.PostgresStore, leases *AccountLeases, p *Player) {
		t.Helper()
		owner, err := backend.ClaimAccountLease(p.Account.Name, leases.Process(), channel, p.Session.ID, store.LeaseOrigin{})
		if err != nil || owner != "" {
			t.Fatalf("claim %q: owner=%q err=%v", p.Account.Name, owner, err)
		}
	}
	old, oldLeases := open()
	w, leader, member, _, clock := instanceTestWorld()
	queue := attach(w, old, oldLeases)
	for _, p := range []*Player{leader, member} {
		uid := newUID()
		p.Account.Name, p.Account.PasswordHash = "hg"+uid[:10], "test-hash"
		p.Char.Name, p.Char.UID = p.Account.Name, uid
		name := p.Account.Name
		t.Cleanup(func() { _, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, name) })
		if err := old.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		claim(old, oldLeases, p)
		p.Account.PersistenceLeaseSession = p.Session.ID
	}
	claimCriticalTestPlayers(t, w, leader, member)
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	delete(w.itemInstances, inst.RuntimeID)
	inst.RuntimeID += "-" + leader.Char.UID[:10]
	w.itemInstances[inst.RuntimeID] = inst
	w.rebuildPlayerInstanceIndex()
	w.mobsByID[900] = &Mob{ID: 900, HP: 1, InstanceID: inst.RuntimeID}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, `DELETE FROM instance_runtime_state WHERE runtime_id=$1 AND channel IN ($2,$3)`,
			inst.RuntimeID, int16(channel), int16(peerChannel))
		_, _ = conn.Exec(ctx, `DELETE FROM instance_channel_state WHERE channel=$1`, int16(channel))
	})
	expLeader, expMember := leader.Char.Exp, member.Char.Exp
	reward := inst.Config.HellGate.RewardEXP
	w.tickItemInstances(clock.Now())
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	if leader.Char.Exp != expLeader || member.Char.Exp != expMember || inst.RewardGranted {
		t.Fatal("checkpoint granted EXP before settlement")
	}
	checkpoint, err := old.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	local := checkpoint.Channels[channel]
	if local == nil || len(local.Instances) != 1 || len(local.Instances[0].HellGatePendingRewards) != 2 {
		t.Fatal("PostgreSQL did not retain both eligible characters in the checkpoint")
	}
	peerKey := store.InstanceParticipant{Channel: peerChannel, RuntimeID: inst.RuntimeID}
	peer := checkpoint.Clone()
	peer.Channels[peerChannel] = &model.InstanceStateSnapshot{Instances: []model.InstanceRuntimeState{
		{RuntimeID: inst.RuntimeID, ConfigID: "peer-sentinel", State: "entry"},
	}}
	if err := old.SaveCriticalInstanceRows(peer, []store.InstanceParticipant{peerKey}); err != nil {
		t.Fatal(err)
	}
	old.Flush()

	backend, leases := open()
	restart, restartClock := coverageRestoreWorld(nil, inst.Config)
	newQueue := attach(restart, backend, leases)
	if err := restart.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	if restored := restart.itemInstances[inst.RuntimeID]; restored == nil || len(restart.mobsByID) != 0 {
		t.Fatal("replacement did not restore the reward without combat actors")
	}
	loadAccount := func(name string) *model.Account {
		t.Helper()
		account, err := backend.LoadAccount(name)
		if err != nil || account == nil {
			t.Fatalf("load %q: %v", name, err)
		}
		return account
	}
	ack := func() error {
		t.Helper()
		result := awaitCriticalResult(t, newQueue)
		restart.applyCriticalCompletion(result)
		if restart.shuttingDown {
			t.Fatal("certified result put the replacement into maintenance")
		}
		return result.err
	}
	live := addShutdownPlayer(restart, 3, loadAccount(leader.Account.Name))
	claimCriticalTestPlayers(t, restart, live)
	live.Account.PersistenceLeaseSession = live.Session.ID
	// The stale account snapshot has no matching lease. PostgreSQL must
	// reject the transaction without losing the runtime or publishing EXP.
	restart.tickItemInstances(restartClock.Now())
	if err := ack(); !errors.Is(err, store.ErrAccountLeaseFenced) || !store.IsWriteRejected(err) {
		t.Fatalf("settlement without its lease: %v", err)
	}
	if live.Char.Exp != expLeader || loadAccount(live.Account.Name).Chars[0].Exp != expLeader ||
		restart.itemInstances[inst.RuntimeID].RewardGranted || len(restart.hellGateRewards) != 0 {
		t.Fatal("rejection published EXP or removed the pending defense")
	}
	claim(backend, leases, live)
	restart.tickItemInstances(restartClock.Now())
	if err := ack(); err != nil {
		t.Fatal(err)
	}
	if live.Char.Exp != expLeader+reward || len(restart.hellGateRewards) != 1 ||
		restart.hellGateRewards[0].CharacterUID != member.Char.UID {
		t.Fatal("retry did not pay the present character and retain the absent one")
	}
	// Drain connections terminated by startup. A transport error alone would
	// leave the generation guard on an instance-only write untested.
	for attempt := 0; attempt <= 3; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, time.Second)
		err := old.Ping(pingCtx)
		cancel()
		if err == nil {
			break
		}
		if attempt == 3 {
			t.Fatalf("reconnect previous pool: %v", err)
		}
	}
	if err := old.SaveCriticalInstanceRows(checkpoint,
		[]store.InstanceParticipant{{Channel: channel, RuntimeID: inst.RuntimeID}}); !errors.Is(err, store.ErrGameProcessFenced) || !store.IsWriteRejected(err) {
		t.Fatalf("replaced process could rewrite the reward checkpoint: %v", err)
	}
	returning := addShutdownPlayer(restart, 4, loadAccount(member.Account.Name))
	claimCriticalTestPlayers(t, restart, returning)
	claim(backend, leases, returning)
	returning.Account.PersistenceLeaseSession = returning.Session.ID
	if err := restart.deliverDeferredHellGateExperience(restartClock.Now()); err != nil {
		t.Fatal(err)
	}
	if err := ack(); err != nil {
		t.Fatal(err)
	}
	if returning.Char.Exp != expMember+reward || len(restart.hellGateRewards) != 0 {
		t.Fatal("deferred payment did not consume exactly one claim")
	}
	final, err := backend.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	local, peerRows := final.Channels[channel], final.Channels[peerChannel]
	if local == nil || len(local.HellGateRewards) != 0 || len(local.Instances) != 1 ||
		!local.Instances[0].RewardGranted || len(local.Instances[0].HellGatePendingRewards) != 0 ||
		peerRows == nil || len(peerRows.Instances) != 1 || peerRows.Instances[0].ConfigID != "peer-sentinel" ||
		loadAccount(live.Account.Name).Chars[0].Exp != expLeader+reward ||
		loadAccount(returning.Account.Name).Chars[0].Exp != expMember+reward {
		t.Fatal("persisted settlement changed the peer row, retained a claim, or paid the wrong EXP")
	}
	settled, settledClock := coverageRestoreWorld(nil, inst.Config)
	settledQueue := attach(settled, backend, leases)
	if err := settled.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	room := settled.itemInstances[inst.RuntimeID]
	if room == nil || !room.RewardGranted || !room.ExitAt.Equal(settledClock.Now().Add(10*time.Second)) ||
		len(settled.hellGateRewards) != 0 || len(settled.mobsByID) != 0 {
		t.Fatal("restart after settlement lost exit grace or restored paid claims or actors")
	}
	settled.tickItemInstances(settledClock.Now().Add(time.Second))
	if err := settled.deliverDeferredHellGateExperience(settledClock.Now()); err != nil || len(settledQueue.pending) != 0 {
		t.Fatalf("settled reward was queued again after restart: %v", err)
	}
}
