package game

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// Hold the actual certified adapter at its worker boundary. The optional
// foreign item injects a durable-ledger conflict into the detached proposal,
// never the actor's retained account. All transaction outcomes come from PG.
type criticalHeldPostgresStore struct {
	*store.PostgresStore
	entered  chan criticalWrite
	release  <-chan struct{}
	foreign  model.Item
	attempts int
}

func (s *criticalHeldPostgresStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	s.attempts++
	s.entered <- criticalWrite{accounts: accountStateSnapshotsForTest(accounts)}
	<-s.release
	if s.attempts == 1 && s.foreign.Index != 0 {
		accounts[0].Chars[0].Inv[0] = s.foreign
	}
	return s.PostgresStore.SaveCriticalAccounts(accounts...)
}

func accountStateSnapshotsForTest(accounts []*model.Account) []*model.Account {
	snapshots := make([]*model.Account, len(accounts))
	for i, account := range accounts {
		snapshots[i] = accountStateSnapshot(account)
	}
	return snapshots
}

func TestCriticalCharacterDeletePostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	name := "Delete" + uid[:7]
	w, p, session := newDeleteWorld(t, model.Char{
		Name: name, UID: uid, Score: &model.Score{Version: model.ScoreVersion, MaxHP: 1, CurHP: 1},
	})
	key := "delpg" + uid[:7]
	delete(w.accountSessions, accountSessionKey(p.Account.Name))
	p.Account.Name = key
	w.accountSessions[key] = session
	t.Cleanup(func() { _, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, key) })
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	nameStored := func() (taken bool, err error) {
		err = conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_names WHERE name_key=lower($1))`, name).Scan(&taken)
		return taken, err
	}
	if taken, err := nameStored(); err != nil || !taken {
		t.Fatalf("PostgreSQL did not reserve the seeded name: taken=%t err=%v", taken, err)
	}
	state := &model.CharState{SpecialCoins: map[string]uint32{fameCounter: 1}}
	if err := st.SavePlayerState(nil, p.Account, uid, state); err != nil {
		t.Fatal(err)
	}
	queue := newCriticalTestQueue(t, st, 1, 2)
	w.store, w.criticalWrites = st, newCriticalPersistenceOwner(queue)
	handleDeleteRequest(t, w, session, deleteCharacterPacket(0, name, deleteTestPassword))
	w.handle(command{s: session, pkt: enterWorldPacket(0)})
	if w.criticalDeferredCount != 1 {
		t.Fatal("entry should wait for the deletion acknowledgment")
	}
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if p.Account.Chars[0].Name != name || !w.charNameClaimed(name) || session.QueuedPacketsForTest() != 0 {
		t.Fatal("deletion published before the actor acknowledged the commit")
	}
	account, err := st.LoadAccount(key)
	if err != nil || account == nil || account.Chars[0].Name != "" {
		t.Fatalf("PostgreSQL retained the deleted slot: %v", err)
	}
	if saved, err := st.LoadCharState(uid); err != nil || saved != nil {
		t.Fatalf("PostgreSQL retained the deleted sidecar: %v", err)
	}
	if taken, err := nameStored(); err != nil || taken {
		t.Fatalf("PostgreSQL retained the deleted name: taken=%t err=%v", taken, err)
	}
	w.applyCriticalCompletion(result)
	reply, ok := session.DequeuePacketForTest()
	if p.Account.Chars[0].Name != "" || w.charNameClaimed(name) ||
		!ok || !wire.Decrypt(reply) || wire.ParseHeader(reply).Type != wire.OpCNFDeleteCharacter {
		t.Fatal("actor did not publish the committed deletion")
	}
	w.resumeCriticalDeferredCommands(1)
	assertCharacterEntryRejection(t, w, p, "_WG_Character_Not_Available")
	if p.InWorld || p.CharSlot != -1 {
		t.Fatal("deferred entry admitted the deleted character")
	}
}

func TestCriticalCelestialSealingCommitsWithPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })

	w, p, _ := newCelestialWorld(t, 90)
	delete(w.playersByCharacterUID, p.Char.UID)
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	p.Account.Name, p.Char.Name, p.Char.UID = "seal"+uid[:8], "Seal"+uid[:8], uid
	p.Char.Evolution = "celestial"
	p.Char.Inv[0] = model.Item{Index: model.CelestialSealItem}
	p.SpecialCoins = map[string]uint32{fameCounter: 1}
	w.items = map[uint16]model.ItemDef{model.CelestialSealItem: {Index: model.CelestialSealItem}}
	w.volatiles = model.VolatileCatalog{
		Items:     map[uint16]model.VolatileRule{model.CelestialSealItem: {Action: "celestial_capsule", Consume: true}},
		ItemCodes: map[uint16]int{model.CelestialSealItem: 206},
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, p.Account.Name)
	})
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePlayerState(nil, p.Account, uid, buildCharState(p, w.now())); err != nil {
		t.Fatal(err)
	}
	if state, err := st.LoadCharState(uid); err != nil || state == nil {
		t.Fatalf("sidecar fixture was not saved: %v", err)
	}
	claimCriticalTestPlayers(t, w, p)
	w.store = st
	queue := newCriticalTestQueue(t, st, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	request := inboundPacket(wire.OpUseItem, 36)
	copy(request[wire.HeaderSize:], useItemPacket(0, 0)[wire.HeaderSize:])
	charID := p.ID
	w.handle(command{s: p.Session, pkt: request})
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	loaded, err := st.LoadAccount(p.Account.Name)
	if err != nil || loaded == nil || len(loaded.Chars) == 0 || !reflect.DeepEqual(loaded.Chars[0], model.Char{}) || len(loaded.CelestialCapsules) != 1 ||
		loaded.CelestialCapsules[0].SourceUID != uid || loaded.Cargo[0].Index != model.CelestialSealItem {
		t.Fatalf("database did not save the cleared slot and filled seal: %v", err)
	}
	if state, err := st.LoadCharState(uid); err != nil || state != nil {
		t.Fatalf("database did not remove the sidecar with the sealed character: %v", err)
	}
	if !p.InWorld || p.Char.UID != uid || !w.criticalPlayerReserved(p) {
		t.Fatal("database completion released the selected character before actor acknowledgement")
	}
	w.applyCriticalCompletion(result)
	if p.InWorld || p.Char != nil || p.Session.IsClosed() || p.PersistencePoisoned || w.shuttingDown ||
		len(p.Account.CelestialCapsules) != 1 || w.playersByCharacterUID[uid] != nil {
		t.Fatal("actor did not reconcile the committed seal and clear world ownership")
	}
	requireCommittedSelectionReturn(t, p, charID)
}

func TestCriticalNativeConsumablePostgresCommitAndRejection(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	for _, tc := range criticalNativeCases() {
		for _, reject := range []bool{false, true} {
			mode := "commit"
			if reject {
				mode = "ledger-rejection"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: url, MaxConns: 2})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(st.Close)
				conn, err := pgx.Connect(context.Background(), url)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close(context.Background()) })
				w, p, fallback := handlerTestWorld(t)
				w.clock = newFakeClock(time.Unix(100, 0))
				configureCriticalNative(w, p, tc)
				suffix := time.Now().UTC().Format("150405.000000000")
				p.Account.Name, p.Char.Name = "nativepg"+suffix, "NativePG"
				delete(w.playersByCharacterUID, p.Char.UID)
				p.Char.UID = ""
				for _, item := range []*model.Item{&p.Char.Inv[62], &p.Char.Equip[13]} {
					item.UID, err = model.NewItemUID()
					if err != nil {
						t.Fatal(err)
					}
				}
				foreign := &model.Account{Name: "foreignpg" + suffix, PasswordHash: "hash", Chars: []model.Char{{
					Name: "ForeignPG", Score: &model.Score{Version: model.ScoreVersion}, Inv: [64]model.Item{{Index: 4011}},
				}}}
				t.Cleanup(func() {
					_, _ = conn.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=ANY($1)`,
						[]string{strings.ToLower(p.Account.Name), strings.ToLower(foreign.Name)})
				})
				for _, account := range []*model.Account{p.Account, foreign} {
					if err := st.CreateAccount(account); err != nil {
						t.Fatal(err)
					}
				}
				w.indexPlayerCharacter(p)
				if !w.claimAccountSession(p.Session, p.Account.Name) {
					t.Fatal("PostgreSQL fixture account admission failed")
				}
				gate, release := criticalGate(t)
				backend := &criticalHeldPostgresStore{PostgresStore: st, entered: make(chan criticalWrite, 2), release: gate}
				if reject {
					backend.foreign = foreign.Chars[0].Inv[0]
				}
				queue := newCriticalTestQueue(t, backend, 1, 2)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(queue)
				before := accountStateSnapshot(p.Account)
				want := criticalNativeExpected(w, before, p.CharSlot, tc)
				w.handle(command{s: p.Session, pkt: criticalNativeRequest(p)})
				awaitCriticalWrite(t, backend.entered)
				w.handle(command{s: p.Session, pkt: criticalNativeRequest(p)})
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Session.QueuedPacketsForTest() != 0 || len(backend.entered) != 0 {
					t.Fatal("held production intention mutated, confirmed or replayed before commit")
				}
				release()
				result := awaitCriticalResult(t, queue)
				if reject != store.IsWriteRejected(result.err) || (!reject && result.err != nil) {
					t.Fatalf("unexpected PostgreSQL outcome: %v", result.err)
				}
				assertDurable := func(expected *model.Account) {
					t.Helper()
					loaded, err := st.LoadAccount(p.Account.Name)
					if err != nil || loaded == nil {
						t.Fatalf("durable account load failed: %v", err)
					}
					got, expectedChar := loaded.Chars[0], expected.Chars[0]
					if got.Inv != expectedChar.Inv || got.Equip != expectedChar.Equip || got.NightmareTickets != expectedChar.NightmareTickets ||
						got.LastNightmareUnix != expectedChar.LastNightmareUnix || got.Score.Mastery != expectedChar.Score.Mastery ||
						got.LearnedSkill != expectedChar.LearnedSkill || got.ShortSkill != expectedChar.ShortSkill || !reflect.DeepEqual(got.QuestsDone, expectedChar.QuestsDone) {
						t.Fatal("durable native-consumable delta was partially committed or rolled back")
					}
				}
				if reject {
					assertDurable(before)
				} else {
					assertDurable(want)
				}
				// The DB completion alone is not permission to publish or release.
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Session.QueuedPacketsForTest() != 0 || !w.criticalPlayerReserved(p) {
					t.Fatal("database completion bypassed actor acknowledgement")
				}
				discardCriticalDeferredDuplicates(w)
				w.applyCriticalCompletion(result)
				if reject {
					if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
						t.Fatal("certified rollback changed live state")
					}
					assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 62, p.Char.Inv[62]))
					assertCriticalPickupPacket(t, p, wire.MessagePanel("Item use could not be saved. Please try again later."))
					w.handle(command{s: p.Session, pkt: criticalNativeRequest(p)})
					awaitCriticalWrite(t, backend.entered)
					w.applyCriticalCompletion(awaitCriticalResult(t, queue))
					assertDurable(want)
				}
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), want) || w.shuttingDown || p.PersistencePoisoned ||
					len(queue.pending) != 0 || w.criticalPlayerReserved(p) || fallback.saves != 0 {
					t.Fatal("production PostgreSQL completion lost state, retained fences or entered maintenance")
				}
				assertCriticalNativePublication(t, p, tc)
			})
		}
	}
}
