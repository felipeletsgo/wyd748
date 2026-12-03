package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newSchemaBootstrapPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	schema := fmt.Sprintf("wyd_schema_failure_%x", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal("could not create isolated schema")
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE") })

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("could not open isolated schema")
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func TestApplyPostgresSchemaRollsBackDDLFailure(t *testing.T) {
	tests := []struct {
		name   string
		schema *string
	}{
		{name: "progression view", schema: &postgresProgressionSchema},
		{name: "public guild view", schema: &postgresGuildPublicSchema},
		{name: "staff operations", schema: &postgresStaffOpsSchema},
		{name: "account history", schema: &postgresAccountHistorySchema},
		{name: "account notes", schema: &postgresAccountNotesSchema},
		{name: "NPC definitions", schema: &postgresNPCDefinitionsSchema},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pool, ctx := newSchemaBootstrapPool(t)
			original := *test.schema
			*test.schema = "SELECT * FROM __codex_injected_missing_migration_relation"
			t.Cleanup(func() { *test.schema = original })
			if err := applyPostgresSchema(ctx, pool); err == nil {
				t.Fatal("schema bootstrap ignored its injected DDL failure")
			}
			var leftover bool
			if err := pool.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL OR to_regclass('accounts') IS NOT NULL`).Scan(&leftover); err != nil || leftover {
				t.Fatalf("failed bootstrap left partial tables: %v, %v", leftover, err)
			}
			*test.schema = original
			if err := applyPostgresSchema(ctx, pool); err != nil {
				t.Fatalf("retry bootstrap: %v", err)
			}
		})
	}
}
