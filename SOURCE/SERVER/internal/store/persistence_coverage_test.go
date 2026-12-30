package store

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

func TestPostgresAuthenticationLimiterRetainsItsPool(t *testing.T) {
	pool := &pgxpool.Pool{}
	limiter, ok := (&PostgresStore{pool: pool}).AuthenticationLimiter().(authlimit.Postgres)
	if !ok || limiter.Pool != pool {
		t.Fatalf("authentication limiter=%T pool=%p", limiter, limiter.Pool)
	}
}

func TestResetLoadtestAccountsDeletesOnlyExactBotNames(t *testing.T) {
	store, ctx := newIsolatedPostgresStoreForCoverage(t)
	create := func(name string) {
		t.Helper()
		if err := store.CreateAccount(postgresTestAccount(name, "Hero"+name, model.Item{Index: 412})); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"bot0001", "bot0990", "bot01000", "bot0001x", "other"} {
		create(name)
	}
	if _, err := (&PostgresStore{readOnly: true}).ResetLoadtestAccounts(ctx, "bot"); err == nil {
		t.Fatal("read-only account reset was accepted")
	}
	for _, prefix := range []string{"", "user", "boat", "bot-evil", "123456789"} {
		if _, err := store.ResetLoadtestAccounts(ctx, prefix); err == nil {
			t.Errorf("unsafe reset prefix %q was accepted", prefix)
		}
	}
	removed, err := store.ResetLoadtestAccounts(ctx, " BOT ")
	if err != nil || removed != 2 {
		t.Fatalf("reset removed=%d err=%v", removed, err)
	}
	var preserved int
	if err := store.pool.QueryRow(ctx, `SELECT count(*) FROM accounts`).Scan(&preserved); err != nil || preserved != 3 {
		t.Fatalf("non-exact bot names were removed: count=%d err=%v", preserved, err)
	}
	create("bot0002")
	removed, err = store.ResetLoadtestAccounts(nil, "bot")
	if err != nil || removed != 1 {
		t.Fatalf("reset with nil context removed=%d err=%v", removed, err)
	}
}
