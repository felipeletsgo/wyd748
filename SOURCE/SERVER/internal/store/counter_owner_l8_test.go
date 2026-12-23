package store

import (
	"context"
	"os"
	"testing"

	"wydgo/internal/model"
)

func TestL8CounterSwitchPostgres(t *testing.T) {
	db, accounts := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	reader, err := NewPostgresStore(ctx, PostgresConfig{URL: os.Getenv("WYD_TEST_POSTGRES_URL"), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	process, err := db.RegisterGameProcess()
	if err != nil {
		t.Fatal(err)
	}
	defer db.ReleaseProcessLeases(process)
	a, b, peer := accounts[0], accounts[1], accounts[2]
	claim := func(acc *model.Account, id int64) {
		t.Helper()
		if who, err := db.ClaimAccountLease(acc.Name, process, 1, id, LeaseOrigin{}); err != nil || who != "" {
			t.Fatal(who, err)
		}
		acc.PersistenceLeaseSession = id
	}
	claim(a, 11)
	claim(b, 12)
	claim(peer, 13)
	uid := a.Chars[0].UID
	key, err := postgresUUID(uid)
	if err != nil {
		t.Fatal(err)
	}
	write := func(owner, retained *model.Account, character string, value uint32, skip bool) {
		t.Helper()
		state := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": value}}
		before := metricPostgresUnchangedSkipped.Value()
		if err := db.SavePlayerStateBatch(nil, character, state, owner, retained); err != nil {
			t.Fatal(err)
		}
		if (metricPostgresUnchangedSkipped.Value() > before) != skip {
			t.Fatalf("skip expected %v on session %d", skip, owner.PersistenceLeaseSession)
		}
	}
	verify := func(expected uint32) {
		t.Helper()
		var sql int64
		if err := reader.pool.QueryRow(ctx, "SELECT (payload->'specialCoins'->>'fame')::bigint FROM character_states WHERE character_uid=$1", key).Scan(&sql); err != nil || sql != int64(expected) {
			t.Fatal("sql", sql, err)
		}
		state, err := reader.LoadCharState(uid)
		if err != nil || state == nil || state.SpecialCoins["fame"] != expected {
			t.Fatal("counter readback", state, err)
		}
	}
	write(a, peer, uid, 31, false)
	verify(31)
	if err := db.ReleaseAccountLease(a.Name, process, 11); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.pool.Exec(ctx, "UPDATE character_states SET payload=jsonb_set(payload,'{specialCoins,fame}','47') WHERE character_uid=$1", key); err != nil {
		t.Fatal(err)
	}
	claim(a, 14)
	write(peer, a, peer.Chars[0].UID, 5, false)
	verify(47)
	write(a, peer, uid, 31, false)
	verify(31)
	b.Chars = append(b.Chars, a.Chars[0])
	a.Chars = nil
	if err := db.SaveCriticalAccounts(a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.pool.Exec(ctx, "DELETE FROM character_states WHERE character_uid=$1", key); err != nil {
		t.Fatal(err)
	}
	write(b, peer, b.Chars[0].UID, 17, false)
	if state, err := reader.LoadCharState(uid); err != nil || state != nil {
		t.Fatal("sidecar unexpectedly present", err)
	}
	write(b, peer, uid, 31, false)
	verify(31)
	write(b, peer, uid, 42, false)
	for range unchangedMaxSkips {
		write(b, peer, uid, 42, true)
	}
	write(b, peer, uid, 42, false)
	verify(42)
	for _, c := range []struct {
		account *model.Account
		value   uint32
	}{{b, 17}, {peer, 5}} {
		state, err := reader.LoadCharState(c.account.Chars[0].UID)
		if err != nil || state == nil || state.SpecialCoins["fame"] != c.value {
			t.Fatal("unrelated counter", state, err)
		}
	}
}
