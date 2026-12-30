package store

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

// testPasswordHash returns a syntactically valid hash for one test identity.
func testPasswordHash(fill string) string {
	return "pbkdf2-sha256$600000$" + strings.Repeat(fill, 22) + "$" + strings.Repeat(fill, 43)
}

func changeStoredPassword(t *testing.T, pool *pgxpool.Pool, name, current, replacement string) bool {
	t.Helper()
	var changed bool
	if err := pool.QueryRow(context.Background(), `SELECT wyd_change_account_password($1,$2,$3)`,
		strings.ToLower(name), current, replacement).Scan(&changed); err != nil {
		t.Fatal(err)
	}
	return changed
}

// An account can change its password without another difference.
func TestPasswordFunctionChangesOnlyThePassword(t *testing.T) {
	pool, ctx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatal(err)
	}
	account := postgresTestAccount("passwordold", "PasswordOld", model.Item{Index: 4011})
	account.PasswordHash, account.CargoGold = testPasswordHash("a"), 89
	if err := newPostgresStore(pool, PostgresConfig{}).CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	var definition string
	var owned, public bool
	if err := pool.QueryRow(ctx, `SELECT pg_get_functiondef(p.oid),
		p.prosecdef AND p.proowner = (SELECT relowner FROM pg_class WHERE oid = to_regclass('accounts')),
		EXISTS (SELECT 1 FROM aclexplode(COALESCE(p.proacl, acldefault('f', p.proowner))) a WHERE a.grantee = 0)
		FROM pg_proc p WHERE p.oid = to_regprocedure('wyd_change_account_password(text,text,text)')`).Scan(&definition, &owned, &public); err != nil {
		t.Fatal(err)
	}
	if !owned || public || !strings.Contains(definition, "search_path TO 'pg_catalog', 'pg_temp'") {
		t.Fatalf("owned by the accounts owner=%t, executable by PUBLIC=%t: %s", owned, public, definition)
	}

	row := func() (payload map[string]any, version int64, saved string) {
		t.Helper()
		var raw []byte
		if err := pool.QueryRow(ctx, `SELECT payload,version,updated_at::text FROM accounts WHERE name_key='passwordold'`).Scan(&raw, &version, &saved); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload, version, saved
	}
	before, version, saved := row()
	next := testPasswordHash("b")
	if changeStoredPassword(t, pool, account.Name, testPasswordHash("c"), next) ||
		changeStoredPassword(t, pool, "missing", account.PasswordHash, next) {
		t.Fatal("changed a password without its current hash")
	}
	for _, invalid := range []any{nil, "", "plain", account.PasswordHash, next + "\n", strings.Replace(next, "600000", "1", 1)} {
		if _, err := pool.Exec(ctx, `SELECT wyd_change_account_password('passwordold',$1,$2)`, account.PasswordHash, invalid); err == nil {
			t.Fatalf("accepted the hash %q", invalid)
		}
	}
	if !changeStoredPassword(t, pool, account.Name, account.PasswordHash, next) {
		t.Fatal("valid change refused")
	}
	if changeStoredPassword(t, pool, account.Name, account.PasswordHash, testPasswordHash("d")) {
		t.Fatal("a second change with the replaced hash succeeded")
	}
	after, changedVersion, changedSaved := row()
	if after["passwordHash"] != next || changedVersion != version || changedSaved != saved {
		t.Fatalf("row after the change: version %d to %d, saved %s to %s", version, changedVersion, saved, changedSaved)
	}
	delete(before, "passwordHash")
	delete(after, "passwordHash")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("the change modified another account field")
	}
}
