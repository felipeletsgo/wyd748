package game

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

type waterRewardPostgresStore struct {
	*store.PostgresStore
	conn            *pgx.Conn
	rejectNext      atomic.Bool
	loseNextReceipt atomic.Bool
}

var errWaterPickupReceiptLost = errors.New("Water pickup acknowledgement lost after commit")

func (s *waterRewardPostgresStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if s.rejectNext.Swap(false) {
		// The real transaction changes the account and the target row before
		// the sorted, invalid key forces rollback of both.
		keys = append(slices.Clone(keys), store.InstanceParticipant{Channel: 1, RuntimeID: strings.Repeat("z", 161)})
	}
	if err := s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...); err != nil {
		return err
	}
	if !s.loseNextReceipt.Swap(false) {
		return nil
	}
	// The fixture uses a fresh PostgreSQL cluster. The updated account's xmin
	// identifies the transaction that committed both the item and the claim.
	var xid string
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.conn.QueryRow(ctx, `SELECT xmin::text FROM accounts WHERE name_key=lower($1)`, accounts[0].Name).Scan(&xid); err != nil {
		return err
	}
	return &store.UnresolvedCommitError{XID: xid, Cause: errWaterPickupReceiptLost}
}

type waterClaimFixture struct {
	world         *World
	room          *ItemInstance
	clock         *fakeClock
	backend       *waterRewardPostgresStore
	reloadAccount func() *model.Account
	newWorld      func() *World
	dropIn        func(*World) *GroundItem
}

func newWaterClaimFixture(t *testing.T) waterClaimFixture {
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
	t.Cleanup(func() { _ = conn.Close(ctx) })
	backend := &waterRewardPostgresStore{PostgresStore: pg, conn: conn}
	fixture, _, _, _, clock := instanceTestWorld()
	config := instanceTestRule().Instance
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	name, runtimeID := "wr"+uid[:9], config.ID+":"+uid[:9]
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, `DELETE FROM instance_runtime_state WHERE channel=1 AND runtime_id=$1`, runtimeID); err != nil {
			t.Error(err)
		}
		if _, err := conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, name); err != nil {
			t.Error(err)
		}
	})
	account := newShutdownAccount(name)
	account.PasswordHash = "water-reward-test-hash"
	account.Chars[0].UID = uid
	claimPlayers(fixture)
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		item, err := materializeItem(model.Item{Index: 100})
		if err != nil {
			t.Fatal(err)
		}
		account.Chars[0].Inv[slot] = item
	}
	if err := pg.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	reloadAccount := func() *model.Account {
		saved, err := pg.LoadAccount(name)
		if err != nil || saved == nil {
			t.Fatalf("load Water account: %v", err)
		}
		return saved
	}
	newWorld := func() *World {
		w := newZoneTestWorld()
		w.store, w.clock = backend, clock
		w.volatiles, w.items, w.npcs = fixture.volatiles, fixture.items, fixture.npcs
		w.itemInstances = make(map[string]*ItemInstance)
		w.nightmarePartyRuns = make(map[string]int)
		w.accountSessions = make(map[string]*net.Session)
		claimPlayers(w)
		if err := w.restoreInstanceState(); err != nil {
			t.Fatal(err)
		}
		w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, backend, 1, 4))
		return w
	}
	dropIn := func(w *World) *GroundItem {
		var result *GroundItem
		for _, item := range w.groundItems {
			if item.OwnerUID == uid {
				if result != nil {
					t.Fatal("restored more than one Water scroll")
				}
				result = item
			}
		}
		return result
	}
	w := newWorld()
	player := addShutdownPlayer(w, 1, reloadAccount())
	settleWrites(w)
	player.X, player.Y = config.X, config.Y
	claimCriticalTestPlayers(t, w, player)
	settleWrites(w)
	inst := &ItemInstance{RuntimeID: runtimeID, Config: *config, LeaderID: player.ID,
		MemberIDs: []uint16{player.ID}, HardDeadline: clock.Now().Add(2 * time.Minute)}
	w.itemInstances[runtimeID] = inst
	w.setPlayerInstanceIndex(player.ID, runtimeID)
	settleWrites(w)
	keys := []store.InstanceParticipant{{Channel: 1, RuntimeID: runtimeID}}
	if err := pg.SaveCriticalInstanceRows(w.instanceStateSnapshot(), keys); err != nil {
		t.Fatal(err)
	}
	return waterClaimFixture{w, inst, clock, backend, reloadAccount, newWorld, dropIn}
}

