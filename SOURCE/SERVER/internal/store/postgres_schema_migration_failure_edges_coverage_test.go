package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/disposabledb/dbtest"
)

// newSchemaBootstrapPool opens an empty schema, before the server creates its tables.
func newSchemaBootstrapPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	pool := dbtest.Pool(t, dbtest.Schema(t), 4)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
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
