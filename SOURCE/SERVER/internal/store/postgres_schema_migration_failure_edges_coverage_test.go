package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

type failingSchemaTx struct {
	pgx.Tx
	ddl string
}

func (tx failingSchemaTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if sql == tx.ddl {
		sql = "SELECT * FROM __codex_injected_missing_migration_relation"
	}
	return tx.Tx.Exec(ctx, sql, args...)
}

func TestApplyPostgresSchemaRollsBackDDLFailure(t *testing.T) {
	tests := []struct {
		name string
		ddl  string
	}{
		{name: "progression view", ddl: postgresProgressionSchema},
		{name: "public guild view", ddl: postgresGuildPublicSchema},
		{name: "staff operations", ddl: postgresStaffOpsSchema},
		{name: "account history", ddl: postgresAccountHistorySchema},
		{name: "account notes", ddl: postgresAccountNotesSchema},
		{name: "NPC definitions", ddl: postgresNPCDefinitionsSchema},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pool, ctx := newSchemaBootstrapPool(t)
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			err = applyPostgresSchemaTx(ctx, failingSchemaTx{Tx: tx, ddl: test.ddl}, 0)
			var databaseError *pgconn.PgError
			if !errors.As(err, &databaseError) || databaseError.Code != "42P01" {
				t.Fatalf("expected the injected DDL failure, got %v", err)
			}
			var leftover bool
			if err := pool.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL OR to_regclass('accounts') IS NOT NULL`).Scan(&leftover); err != nil || leftover {
				t.Fatalf("failed bootstrap left partial tables: %v, %v", leftover, err)
			}
			if err := applyPostgresSchema(ctx, pool, 0); err != nil {
				t.Fatalf("retry bootstrap: %v", err)
			}
		})
	}
}
