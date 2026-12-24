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

// An installed database gets the same function as a new one, and an account
// from the previous version can change its password without another difference.
func TestPasswordFunctionInUpgradedAndNewDatabases(t *testing.T) {
	previous := postgresSchemaVersion - 1
	upgraded, ctx := installSchemaFixture(t, previous)
	account := postgresTestAccount("passwordold", "PasswordOld", model.Item{Index: 4011})
	account.PasswordHash, account.CargoGold = testPasswordHash("a"), 89
	insertFixtureAccount(t, ctx, upgraded, account)
	if err := applyPostgresSchema(ctx, upgraded, previous); err != nil {
		t.Fatal(err)
	}
	fresh, freshCtx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(freshCtx, fresh, 0); err != nil {
		t.Fatal(err)
	}
	definition := func(ctx context.Context, pool *pgxpool.Pool) (text string) {
		t.Helper()
		var owned, public bool
		if err := pool.QueryRow(ctx, `SELECT replace(pg_get_functiondef(p.oid), quote_ident(current_schema()) || '.', ''),
			p.prosecdef AND p.proowner = (SELECT relowner FROM pg_class WHERE oid = to_regclass('accounts')),
			EXISTS (SELECT 1 FROM aclexplode(COALESCE(p.proacl, acldefault('f', p.proowner))) a WHERE a.grantee = 0)
			FROM pg_proc p WHERE p.oid = to_regprocedure('wyd_change_account_password(text,text,text)')`).Scan(&text, &owned, &public); err != nil {
			t.Fatal(err)
		}
		if !owned || public {
			t.Fatalf("definer owned by the accounts owner=%t, executable by PUBLIC=%t", owned, public)
		}
		return text
	}
	if a, b := definition(ctx, upgraded), definition(freshCtx, fresh); a != b || !strings.Contains(a, "search_path TO 'pg_catalog', 'pg_temp'") {
		t.Fatalf("definitions differ:\nupgraded %s\nnew      %s", a, b)
	}

	// Every other function must also be equal in both databases.
	functions := func(ctx context.Context, pool *pgxpool.Pool) (all []string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT array_agg(replace(pg_get_functiondef(p.oid), quote_ident(current_schema()) || '.', '') || COALESCE(p.proacl::text,'default') ORDER BY p.proname)
			FROM pg_proc p WHERE p.pronamespace = current_schema()::regnamespace AND p.proname LIKE 'wyd%'`).Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	if a, b := functions(ctx, upgraded), functions(freshCtx, fresh); len(a) != 6 || !reflect.DeepEqual(a, b) {
		t.Fatalf("functions differ: upgraded %d, new %d", len(a), len(b))
	}

	row := func() (payload map[string]any, version int64, saved string) {
		t.Helper()
		var raw []byte
		if err := upgraded.QueryRow(ctx, `SELECT payload,version,updated_at::text FROM accounts WHERE name_key='passwordold'`).Scan(&raw, &version, &saved); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload, version, saved
	}
	before, version, saved := row()
	next := testPasswordHash("b")
	if changeStoredPassword(t, upgraded, account.Name, testPasswordHash("c"), next) ||
		changeStoredPassword(t, upgraded, "missing", account.PasswordHash, next) {
		t.Fatal("changed a password without its current hash")
	}
	for _, invalid := range []any{nil, "", "plain", account.PasswordHash, next + "\n", strings.Replace(next, "600000", "1", 1)} {
		if _, err := upgraded.Exec(ctx, `SELECT wyd_change_account_password('passwordold',$1,$2)`, account.PasswordHash, invalid); err == nil {
			t.Fatalf("accepted the hash %q", invalid)
		}
	}
	if !changeStoredPassword(t, upgraded, account.Name, account.PasswordHash, next) {
		t.Fatal("valid change refused")
	}
	if changeStoredPassword(t, upgraded, account.Name, account.PasswordHash, testPasswordHash("d")) {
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
