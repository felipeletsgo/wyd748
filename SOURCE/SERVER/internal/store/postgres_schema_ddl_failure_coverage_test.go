package store

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyPostgresSchemaReturnsConflictingDDLFailure(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_ddl_failure_%x", time.Now().UnixNano())
	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE") })
	if _, err := admin.Exec(ctx, "CREATE VIEW "+identifier+`.accounts AS SELECT 'preexisting-view'::text AS name_key`); err != nil {
		t.Fatalf("create conflicting relation: %v", err)
	}

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	poolConfig.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated schema pool")
	}
	defer pool.Close()

	err = applyPostgresSchema(ctx, pool)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "accounts") {
		t.Fatalf("conflicting schema DDL returned %v, want accounts relation error", err)
	}
	var migrationsTable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&migrationsTable); err != nil {
		t.Fatal(err)
	}
	if migrationsTable {
		t.Fatal("failed base DDL left a partial migration schema")
	}
}
