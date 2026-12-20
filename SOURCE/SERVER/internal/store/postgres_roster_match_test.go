package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"testing"
)

func TestMultiOwnerRosterProof(t *testing.T) {
	st, acc := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	pair, err := snapshotAccounts(acc[:2]...)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	match := func(want bool) {
		t.Helper()
		same, e := storedRostersMatch(ctx, tx, pair)
		if e != nil || same != want {
			t.Fatalf("match %t want %t: %v", same, want, e)
		}
	}
	match(true)
	a := pair[0]
	ch := &a.characters[0]
	old := *ch
	ch.evolution += "x"
	match(false)
	*ch = old
	ch.slot = 2
	match(false)
	*ch = old
	ch.mortalUID = &pair[1].characters[0].dbUID
	match(false)
	*ch = old
	ch.dbUID = pair[1].characters[0].dbUID
	match(false)
	*ch = old
	if _, err = tx.Exec(ctx, "DELETE FROM character_names WHERE account_key=$1", a.key); err != nil {
		t.Fatal(err)
	}
	match(false)
	if err = writeAccountSnapshots(ctx, tx, pair, false); err != nil {
		t.Fatal(err)
	}
	match(true)
	if _, err = tx.Exec(ctx, "INSERT INTO character_names(account_key,name_key) VALUES($1,$2)", a.key, a.key+"extra"); err != nil {
		t.Fatal(err)
	}
	match(false)
	if err = writeAccountSnapshots(ctx, tx, pair, false); err != nil {
		t.Fatal(err)
	}
	match(true)
	// No roster work is required, but ledger ownership still applies.
	foreign, err := snapshotAccount(acc[2])
	if err != nil {
		t.Fatal(err)
	}
	a.items = foreign.items
	if err = writeAccountSnapshots(ctx, tx, pair, false); err == nil {
		t.Fatal("foreign item accepted on matched roster")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = st.pool.QueryRow(ctx, "SELECT count(*) FROM item_instances WHERE account_key=ANY($1)", []string{a.key, pair[1].key, foreign.key}).Scan(&count); err != nil || count != 3 {
		t.Fatalf("rollback %d %v", count, err)
	}
}

// Opposite account order must serialize the unchanged and renamed rosters.
// The resulting name reservation and both payloads must agree on one writer.
func TestConcurrentRosterRenameAndItemExchange(t *testing.T) {
	st, a := criticalAccountsPostgresFixture(t)
	x, y := a[0], a[1]
	u, err := st.LoadAccount(x.Name)
	if err != nil || u == nil {
		t.Fatal("owner load failed")
	}
	v, err := st.LoadAccount(y.Name)
	if err != nil || v == nil {
		t.Fatal("peer load failed")
	}
	x.Chars[0].Gold, y.Chars[0].Gold = 10, 90
	x.Chars[0].Inv[0], y.Chars[0].Inv[0] = y.Chars[0].Inv[0], x.Chars[0].Inv[0]
	u.Chars[0].Name = "RosterAlt"
	u.Chars[0].Gold, v.Chars[0].Gold = 75, 25
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() { <-start; done <- st.SaveCriticalAccounts(x, y) }()
	go func() { <-start; done <- st.SaveCriticalAccounts(v, u) }()
	close(start)
	err1, err2 := <-done, <-done
	if err1 != nil || err2 != nil {
		t.Fatalf("writers: %v %v", err1, err2)
	}
	owner, err := st.LoadAccount(x.Name)
	if err != nil || owner == nil {
		t.Fatal("read owner")
	}
	peer, err := st.LoadAccount(y.Name)
	if err != nil || peer == nil {
		t.Fatal("read peer")
	}
	first, second := owner.Chars[0], peer.Chars[0]
	if first.Gold+second.Gold != 100 {
		t.Fatal("mixed balances")
	}
	wantA, wantB := x.Chars[0], y.Chars[0]
	if first.Gold == 75 {
		wantA, wantB = u.Chars[0], v.Chars[0]
	}
	if first.Name != wantA.Name || first.Gold != wantA.Gold || first.Inv[0].UID != wantA.Inv[0].UID || second.Inv[0].UID != wantB.Inv[0].UID {
		t.Fatal("mixed snapshots")
	}
	pair, err := snapshotAccounts(owner, peer)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := st.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if ok, e := storedRostersMatch(ctx, tx, pair); !ok || e != nil {
		t.Fatalf("roster diverged: %v", e)
	}
}
