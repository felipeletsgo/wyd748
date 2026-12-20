package game

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	netpkg "wydgo/internal/net"
)

type autoSaveStore struct {
	saves int
	acc   *model.Account
	names []string
	err   error
}

func (s *autoSaveStore) LoadAccount(string) (*model.Account, error) {
	return nil, errors.New("nao usado")
}

func (s *autoSaveStore) SaveAccount(acc *model.Account) error {
	s.saves++
	s.acc = acc
	s.names = append(s.names, acc.Name)
	return s.err
}

func (s *autoSaveStore) CharacterNameExists(string) (bool, error) { return false, nil }

func TestAutoSavePinsEveryCharacterAtFixedEntryPosition(t *testing.T) {
	st := &autoSaveStore{}
	acc := &model.Account{Name: "felipe", Chars: []model.Char{
		{Name: "felipe", X: 1, Y: 1},
		{Name: "outro", X: 3000, Y: 3000},
	}}
	session := &netpkg.Session{ID: 7}
	p := &Player{Session: session, Account: acc, Char: &acc.Chars[0], InWorld: true, X: 2200, Y: 2100}
	w := &World{store: st, players: map[*netpkg.Session]*Player{session: p}}
	w.autoSaveBucket = accountAutoSaveBucket(acc.Name)
	now := time.Now()
	w.autoSaveAccounts(now)
	if st.saves != 1 || st.acc == nil || st.acc == acc {
		t.Fatalf("saves=%d snapshot=%p live=%p", st.saves, st.acc, acc)
	}
	for i := range st.acc.Chars {
		if st.acc.Chars[i].X != playerEntryX || st.acc.Chars[i].Y != playerEntryY {
			t.Fatalf("char[%d] salvo em (%d,%d), quer (%d,%d)",
				i, st.acc.Chars[i].X, st.acc.Chars[i].Y, playerEntryX, playerEntryY)
		}
	}
	if acc.Chars[0].X != 1 || acc.Chars[0].Y != 1 ||
		acc.Chars[1].X != 3000 || acc.Chars[1].Y != 3000 {
		t.Fatalf("autosave alterou a conta viva: %+v", acc.Chars)
	}
}

func TestAutoSaveIgnoresPlayerOutsideWorld(t *testing.T) {
	st := &autoSaveStore{}
	session := &netpkg.Session{ID: 8}
	w := &World{store: st, players: map[*netpkg.Session]*Player{
		session: {Session: session, Account: &model.Account{Name: "x"}, Char: &model.Char{}},
	}}
	w.autoSaveAccounts(time.Now())
	if st.saves != 0 {
		t.Fatalf("salvou %d conta(s) fora do mundo", st.saves)
	}
}

func TestAccountAutoSaveBucketIsCaseInsensitive(t *testing.T) {
	if accountAutoSaveBucket("Felipe") != accountAutoSaveBucket("fELIPE") {
		t.Fatal("bucket de autosave depende da capitalizacao da conta")
	}
}

func TestAutosaveFollowsDeliveredTicksWithJitter(t *testing.T) {
	const playersPerBucket = 12
	var players []*Player
	var counts [accountAutoSaveBuckets]int
	for id := uint16(1); len(players) < playersPerBucket*accountAutoSaveBuckets; id++ {
		name := fmt.Sprintf("Autosave%d", id)
		bucket := accountAutoSaveBucket(name + "Account")
		if counts[bucket] == playersPerBucket {
			continue
		}
		p, _ := networkedTestPlayer(id, name, 2100, 2100)
		players = append(players, p)
		counts[bucket]++
	}
	clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	start := clock.Now()
	store := &autoSaveStore{}
	w := worldWithNetworkedPlayers(players...)
	w.clock, w.store = clock, store
	w.nextAutoSave = start.Add(worldTickInterval)
	w.markInstanceStateDirty()
	poisoned, waiting := players[0], players[1]
	poisoned.PersistencePoisoned = true
	waiting.autoSaveRetryAt = start.Add(time.Minute)
	wantPerBucket := counts
	wantPerBucket[accountAutoSaveBucket(poisoned.Account.Name)]--
	wantPerBucket[accountAutoSaveBucket(waiting.Account.Name)]--
	clock.Advance(499 * time.Millisecond)
	w.tick()
	if len(store.names) != 0 || w.autoSaveBucket != 0 {
		t.Fatal("an early tick started the autosave rotation")
	}

	seen := make(map[string]bool)
	for bucket, elapsed := range []time.Duration{500, 999, 1501, 2002, 4500, 4999} {
		clock.Advance(start.Add(elapsed * time.Millisecond).Sub(clock.Now()))
		before := len(store.names)
		w.tick()
		names := store.names[before:]
		if got := int(w.autoSaveBucket); got != (bucket+1)%accountAutoSaveBuckets || len(names) != wantPerBucket[bucket] {
			t.Fatalf("tick %d at %d ms advanced to bucket %d and wrote %d accounts; want bucket %d and %d writes",
				bucket+1, elapsed, got, len(names), (bucket+1)%accountAutoSaveBuckets, wantPerBucket[bucket])
		}
		for _, name := range names {
			if seen[name] || accountAutoSaveBucket(name) != uint8(bucket) {
				t.Fatalf("unexpected account %q in bucket %d", name, bucket)
			}
			seen[name] = true
		}
		if w.instanceStateDirtyAny() != (bucket < accountAutoSaveBuckets-1) {
			t.Fatal("instance flush did not follow the bucket wrap")
		}
	}
	if seen[poisoned.Account.Name] || seen[waiting.Account.Name] || len(seen) != len(players)-2 {
		t.Fatal("rotation omitted an eligible account or saved an ineligible account")
	}
	w.shuttingDown = true
	clock.Advance(worldTickInterval)
	w.tick()
	if w.autoSaveBucket != 0 || len(store.names) != len(seen) {
		t.Fatal("shutdown allowed the rotation to advance")
	}
}

