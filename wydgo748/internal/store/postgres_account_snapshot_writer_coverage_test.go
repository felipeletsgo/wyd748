package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type accountSnapshotWriterTx struct {
	pgx.Tx
	execFunc     func(string, ...any) (pgconn.CommandTag, error)
	queryFunc    func(string, ...any) (pgx.Rows, error)
	queryRowFunc func(string, ...any) pgx.Row
}

func (tx *accountSnapshotWriterTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return tx.execFunc(query, args...)
}

func (tx *accountSnapshotWriterTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	return tx.queryRowFunc(query, args...)
}

func (tx *accountSnapshotWriterTx) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	return tx.queryFunc(query, args...)
}

type accountSnapshotWriterRows struct {
	pgx.Rows
	items   []accountSnapshotWriterItemRow
	index   int
	scanErr error
	err     error
}

type accountSnapshotWriterItemRow struct {
	uid, account, location string
	index                  int
	effects                []byte
	activated, expires     int64
}

func (rows *accountSnapshotWriterRows) Close()     {}
func (rows *accountSnapshotWriterRows) Err() error { return rows.err }
func (rows *accountSnapshotWriterRows) Next() bool {
	if rows.index >= len(rows.items) {
		return false
	}
	rows.index++
	return true
}
func (rows *accountSnapshotWriterRows) Scan(dest ...any) error {
	if rows.scanErr != nil {
		return rows.scanErr
	}
	if rows.index == 0 || rows.index > len(rows.items) || len(dest) != 7 {
		return errors.New("unexpected item row scan")
	}
	item := rows.items[rows.index-1]
	if value, ok := dest[0].(*string); ok {
		*value = item.uid
	} else {
		return errors.New("unexpected item UID destination")
	}
	if value, ok := dest[1].(*string); ok {
		*value = item.account
	} else {
		return errors.New("unexpected item account destination")
	}
	if value, ok := dest[2].(*string); ok {
		*value = item.location
	} else {
		return errors.New("unexpected item location destination")
	}
	if value, ok := dest[3].(*int); ok {
		*value = item.index
	} else {
		return errors.New("unexpected item index destination")
	}
	if value, ok := dest[4].(*[]byte); ok {
		*value = append((*value)[:0], item.effects...)
	} else {
		return errors.New("unexpected item effects destination")
	}
	if value, ok := dest[5].(*int64); ok {
		*value = item.activated
	} else {
		return errors.New("unexpected activation destination")
	}
	if value, ok := dest[6].(*int64); ok {
		*value = item.expires
	} else {
		return errors.New("unexpected expiry destination")
	}
	return nil
}

type accountSnapshotWriterRow struct {
	owner string
	err   error
}

func (row accountSnapshotWriterRow) Scan(dest ...any) error {
	if row.err != nil {
		return row.err
	}
	if len(dest) != 1 {
		return errors.New("unexpected row destination count")
	}
	owner, ok := dest[0].(*string)
	if !ok {
		return errors.New("unexpected row destination type")
	}
	*owner = row.owner
	return nil
}

func accountSnapshotWriterFixture(characterNames ...string) *accountSnapshot {
	snapshot := &accountSnapshot{key: "account", payload: []byte(`{"name":"Account"}`)}
	for i, name := range characterNames {
		var uid [16]byte
		uid[0], uid[1] = byte(i+1), 1
		snapshot.characters = append(snapshot.characters, postgresCharacter{
			uid: string(rune('a' + i)), dbUID: pgtype.UUID{Bytes: uid, Valid: true},
			slot: i, nameKey: strings.ToLower(name), evolution: "mortal",
		})
	}
	return snapshot
}

func newAccountSnapshotWriterTx() *accountSnapshotWriterTx {
	return &accountSnapshotWriterTx{
		execFunc: func(string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("INSERT 0 1"), nil
		},
		queryFunc: func(string, ...any) (pgx.Rows, error) {
			return &accountSnapshotWriterRows{}, nil
		},
		queryRowFunc: func(string, ...any) pgx.Row {
			return accountSnapshotWriterRow{err: errors.New("unexpected ownership query")}
		},
	}
}

func accountSnapshotWriterWithItem() *accountSnapshot {
	snapshot := accountSnapshotWriterFixture("Hero")
	var rawUID [16]byte
	rawUID[15] = 1
	snapshot.items = []postgresItem{{
		uid: "00000000000000000000000000000001", dbUID: pgtype.UUID{Bytes: rawUID, Valid: true},
		location: "inv[0]", index: 4011,
	}}
	return snapshot
}

