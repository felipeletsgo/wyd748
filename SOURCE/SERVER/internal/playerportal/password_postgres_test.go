package playerportal

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/account"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// testRestrictedPasswordChange runs inside TestPlayerDatabaseIntegration with
// the real wyd_player role. session is the account that a game session holds.
// It leaves the original password in place.
func testRestrictedPasswordChange(t *testing.T, ctx context.Context, writer *store.PostgresStore, owner *pgxpool.Pool, db *Database, session *model.Account) {
	t.Helper()
	row := func() (payload map[string]any) {
		t.Helper()
		var raw []byte
		if err := owner.QueryRow(ctx, `SELECT payload FROM accounts WHERE name_key='webplayer'`).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	before := row()
	oldHash := session.PasswordHash
	newHash, err := account.HashPassword("Changed99")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ChangePassword(ctx, "WebPlayer", newHash, oldHash); !errors.Is(err, ErrPasswordConflict) {
		t.Fatalf("change without the current hash: %v", err)
	}
	if err := db.ChangePassword(ctx, "WebPlayer", oldHash, "plain-text"); err == nil || errors.Is(err, ErrPasswordConflict) ||
		errors.Is(err, ErrPasswordUnconfirmed) || !strings.Contains(err.Error(), "23514") || strings.Contains(err.Error(), "plain-text") {
		t.Fatalf("invalid hash: %v", err)
	}
	if err := db.ChangePassword(ctx, "WebPlayer", oldHash, newHash); err != nil {
		t.Fatal(err)
	}
	after := row()
	if after["passwordHash"] != newHash {
		t.Fatal("hash did not change")
	}
	delete(before, "passwordHash")
	delete(after, "passwordHash")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("wyd_player changed another account field")
	}

	// The role has no other route to an existing account row.
	for _, query := range []string{
		`UPDATE accounts SET payload=jsonb_set(payload,'{passwordHash}','"x"') WHERE name_key='webplayer'`,
		`UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','1') WHERE name_key='webplayer'`,
		`INSERT INTO accounts(name_key,payload) SELECT name_key,payload FROM accounts WHERE name_key='webplayer' ON CONFLICT (name_key) DO UPDATE SET payload=EXCLUDED.payload`,
		`ALTER FUNCTION public.wyd_change_account_password(text,text,text) SECURITY INVOKER`,
		`CREATE OR REPLACE FUNCTION public.wyd_change_account_password(a text, b text, c text) RETURNS boolean LANGUAGE sql AS 'SELECT true'`,
	} {
		var pgerr *pgconn.PgError
		if _, err := db.pool.Exec(ctx, query); !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("%s: %v", query, err)
		}
	}

	// The game session still holds the previous hash and saves its progress.
	if session.PasswordHash != oldHash {
		t.Fatal("fixture lost the hash of the game session")
	}
	if err := writer.SaveAccount(session); err != nil {
		t.Fatal(err)
	}
	if _, err := account.Authenticate(writer, "webplayer", "Changed99"); err != nil {
		t.Fatalf("new password after a game save: %v", err)
	}
	if _, err := account.Authenticate(db, "webplayer", "Safe1234"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("previous password after a game save: %v", err)
	}
	if err := db.ChangePassword(ctx, "WEBPLAYER", newHash, oldHash); err != nil {
		t.Fatal(err)
	}
}
