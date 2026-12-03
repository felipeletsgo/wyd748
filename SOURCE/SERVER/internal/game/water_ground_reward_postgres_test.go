package game

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

type waterRewardPostgresStore struct {
	*store.PostgresStore
	rejectNext atomic.Bool
}

func (s *waterRewardPostgresStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if s.rejectNext.Swap(false) {
		// The real transaction changes the account and the target row before
		// the sorted, invalid key forces rollback of both.
		keys = append(slices.Clone(keys), store.InstanceParticipant{Channel: 1, RuntimeID: strings.Repeat("z", 161)})
	}
	return s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...)
}

func TestWaterGroundRewardCommitAndPickupPostgres(t *testing.T) {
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
	backend := &waterRewardPostgresStore{PostgresStore: pg}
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
	player.X, player.Y = config.X, config.Y
	claimCriticalTestPlayers(t, w, player)
	inst := &ItemInstance{RuntimeID: runtimeID, Config: *config, LeaderID: player.ID,
		MemberIDs: []uint16{player.ID}, HardDeadline: clock.Now().Add(2 * time.Minute)}
	w.itemInstances[runtimeID] = inst
	w.setPlayerInstanceIndex(player.ID, runtimeID)
	keys := []store.InstanceParticipant{{Channel: 1, RuntimeID: runtimeID}}
	if err := pg.SaveCriticalInstanceRows(w.instanceStateSnapshot(), keys); err != nil {
		t.Fatal(err)
	}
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

	account = reloadAccount()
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
