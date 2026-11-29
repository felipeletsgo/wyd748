package playerportal

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// The VPS restore gate runs this test from the candidate's compiled test binary.
func TestRestoredGameDatabase(t *testing.T) {
	dsn := os.Getenv("WYD_TEST_RESTORE_DATABASE_URL")
	if dsn == "" {
		t.Skip("dedicated restore database is not configured")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.Database != "wyd_restore_validation" || cfg.ConnConfig.User != "wyd_game" {
		t.Fatal("restore validation requires wyd_game and the disposable wyd_restore_validation database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var gameOwnsDatabase bool
	if err := db.QueryRow(ctx, `SELECT current_user = 'wyd_game' AND pg_get_userbyid(datdba) = current_user
		FROM pg_database WHERE datname = current_database()`).Scan(&gameOwnsDatabase); err != nil || !gameOwnsDatabase {
		t.Fatalf("database must be owned and accessed by wyd_game: %v", err)
	}
	var invalidOwnership string
	if err := db.QueryRow(ctx, `SELECT coalesce(string_agg(c.relname, ', ' ORDER BY c.relname), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
		WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','S','f')
		  AND pg_get_userbyid(c.relowner) <> current_user`).Scan(&invalidOwnership); err != nil {
		t.Fatal(err)
	}
	if invalidOwnership != "" {
		t.Fatalf("restored relations must be owned by wyd_game: %s", invalidOwnership)
	}
	var count int64
	if err := db.QueryRow(ctx, `SELECT count(*) FROM public.accounts`).Scan(&count); err != nil {
		t.Fatal(err)
	}

	open := func() *store.PostgresStore {
		t.Helper()
		st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: dsn, MaxConns: 2})
		if err != nil {
			t.Fatalf("open restored game store: %v", err)
		}
		return st
	}
	name := fmt.Sprintf("restore%x", time.Now().UnixNano())
	const gold = 456
	func() {
		st := open()
		defer st.Close()
		account := &model.Account{Name: name, PasswordHash: "restore-probe-only"}
		if err := st.CreateAccount(account); err != nil {
			t.Fatalf("create restore probe: %v", err)
		}
		account.CargoGold = gold
		if err := st.SaveAccount(account); err != nil {
			t.Fatalf("write restore probe: %v", err)
		}
	}()
	st := open()
	defer st.Close()
	account, err := st.LoadAccount(name)
	if err != nil || account == nil || account.CargoGold != gold {
		t.Fatalf("restore probe write did not survive reopening the game store: %v", err)
	}
	fmt.Printf("RESTORED_ACCOUNTS=%d\n", count)
}