func TestAutoSaveDistributesAccountsAcrossFullCycle(t *testing.T) {
	st := &autoSaveStore{}
	players := make(map[*netpkg.Session]*Player)
	var names [accountAutoSaveBuckets]string
	filled := 0
	for i := 0; filled < accountAutoSaveBuckets; i++ {
		name := fmt.Sprintf("autosave%03d", i)
		bucket := accountAutoSaveBucket(name)
		if names[bucket] != "" {
			continue
		}
		names[bucket] = name
		filled++
		acc := &model.Account{Name: name, Chars: []model.Char{{Name: name}}}
		session := &netpkg.Session{ID: int64(100 + i)}
		players[session] = &Player{
			Session: session,
			Account: acc,
			Char:    &acc.Chars[0],
			InWorld: true,
		}
	}

	w := &World{store: st, players: players}
	now := time.Now()
	for bucket := 0; bucket < accountAutoSaveBuckets; bucket++ {
		w.autoSaveAccounts(now)
		if st.saves != bucket+1 {
			t.Fatalf("fatia %d acumulou %d saves; esperado %d", bucket, st.saves, bucket+1)
		}
		last := st.names[len(st.names)-1]
		if got := accountAutoSaveBucket(last); got != uint8(bucket) {
			t.Fatalf("fatia %d salvou conta %q do bucket %d", bucket, last, got)
		}
		if len(w.autoSaveScratch) != 0 {
			t.Fatalf("scratch reteve %d jogadores depois da fatia %d", len(w.autoSaveScratch), bucket)
		}
		now = now.Add(accountAutoSaveSliceInterval)
	}
	if w.autoSaveBucket != 0 {
		t.Fatalf("cursor nao voltou ao primeiro bucket: %d", w.autoSaveBucket)
	}
	for bucket, name := range names {
		count := 0
		for _, saved := range st.names {
			if saved == name {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("conta %q do bucket %d foi salva %d vez(es)", name, bucket, count)
		}
	}
	if accountAutoSaveSliceInterval*time.Duration(accountAutoSaveBuckets) != accountAutoSaveInterval {
		t.Fatal("fatias de autosave nao fecham a janela de tres segundos")
	}
}

func TestKillRewardBatchSavesAccountOnce(t *testing.T) {
	st := &autoSaveStore{}
	session := &netpkg.Session{ID: 9}
	acc := &model.Account{Name: "felipe"}
	p := &Player{Session: session, Account: acc}
	w := &World{store: st}
	w.commitKillRewardBatch(p, []*killRewardPlan{{}}, []*model.Account{acc}, "test batch")
	if st.saves != 1 {
		t.Fatalf("lote gerou %d saves, quer 1", st.saves)
	}
	w.commitKillRewardBatch(p, nil, []*model.Account{acc}, "empty batch")
	if st.saves != 1 {
		t.Fatalf("lote sem mortes gerou save adicional: %d", st.saves)
	}
}

func TestKillRewardBatchPersistsAllPartyAccountsInOneTransaction(t *testing.T) {
	first, _ := networkedTestPlayer(1, "First", 2100, 2100)
	second, _ := networkedTestPlayer(2, "Second", 2101, 2100)
	store := &batchGameStore{}
	w := worldWithNetworkedPlayers(first, second)
	w.store = store
	w.commitKillRewardBatch(first, []*killRewardPlan{{}},
		[]*model.Account{first.Account, second.Account}, "party batch")
	if store.batchSaves != 1 {
		t.Fatalf("lote deveria usar uma transacao multi-account: saves=%d", store.batchSaves)
	}
}

func TestKillAccountsAlwaysIncludeLootOwnerAtLevelCap(t *testing.T) {
	killer, _ := networkedTestPlayer(1, "Capped", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Eligible", 2101, 2100)
	accounts := uniqueKillAccounts(killer, []partyExpShare{{player: member, reward: 100}})
	if len(accounts) != 2 || accounts[0] != killer.Account || accounts[1] != member.Account {
		t.Fatalf("contas da morte=%v, killer no cap precisa participar da transacao", accounts)
	}
}

func TestKillRewardPersistenceFailurePoisonsEveryAffectedAccount(t *testing.T) {
	first, _ := networkedTestPlayer(1, "First", 2100, 2100)
	second, _ := networkedTestPlayer(2, "Second", 2101, 2100)
	st := &batchGameStore{}
	st.err = errors.New("database unavailable")
	w := worldWithNetworkedPlayers(first, second)
	w.store = st

	w.commitKillRewardBatch(first, []*killRewardPlan{{}},
		[]*model.Account{first.Account, second.Account}, "party batch")

	for _, p := range []*Player{first, second} {
		if !p.PersistencePoisoned || !p.Session.IsClosed() {
			t.Fatalf("conta %q permaneceu gravavel apos falha: poisoned=%v closed=%v",
				p.Account.Name, p.PersistencePoisoned, p.Session.IsClosed())
		}
	}
}
