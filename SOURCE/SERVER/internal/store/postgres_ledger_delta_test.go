package store

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type ledgerDeltaTx struct {
	pgx.Tx
	count int
}

type ledgerDeltaRows struct {
	pgx.Rows
	owner *ledgerDeltaTx
}

func (tx *ledgerDeltaTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := tx.Tx.Query(ctx, sql, args...)
	if err != nil || !strings.Contains(sql, "item_instances") {
		return rows, err
	}
	return &ledgerDeltaRows{rows, tx}, nil
}

func (r *ledgerDeltaRows) Next() bool {
	if !r.Rows.Next() {
		return false
	}
	r.owner.count++
	return true
}

func TestPostgresLedgerDelta(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	transaction, err := st.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		t.Fatal(err)
	}
	defer transaction.Rollback(ctx)
	tx := &ledgerDeltaTx{Tx: transaction}
	var pair []*accountSnapshot
	for _, a := range accounts[:2] {
		snap, err := snapshotAccount(a)
		if err != nil || len(snap.items) != 1 {
			t.Fatalf("fixture %v %v", snap, err)
		}
		pair = append(pair, snap)
	}
	check := func(label string, want int) {
		t.Helper()
		tx.count = 0
		if err := writeAccountSnapshots(ctx, tx, pair, false); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if tx.count != want {
			t.Fatalf("%s: returned %d positions, want %d", label, tx.count, want)
		}
	}
	a, b := pair[0], pair[1]
	// The first write looks once for starter items that no event records.
	check("first write", 2)
	check("unchanged", 0)
	a.items[0].effects[5] = 255
	check("effect", 1)
	a.items[0].activatedUnix = 123
	a.items[0].expiresUnix = 456
	check("timer", 1)
	check("stable timer", 0)
	a.items[0], b.items[0] = b.items[0], a.items[0]
	check("swap", 2)
	check("stable owners", 0)
	a.items = nil
	// The economy history needs the previous value of a removed item.
	check("removal", 1)
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM item_instances WHERE account_key=$1", a.key).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan rows %d %v", count, err)
	}
	foreign, err := snapshotAccount(accounts[2])
	if err != nil {
		t.Fatal(err)
	}
	a.items = foreign.items
	if err := writeAccountSnapshots(ctx, tx, pair, false); err == nil || !strings.Contains(err.Error(), "belongs to another account") {
		t.Fatalf("external UID %v", err)
	}
}
