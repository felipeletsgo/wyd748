package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestPartialSnapshotPhysicalWrites(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	owner, peer := accounts[0], accounts[1]
	uid := owner.Chars[0].UID
	key, err := postgresUUID(uid)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	type stamp struct {
		row     string
		version int64
		saved   time.Time
	}
	read := func(a *model.Account) stamp {
		t.Helper()
		var v stamp
		if err := st.pool.QueryRow(ctx, "SELECT ctid::text,version,updated_at FROM accounts WHERE name_key=$1", strings.ToLower(a.Name)).Scan(&v.row, &v.version, &v.saved); err != nil {
			t.Fatal(err)
		}
		return v
	}
	progression := func() stamp {
		t.Helper()
		var v stamp
		if err := st.pool.QueryRow(ctx, "SELECT ctid::text,updated_at FROM character_states WHERE character_uid=$1", key).Scan(&v.row, &v.saved); err != nil {
			t.Fatal(err)
		}
		return v
	}
	save := func(fame uint32) {
		t.Helper()
		var state *model.CharState
		if fame > 0 {
			state = &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": fame}}
		}
		st.forgetUnchanged(nil, []string{uid})
		if err := st.SavePlayerStateBatch(nil, uid, state, owner, peer); err != nil {
			t.Fatal(err)
		}
	}
	save(1)
	a, b, c := read(owner), read(peer), progression()
	save(1)
	if read(owner) != a || read(peer) != b || progression() != c {
		t.Fatal("identical payload changed tuple")
	}
	owner.Chars[0].Gold++
	save(1)
	updated := read(owner)
	if updated.version != a.version+1 || updated.row == a.row || read(peer) != b || progression() != c {
		t.Fatal("account change leaked")
	}
	save(2)
	next := progression()
	if next.row == c.row || !next.saved.After(c.saved) || read(owner) != updated || read(peer) != b {
		t.Fatal("progression change leaked")
	}
	save(0)
	removed := read(owner)
	if !removed.saved.After(next.saved) || removed.version != updated.version || read(peer) != b {
		t.Fatal("missing deletion timestamp")
	}
	save(0)
	if read(owner) != removed || read(peer) != b {
		t.Fatal("empty deletion rewrote account")
	}
	var exists bool
	if err := st.pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM character_states WHERE character_uid=$1)", key).Scan(&exists); err != nil || exists {
		t.Fatal("progression remains", err)
	}
}

// countedAccountTx counts the statements of a write that changes nothing.
type countedAccountTx struct {
	pgx.Tx
	statements int
}

func (tx *countedAccountTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	tx.statements++
	return pgconn.NewCommandTag("INSERT 0 0"), nil
}

func (tx *countedAccountTx) QueryRow(context.Context, string, ...any) pgx.Row {
	tx.statements++
	return noRow{}
}

func (tx *countedAccountTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return noRows{}, nil // The item comparison is one statement for any roster.
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

type noRows struct{ pgx.Rows }

func (noRows) Close()     {}
func (noRows) Err() error { return nil }
func (noRows) Next() bool { return false }

func TestRosterStatementsAndForeignOwners(t *testing.T) {
	for n := 1; n <= 4; n++ {
		snapshot := &accountSnapshot{key: "account", payload: []byte(`{"name":"Account"}`)}
		for i, name := range []string{"one", "two", "three", "four"}[:n] {
			snapshot.characters = append(snapshot.characters, postgresCharacter{
				uid: name, dbUID: pgtype.UUID{Bytes: [16]byte{byte(i + 1)}, Valid: true}, slot: i, nameKey: name, evolution: "mortal",
			})
		}
		tx := &countedAccountTx{}
		if err := writeAccountSnapshots(context.Background(), tx, []*accountSnapshot{snapshot}, false); err != nil || tx.statements != 8 {
			t.Fatalf("slots %d got %d statements and %v", n, tx.statements, err)
		}
	}
	st, accounts := criticalAccountsPostgresFixture(t)
	owner, foreign := accounts[0], accounts[2]
	original := owner.Chars[0]
	for _, collision := range []string{"name", "uid"} {
		owner.Chars[0] = original
		if collision == "name" {
			owner.Chars[0].Name = foreign.Chars[0].Name
		} else {
			owner.Chars[0].UID = foreign.Chars[0].UID
		}
		if err := st.SaveAccount(owner); err == nil || !strings.Contains(err.Error(), "belongs to another account") {
			t.Fatalf("%s conflict: %v", collision, err)
		}
		stored, err := st.LoadAccount(owner.Name)
		if err != nil || stored.Chars[0].Name != original.Name || stored.Chars[0].UID != original.UID {
			t.Fatalf("%s conflict changed owner: %v", collision, err)
		}
	}
}