func TestWriteAccountSnapshotsReturnsEveryReconciliationFailure(t *testing.T) {
	boom := errors.New("injected snapshot write failure")
	tests := []struct {
		name       string
		createOnly bool
		characters []string
		query      string
	}{
		{name: "create account", createOnly: true, characters: []string{"Hero"}, query: "INSERT INTO accounts"},
		{name: "upsert account", characters: []string{"Hero"}, query: "INSERT INTO accounts"},
		{name: "delete all characters", query: "DELETE FROM characters"},
		{name: "remove absent characters", characters: []string{"Hero"}, query: "DELETE FROM characters"},
		{name: "upsert character", characters: []string{"Hero"}, query: "INSERT INTO characters"},
		{name: "update mortal relationship", characters: []string{"Hero"}, query: "UPDATE characters SET mortal_uid"},
		{name: "delete all name reservations", query: "DELETE FROM character_names"},
		{name: "remove absent name reservations", characters: []string{"Hero"}, query: "DELETE FROM character_names"},
		{name: "insert name reservation", characters: []string{"Hero"}, query: "INSERT INTO character_names"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx := newAccountSnapshotWriterTx()
			tx.execFunc = func(query string, _ ...any) (pgconn.CommandTag, error) {
				if strings.Contains(query, test.query) {
					return pgconn.CommandTag{}, boom
				}
				return pgconn.NewCommandTag("INSERT 0 1"), nil
			}
			err := writeAccountSnapshots(context.Background(), tx,
				[]*accountSnapshot{accountSnapshotWriterFixture(test.characters...)}, test.createOnly)
			if !errors.Is(err, boom) {
				t.Fatalf("writeAccountSnapshots() error = %v, want injected write failure", err)
			}
		})
	}
}

func TestWriteAccountSnapshotsValidatesCharacterAndNameOwners(t *testing.T) {
	lookupFailure := errors.New("injected owner lookup failure")
	tests := []struct {
		name      string
		insert    string
		lookup    string
		row       accountSnapshotWriterRow
		wantError string
	}{
		{name: "character owner lookup failure", insert: "INSERT INTO characters", lookup: "SELECT account_key FROM characters", row: accountSnapshotWriterRow{err: lookupFailure}, wantError: "injected owner lookup failure"},
		{name: "character belongs to another account", insert: "INSERT INTO characters", lookup: "SELECT account_key FROM characters", row: accountSnapshotWriterRow{owner: "another-account"}, wantError: "character UID a belongs to another account"},
		{name: "character already belongs to this account", insert: "INSERT INTO characters", lookup: "SELECT account_key FROM characters", row: accountSnapshotWriterRow{owner: "account"}},
		{name: "name owner lookup failure", insert: "INSERT INTO character_names", lookup: "SELECT account_key FROM character_names", row: accountSnapshotWriterRow{err: lookupFailure}, wantError: "injected owner lookup failure"},
		{name: "name belongs to another account", insert: "INSERT INTO character_names", lookup: "SELECT account_key FROM character_names", row: accountSnapshotWriterRow{owner: "another-account"}, wantError: `character "hero" already belongs to another account`},
		{name: "name already belongs to this account", insert: "INSERT INTO character_names", lookup: "SELECT account_key FROM character_names", row: accountSnapshotWriterRow{owner: "account"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx := newAccountSnapshotWriterTx()
			tx.execFunc = func(query string, _ ...any) (pgconn.CommandTag, error) {
				if strings.Contains(query, test.insert) {
					return pgconn.NewCommandTag("INSERT 0 0"), nil
				}
				return pgconn.NewCommandTag("INSERT 0 1"), nil
			}
			tx.queryRowFunc = func(query string, _ ...any) pgx.Row {
				if !strings.Contains(query, test.lookup) {
					t.Fatalf("unexpected owner query: %s", query)
				}
				return test.row
			}
			err := writeAccountSnapshots(context.Background(), tx,
				[]*accountSnapshot{accountSnapshotWriterFixture("Hero")}, false)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("writeAccountSnapshots() error = %v, want success", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("writeAccountSnapshots() error = %v, want %q", err, test.wantError)
			}
		})
	}
}