func TestWaterGroundRewardCommitAndPickupPostgres(t *testing.T) {
	f := newWaterClaimFixture(t)
	w, inst, clock, backend := f.world, f.room, f.clock, f.backend
	reloadAccount, newWorld, dropIn := f.reloadAccount, f.newWorld, f.dropIn
	runtimeID, pg := inst.RuntimeID, backend.PostgresStore
	backend.rejectNext.Store(true)
	if err := w.queueCriticalInstanceReward(inst, clock.Now()); err != nil {
		t.Fatal(err)
	}
	result := awaitCriticalResult(t, w.criticalWrites.queue)
	if !store.IsWriteRejected(result.err) {
		t.Fatalf("grant rollback was not certified: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	beforeCommit := newWorld()
	if inst.RewardGranted || dropIn(w) != nil || dropIn(beforeCommit) != nil ||
		beforeCommit.itemInstances[runtimeID] == nil || beforeCommit.itemInstances[runtimeID].RewardGranted {
		t.Fatal("rolled-back grant left a reward or completed room")
	}

	if err := w.queueCriticalInstanceReward(inst, clock.Now()); err != nil {
		t.Fatal(err)
	}
	result = awaitCriticalResult(t, w.criticalWrites.queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	original := dropIn(w)
	if original == nil || !original.criticalReserved() || inst.RewardGranted ||
		reloadAccount().Chars[0].Inv[0].Index != 100 {
		t.Fatal("grant exposed live effects before acknowledgement")
	}
	// Leave the committed reply unapplied to simulate process loss.
	restarted := newWorld()
	private := dropIn(restarted)
	if private == nil || private.Item != original.Item || private.InstanceID != runtimeID ||
		!private.Expire.Equal(original.Expire) || !private.ProtectedUntil.Equal(original.ProtectedUntil) {
		t.Fatal("restart failed to reconstruct exactly the committed private scroll")
	}
	clock.Advance(10 * time.Second)
	restarted.tickItemInstances(clock.Now())
	result = awaitCriticalResult(t, restarted.criticalWrites.queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	restarted.applyCriticalCompletion(result)
	released := dropIn(restarted)
	if restarted.itemInstances[runtimeID] != nil || released == nil || released.InstanceID != "" {
		t.Fatal("room exit did not release the uncollected scroll")
	}
	publicWorld := newWorld()
	public := dropIn(publicWorld)
	if public == nil || public.Item != original.Item || public.InstanceID != "" || publicWorld.itemInstances[runtimeID] != nil {
		t.Fatal("restart did not recover the public scroll separately from the closed room")
	}
	if publicWorld.nextItemInstanceRuntimeID(&model.VolatileInstance{ID: runtimeID}) == runtimeID {
		t.Fatal("a new room could reuse the runtime ID of the outstanding claim")
	}

	account := reloadAccount()
	account.Chars[0].Inv[0] = model.Item{}
	if err := pg.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	picker := addShutdownPlayer(publicWorld, 1, reloadAccount())
	picker.X, picker.Y = public.X, public.Y
	claimCriticalTestPlayers(t, publicWorld, picker)
	pickup := getItemPacket(public.ID)
	backend.rejectNext.Store(true)
	publicWorld.onGetItem(picker.Session, pickup)
	result = awaitCriticalResult(t, publicWorld.criticalWrites.queue)
	if !store.IsWriteRejected(result.err) {
		t.Fatalf("pickup rollback was not certified: %v", result.err)
	}
	publicWorld.applyCriticalCompletion(result)
	if public.criticalReserved() || picker.Char.Inv[0].Index != 0 ||
		reloadAccount().Chars[0].Inv[0].Index != 0 || dropIn(newWorld()) == nil {
		t.Fatal("rolled-back pickup consumed the claim or wrote the item")
	}
	publicWorld.onGetItem(picker.Session, pickup)
	result = awaitCriticalResult(t, publicWorld.criticalWrites.queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if !public.criticalReserved() || picker.Char.Inv[0].Index != 0 ||
		reloadAccount().Chars[0].Inv[0] != original.Item || dropIn(newWorld()) != nil {
		t.Fatal("committed pickup did not atomically replace the claim with the same inventory item")
	}
	publicWorld.applyCriticalCompletion(result)
	publicWorld.onGetItem(picker.Session, pickup)
	if picker.Char.Inv[0] != original.Item || dropIn(publicWorld) != nil || publicWorld.criticalPlayerReserved(picker) {
		t.Fatal("repeat pickup changed the committed inventory or reserved another write")
	}
}

func TestWaterPickupSharedQuarantineAfterCommittedLostReceiptPostgres(t *testing.T) {
	f := newWaterClaimFixture(t)
	w, backend := f.world, f.backend
	if err := w.queueCriticalInstanceReward(f.room, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	queue := w.criticalWrites.queue
	grant := awaitCriticalResult(t, queue)
	if grant.err != nil {
		t.Fatal(grant.err)
	}
	w.applyCriticalCompletion(grant)
	drop := f.dropIn(w)
	if drop == nil {
		t.Fatal("missing Water scroll fixture")
	}
	owner := w.playersByID[f.room.LeaderID]
	owner.Char.Inv[0] = model.Item{}
	if err := backend.SaveAccount(owner.Account); err != nil {
		t.Fatal(err)
	}
	owner.X, owner.Y = drop.X, drop.Y
	w.updatePlayerSpatial(owner)
	drainPlayerPackets(owner)
	w.channel = 1
	w.commands = make(chan command, 1)

	backend.loseNextReceipt.Store(true)
	pickup := getItemPacket(drop.ID)
	w.onGetItem(owner.Session, pickup)
	result := awaitCriticalResult(t, queue)
	var unresolved *store.UnresolvedCommitError
	if !errors.As(result.err, &unresolved) || !errors.Is(result.err, errWaterPickupReceiptLost) ||
		owner.Char.Inv[0].Index != 0 || owner.Session.QueuedPacketsForTest() != 0 {
		t.Fatalf("the unacknowledged pickup published success or missed the committed fault: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	roomID := f.room.RuntimeID
	if !owner.PersistencePoisoned || !w.criticalAccountReserved(owner.Account.Name) || !w.criticalInstanceRuntimeReserved(roomID) ||
		w.criticalInstanceWholeReserved() || w.shuttingDown || !drop.criticalReserved() || f.dropIn(w) != drop {
		t.Fatal("unknown pickup did not isolate the account, scroll and exact runtime")
	}

	recheck := &persistenceRecoveryRequest{ctx: t.Context(), actor: "operator",
		command:   &control.PersistenceRecheckCommand{Version: 1, OperationID: "water-receipt-001", Reason: "review committed pickup"},
		authorize: func() bool { return true }, reply: make(chan control.PersistenceRecheckResult, 1)}
	w.handle(command{recovery: recheck})
	reply := <-recheck.reply
	status := reply.Status.Quarantined
	if reply.Code != "nothing_to_check" || reply.Started != 0 || len(status) != 1 || status[0].ID != result.id ||
		status[0].Channel != w.channel || !status[0].Shared || status[0].Checkable {
		t.Fatalf("staff must see the shared operation without admitting an account-only recheck: %+v", reply)
	}
	final, err := backend.TransactionStatus(unresolved.XID)
	if err != nil || final != "committed" {
		t.Fatalf("PostgreSQL transaction outcome=%q: %v", final, err)
	}
	if w.releaseVerifiedQuarantine(result.id, final) || !w.criticalAccountReserved(owner.Account.Name) ||
		!w.criticalInstanceRuntimeReserved(roomID) || !drop.criticalReserved() {
		t.Fatal("the verified outcome released shared reservations in the live world")
	}
	w.onGetItem(owner.Session, pickup)
	if len(queue.pending) != 1 || owner.Char.Inv[0].Index != 0 || owner.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("a repeated pickup changed the held state")
	}

	restored := f.newWorld()
	saved := f.reloadAccount()
	if f.dropIn(restored) != nil || restored.itemInstances[roomID] == nil || restored.waterGroundRewards[roomID].Item.Index != 0 ||
		saved.Chars[0].Inv[0] != drop.Item {
		t.Fatal("restoration did not retain the committed item and consume its ground claim")
	}
	count := 0
	for _, item := range saved.Chars[0].Inv {
		if item.UID == drop.Item.UID {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one copy of the committed scroll, found %d", count)
	}
}

func TestDelayedWaterClaimPostgres(t *testing.T) {
	f := newWaterClaimFixture(t)
	w, clock := f.world, f.clock
	id := f.room.RuntimeID
	settle := func(world *World) {
		t.Helper()
		q := world.criticalWrites.queue
		if len(q.pending) != 1 {
			t.Fatalf("expected one pending operation, got %d", len(q.pending))
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		world.applyCriticalCompletion(result)
		if world.shuttingDown {
			t.Fatal("completion stopped world")
		}
	}
	start := clock.Now()
	if err := w.queueCriticalInstanceReward(f.room, start); err != nil {
		t.Fatal(err)
	}
	reserved := f.dropIn(w)
	if reserved == nil || !reserved.criticalReserved() {
		t.Fatal("missing private reservation")
	}
	scroll := reserved.Item
	clock.Advance(25 * time.Second)
	published := clock.Now()
	settle(w)
	check := func(world *World, space string) *GroundItem {
		t.Helper()
		g := f.dropIn(world)
		if g == nil || g.criticalReserved() || g.InstanceID != space || g.Item != scroll ||
			!g.ProtectedUntil.Equal(published.Add(time.Minute)) || !g.Expire.Equal(start.Add(2*time.Minute)) {
			t.Fatalf("wrong claim in %q: %+v", space, g)
		}
		return g
	}
	check(w, id)
	w.flushInstanceStateIfDirty()
	settle(w)
	clock.Advance(4 * time.Second)
	restored := f.newWorld()
	private := check(restored, id)
	restored.publishItemSpawn(private)
	check(restored, id)
	if room := restored.itemInstances[id]; room == nil || !room.ExitAt.Equal(published.Add(10*time.Second)) {
		t.Fatal("reload changed exit deadline")
	}
	clock.Advance(6 * time.Second)
	restored.tickItemInstances(clock.Now())
	settle(restored)
	check(restored, "")
	public := f.newWorld()
	drop := check(public, "")
	other := newShutdownAccount("wp" + scroll.UID[:9])
	other.PasswordHash = "water-reward-test-hash"
	if err := f.backend.CreateAccount(other); err != nil {
		t.Fatal(err)
	}
	defer func() {
		conn, err := pgx.Connect(context.Background(), os.Getenv("WYD_TEST_POSTGRES_URL"))
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close(context.Background())
		if _, err = conn.Exec(context.Background(), "DELETE FROM accounts WHERE name_key=lower($1)", other.Name); err != nil {
			t.Error(err)
		}
	}()
	picker := addShutdownPlayer(public, 2, other)
	picker.X, picker.Y = drop.X, drop.Y
	claimCriticalTestPlayers(t, public, picker)
	pkt := getItemPacket(drop.ID)
	clock.Advance(50*time.Second - time.Millisecond)
	public.onGetItem(picker.Session, pkt)
	if len(public.criticalWrites.queue.pending) != 0 || picker.Char.Inv[0].Index != 0 || drop.criticalReserved() {
		t.Fatal("competing pickup before cutoff")
	}
	clock.Advance(time.Millisecond)
	public.onGetItem(picker.Session, pkt)
	if !drop.criticalReserved() || picker.Char.Inv[0].Index != 0 {
		t.Fatal("missing held pickup at cutoff")
	}
	settle(public)
	saved, err := f.backend.LoadAccount(other.Name)
	if err != nil || saved == nil || saved.Chars[0].Inv[0] != scroll || picker.Char.Inv[0] != scroll || f.dropIn(f.newWorld()) != nil {
		t.Fatal("pickup did not atomically consume claim", err)
	}
}
