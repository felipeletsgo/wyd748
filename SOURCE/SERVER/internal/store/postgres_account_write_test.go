package store

import (
	"fmt"
	"reflect"
	"testing"

	"wydgo/internal/model"
)

// Each statement of an account write fails in the database. The write must
// report a certified rejection and leave every table as it was.
func TestAccountWriteFailureKeepsThePreviousState(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	account := postgresTestAccount("writefail", "First", model.Item{Index: 4011})
	account.Chars = append(account.Chars, postgresTestAccount("", "Second", model.Item{Index: 412}).Chars[0])
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	stored := func() (result [5]string) {
		t.Helper()
		for i, table := range []string{"accounts", "characters", "character_names", "item_instances", "game_events"} {
			if err := st.pool.QueryRow(ctx, "SELECT COALESCE(string_agg(r::text, chr(10) ORDER BY r::text), '') FROM "+table+" r").Scan(&result[i]); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	before := stored()

	// This change touches each table: a new Arch replaces the second character.
	third := postgresTestAccount("", "Third", model.Item{Index: 413}).Chars[0]
	third.Evolution, third.ArchMortalUID = "arch", account.Chars[0].UID
	account.Chars[1] = third
	account.Chars[0].Gold = 5
	if _, err := st.pool.Exec(ctx, `CREATE FUNCTION refuse_write() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'injected write failure'; END $$`); err != nil {
		t.Fatal(err)
	}
	for _, failure := range []struct{ event, table string }{
		{"UPDATE", "accounts"},
		{"DELETE", "characters"}, {"INSERT", "characters"}, {"UPDATE OF mortal_uid", "characters"},
		{"DELETE", "character_names"}, {"INSERT", "character_names"},
		{"DELETE", "item_instances"}, {"INSERT", "item_instances"},
	} {
		t.Run(failure.event+" "+failure.table, func(t *testing.T) {
			if _, err := st.pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER refuse_write BEFORE %s ON %s
				FOR EACH ROW EXECUTE FUNCTION refuse_write()`, failure.event, failure.table)); err != nil {
				t.Fatal(err)
			}
			err := st.SaveCriticalAccounts(account)
			if _, dropErr := st.pool.Exec(ctx, "DROP TRIGGER refuse_write ON "+failure.table); dropErr != nil {
				t.Fatal(dropErr)
			}
			if err == nil || !IsWriteRejected(err) {
				t.Fatalf("the write returned %v, want a certified rejection", err)
			}
			if after := stored(); after != before {
				t.Fatalf("the refused write changed the database:\n%s\nwant\n%s", after, before)
			}
		})
	}
	if err := st.SaveCriticalAccounts(account); err != nil {
		t.Fatalf("the same write after the failures: %v", err)
	}
	var mortal string
	if err := st.pool.QueryRow(ctx, "SELECT replace(mortal_uid::text, '-', '') FROM characters WHERE name_key='third'").Scan(&mortal); err != nil || mortal != account.Chars[0].UID {
		t.Fatalf("the Arch points to %q, want %q (%v)", mortal, account.Chars[0].UID, err)
	}
}

func TestItemTablesRefuseInvalidRows(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	account := postgresTestAccount("itemrows", "ItemRows", model.Item{Index: 4011})
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	const other = "11111111-1111-4111-8111-111111111111"
	uid := account.Chars[0].Inv[0].UID
	for name, query := range map[string]string{
		"same UID":          `INSERT INTO item_instances SELECT uid,account_key,'cargo[0]',item_index,effects,activated_unix,expires_unix FROM item_instances`,
		"same place":        `INSERT INTO item_instances SELECT '` + other + `',account_key,location,item_index,effects,activated_unix,expires_unix FROM item_instances`,
		"end without start": `UPDATE item_instances SET expires_unix=10`,
		"end before start":  `UPDATE item_instances SET activated_unix=10,expires_unix=9`,
	} {
		if _, err := st.pool.Exec(ctx, query); err == nil {
			t.Errorf("%s: the database accepted the row of item %s", name, uid)
		}
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM accounts`); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := st.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM characters)+(SELECT count(*) FROM character_names)+(SELECT count(*) FROM item_instances)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("the removed account left %d rows (%v)", left, err)
	}
}

// The staff panel gets only the listed columns: no password hash, inventory
// or cargo leaves the database.
func TestStaffQueriesReadOnlyTheirColumns(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	account := postgresTestAccount("staffread", "StaffRead", model.Item{Index: 4011})
	hero := &account.Chars[0]
	hero.Class, hero.Evolution, hero.Gold, hero.Exp, hero.X, hero.Y = 2, "mortal", 71, 72, 2100, 2101
	hero.Score.Level, hero.Score.MaxHP, hero.Score.CurHP, hero.Score.Str = 33, 900, 800, 44
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	got, err := st.ReadPersistentPlayer(ctx, "STAFFREAD", hero.UID)
	want := PersistentPlayerSnapshot{Account: "staffread", UID: hero.UID, Name: "StaffRead", Class: 2, Level: 33,
		Evolution: "mortal", HP: 800, MaxHP: 900, Str: 44, X: 2100, Y: 2101, Gold: 71, Exp: 72}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("stored character = %+v (%v), want %+v", got, err, want)
	}
	if _, err := st.ReadPersistentPlayer(ctx, "staffread", "11111111111141118111111111111111"); err == nil {
		t.Fatal("a character of another account was returned")
	}
	for _, query := range []struct {
		sql     string
		args    []any
		columns int
	}{
		{postgresPersistentPlayerQuery, []any{"staffread", currentUID(hero.UID), hero.UID}, 26},
		{postgresAccountDirectoryQuery, []any{"", "", 20}, 10},
	} {
		rows, err := st.pool.Query(ctx, query.sql, query.args...)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range rows.FieldDescriptions() {
			if field.DataTypeOID == 114 || field.DataTypeOID == 3802 {
				t.Errorf("column %q returns a whole JSON document", field.Name)
			}
		}
		if got := len(rows.FieldDescriptions()); got != query.columns || !rows.Next() {
			t.Errorf("the query returned %d columns, want %d with one row", got, query.columns)
		}
		rows.Close()
	}
}