func TestWriteAccountSnapshotsDeduplicatesSameAccountNames(t *testing.T) {
	tx := newAccountSnapshotWriterTx()
	nameInserts := 0
	tx.execFunc = func(query string, _ ...any) (pgconn.CommandTag, error) {
		if strings.Contains(query, "INSERT INTO character_names") {
			nameInserts++
		}
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	if err := writeAccountSnapshots(context.Background(), tx,
		[]*accountSnapshot{accountSnapshotWriterFixture("Hero", "hero")}, false); err != nil {
		t.Fatal(err)
	}
	if nameInserts != 1 {
		t.Fatalf("same account character name reserved %d times, want once", nameInserts)
	}
}

func TestWriteAccountSnapshotsPropagatesItemLedgerFailures(t *testing.T) {
	boom := errors.New("injected item ledger failure")
	unique := &pgconn.PgError{Code: "23505", Message: "injected duplicate"}
	stale := accountSnapshotWriterItemRow{
		uid: "00000000000000000000000000000002", account: "account", location: "inv[4]",
		index: 4012, effects: make([]byte, 6),
	}
	tests := []struct {
		name       string
		queryError error
		rows       *accountSnapshotWriterRows
		failQuery  string
		failError  error
		wantError  string
	}{
		{name: "item query error", queryError: boom, wantError: boom.Error()},
		{name: "item row scan error", rows: &accountSnapshotWriterRows{
			items: []accountSnapshotWriterItemRow{stale}, scanErr: boom,
		}, wantError: boom.Error()},
		{name: "item row iteration error", rows: &accountSnapshotWriterRows{err: boom}, wantError: boom.Error()},
		{name: "remove stale ledger item", rows: &accountSnapshotWriterRows{items: []accountSnapshotWriterItemRow{stale}},
			failQuery: "DELETE FROM item_instances", failError: boom, wantError: boom.Error()},
		{name: "insert ledger item", failQuery: "INSERT INTO item_instances", failError: boom, wantError: boom.Error()},
		{name: "duplicate UID ledger error", failQuery: "INSERT INTO item_instances", failError: unique,
			wantError: "duplicate item UID 00000000000000000000000000000001"},
		{name: "foreign item UID owner", failQuery: "INSERT INTO item_instances", failError: nil,
			wantError: "duplicate item UID 00000000000000000000000000000001 belongs to another account", rows: &accountSnapshotWriterRows{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx := newAccountSnapshotWriterTx()
			rows := test.rows
			if rows == nil {
				rows = &accountSnapshotWriterRows{}
			}
			tx.queryFunc = func(string, ...any) (pgx.Rows, error) {
				if test.queryError != nil {
					return nil, test.queryError
				}
				return rows, nil
			}
			tx.execFunc = func(query string, _ ...any) (pgconn.CommandTag, error) {
				if test.failQuery != "" && strings.Contains(query, test.failQuery) {
					if test.name == "foreign item UID owner" {
						return pgconn.NewCommandTag("INSERT 0 0"), nil
					}
					return pgconn.CommandTag{}, test.failError
				}
				return pgconn.NewCommandTag("INSERT 0 1"), nil
			}
			err := writeAccountSnapshots(context.Background(), tx,
				[]*accountSnapshot{accountSnapshotWriterWithItem()}, false)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("writeAccountSnapshots() error = %v, want %q", err, test.wantError)
			}
		})
	}
}

func TestWriteAccountSnapshotsSkipsUnchangedItemsAndKeepsMortalLink(t *testing.T) {
	snapshot := accountSnapshotWriterWithItem()
	var mortalUID [16]byte
	mortalUID[15] = 2
	snapshot.characters[0].mortalUID = &pgtype.UUID{Bytes: mortalUID, Valid: true}
	tx := newAccountSnapshotWriterTx()
	itemWrites := 0
	mortalLink := false
	tx.execFunc = func(query string, args ...any) (pgconn.CommandTag, error) {
		if strings.Contains(query, "UPDATE characters SET mortal_uid") {
			value, ok := args[1].(pgtype.UUID)
			mortalLink = ok && value.Valid && value.Bytes == mortalUID
		}
		if strings.Contains(query, "item_instances") {
			itemWrites++
		}
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	tx.queryFunc = func(string, ...any) (pgx.Rows, error) {
		return &accountSnapshotWriterRows{items: []accountSnapshotWriterItemRow{{
			uid: "00000000000000000000000000000001", account: "account", location: "inv[0]",
			index: 4011, effects: make([]byte, 6),
		}}}, nil
	}
	if err := writeAccountSnapshots(context.Background(), tx, []*accountSnapshot{snapshot}, false); err != nil {
		t.Fatal(err)
	}
	if !mortalLink || itemWrites != 0 {
		t.Fatalf("mortal relationship or unchanged item handling was wrong: mortalLink=%t itemWrites=%d",
			mortalLink, itemWrites)
	}
}
