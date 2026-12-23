package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
)

// A game session keeps the hash that it loaded at login. No account write of
// that session can restore it after a change on the website.
func TestStoredPasswordSurvivesEveryAccountWritePostgres(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	owner, peer := accounts[0], accounts[1]
	ctx := context.Background()
	current := testPasswordHash("0")
	for _, account := range []*model.Account{owner, peer} {
		if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{passwordHash}',to_jsonb($2::text)) WHERE name_key=lower($1)`,
			account.Name, current); err != nil {
			t.Fatal(err)
		}
	}
	uid := owner.Chars[0].UID
	instances := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	step := 0
	state := func() *model.CharState {
		return &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": uint32(step)}}
	}
	for name, save := range map[string]func() error{
		"SaveAccount":                    func() error { return st.SaveAccount(owner) },
		"SaveAccounts":                   func() error { return st.SaveAccounts(owner, peer) },
		"SaveAccountAsync":               func() error { return st.SaveAccountAsync(owner) },
		"SavePlayerState":                func() error { return st.SavePlayerState(nil, owner, uid, state()) },
		"SavePlayerStateBatch":           func() error { return st.SavePlayerStateBatch(nil, uid, state(), owner, peer) },
		"SaveCriticalAccounts":           func() error { return st.SaveCriticalAccounts(owner, peer) },
		"SaveCriticalInstanceState":      func() error { return st.SaveCriticalInstanceState(instances, owner) },
		"SaveCriticalGameState":          func() error { return st.SaveCriticalGameState(nil, instances, uid, state(), owner) },
		"SaveGameStateWithInstanceState": func() error { return st.SaveGameStateWithInstanceState(nil, instances, owner) },
		"SaveDonateAccount":              func() error { return st.SaveDonateAccount(owner, nil, nil, 0) },
	} {
		step++
		next := testPasswordHash(string(rune('a' + step)))
		if !changeStoredPassword(t, st.pool, owner.Name, current, next) {
			t.Fatalf("%s: change refused", name)
		}
		current = next
		owner.CargoGold = uint32(1000 + step)
		if err := save(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		loaded, err := st.LoadAccount(owner.Name)
		for deadline := time.Now().Add(5 * time.Second); err == nil && loaded.CargoGold != owner.CargoGold && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond) // The asynchronous write is queued.
			loaded, err = st.LoadAccount(owner.Name)
		}
		if err != nil || loaded.CargoGold != owner.CargoGold {
			t.Fatalf("%s did not save the game state: %v", name, err)
		}
		if loaded.PasswordHash != current || owner.PasswordHash == current {
			t.Fatalf("%s restored the hash of the game session", name)
		}
	}

	// A save without a game change must not write a tuple only for the hash.
	var before, after string
	read := func(value *string) {
		t.Helper()
		if err := st.pool.QueryRow(ctx, `SELECT ctid::text FROM accounts WHERE name_key=lower($1)`, owner.Name).Scan(value); err != nil {
			t.Fatal(err)
		}
	}
	read(&before)
	if err := st.SaveAccount(owner); err != nil {
		t.Fatal(err)
	}
	if read(&after); before != after {
		t.Fatal("an identical game state rewrote the account")
	}
}

func TestPasswordChangeDuringConcurrentSavesPostgres(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	owner := accounts[0]
	ctx := context.Background()
	current := testPasswordHash("0")
	if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{passwordHash}',to_jsonb($2::text)) WHERE name_key=lower($1)`, owner.Name, current); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	stop, failed := make(chan struct{}), make(chan error, 1)
	saves := uint32(0)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			owner.CargoGold = saves + 1
			err := st.SaveCriticalAccounts(owner)
			if IsWriteRejected(err) {
				continue // A certified rejection changed nothing. The game retries it.
			}
			if err != nil {
				failed <- err
				return
			}
			saves++
		}
	}()
	for i := range 40 {
		next := testPasswordHash(string("abcdefghij"[i%10]))
		if !changeStoredPassword(t, st.pool, owner.Name, current, next) {
			t.Errorf("change %d was refused", i)
			break
		}
		current = next
		time.Sleep(2 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
	select {
	case err := <-failed:
		t.Fatal(err)
	default:
	}
	loaded, err := st.LoadAccount(owner.Name)
	if err != nil || loaded.PasswordHash != current || loaded.CargoGold != saves || saves == 0 {
		t.Fatal(errors.Join(err, fmt.Errorf("after %d saves: gold=%d, latest password kept=%t", saves, loaded.CargoGold, loaded.PasswordHash == current)))
	}
}

// A website account has its starter items only in the payload. A password
// change before the first game save must not hide them from the history.
func TestPasswordChangeBeforeFirstGameSavePostgres(t *testing.T) {
	pool, ctx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatal(err)
	}
	st := newPostgresStore(pool, PostgresConfig{})
	registered := postgresTestAccount("pwstarter", "PwStarter", model.Item{Index: 4011})
	registered.PasswordHash = testPasswordHash("a")
	snapshot, err := snapshotAccount(registered)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO accounts(name_key,payload) VALUES($1,$2)`, snapshot.key, snapshot.payload); err != nil {
		t.Fatal(err)
	}
	if !changeStoredPassword(t, st.pool, registered.Name, registered.PasswordHash, testPasswordHash("b")) {
		t.Fatal("change refused")
	}
	registered.Chars[0].Inv[0] = model.Item{} // The player used it before the first save.
	if err := st.SaveCriticalAccounts(registered); err != nil {
		t.Fatal(err)
	}
	verifyEconomyHistory(t, ctx, st.pool)
	if rows := economyRows(t, ctx, st.pool, "item_index=4011"); len(rows) != 2 || rows[0].Delta != 1 || rows[1].Delta != -1 {
		t.Fatalf("history of a used starter item: %+v", rows)
	}
	loaded, err := st.LoadAccount(registered.Name)
	if err != nil || loaded.PasswordHash != testPasswordHash("b") {
		t.Fatalf("first game save restored the previous hash: %v", err)
	}
}
