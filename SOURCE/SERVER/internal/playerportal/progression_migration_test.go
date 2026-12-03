package playerportal

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/store"
)

// Called only by the production-refusing disposable database integration gate.
func testProgressionSchemaReopen(t *testing.T, owner *pgxpool.Pool, ownerURL string) {
	t.Helper()
	ctx := context.Background()
	var before, after string
	var current int
	const snapshotSQL = `SELECT jsonb_agg(to_jsonb(a) ORDER BY name_key)::text FROM accounts a`
	if err := owner.QueryRow(ctx, snapshotSQL).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	// Verify reentry against the real schema already initialized by the game.
	_, err := owner.Exec(ctx, `CREATE FUNCTION public.validation_no_account_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Game startup must not rewrite accounts'; END $$;
CREATE TRIGGER validation_no_account_rewrite BEFORE INSERT OR UPDATE OR DELETE ON accounts
FOR EACH ROW EXECUTE FUNCTION public.validation_no_account_rewrite();`)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		writer, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: ownerURL, MaxConns: 2})
		if err != nil {
			t.Fatalf("reopen game store: %v", err)
		}
		writer.Close()
		var version int
		var viewExists bool
		if err := owner.QueryRow(ctx, `SELECT max(version), to_regclass('public.player_character_progression') IS NOT NULL AND to_regclass('public.player_public_guilds') IS NOT NULL FROM schema_migrations`).Scan(&version, &viewExists); err != nil || version != current || !viewExists {
			t.Fatalf("progression views missing after reopening: version=%d view=%v error=%v", version, viewExists, err)
		}
	}
	if err := owner.QueryRow(ctx, snapshotSQL).Scan(&after); err != nil || before != after {
		t.Fatalf("reopening changed account payload, version or timestamps: %v", err)
	}
	futureVersion := current + 1
	if _, err := owner.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, futureVersion); err != nil {
		t.Fatal(err)
	}
	future, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: ownerURL, MaxConns: 2})
	if err == nil {
		future.Close()
		t.Fatal("future schema was accepted")
	}
	var version int
	if err := owner.QueryRow(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != futureVersion {
		t.Fatalf("future schema was altered: version=%d error=%v", version, err)
	}
	if _, err := owner.Exec(ctx, `DELETE FROM schema_migrations WHERE version=$1`, futureVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER validation_no_account_rewrite ON accounts;
DROP FUNCTION public.validation_no_account_rewrite();`); err != nil {
		t.Fatal(err)
	}
}
