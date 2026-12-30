package store

import (
	"strings"
	"testing"
)

func TestApplyPostgresSchemaRejectsUnversionedOccupiedSchema(t *testing.T) {
	pool, ctx := newSchemaBootstrapPool(t)
	if _, err := pool.Exec(ctx, `CREATE VIEW accounts AS SELECT 'preexisting-view'::text AS name_key`); err != nil {
		t.Fatalf("create conflicting relation: %v", err)
	}

	err := applyPostgresSchema(ctx, pool, 0)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not empty") {
		t.Fatalf("conflicting schema DDL returned %v, want occupied schema error", err)
	}
	var migrationsTable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&migrationsTable); err != nil {
		t.Fatal(err)
	}
	if migrationsTable {
		t.Fatal("refusal installed a schema marker")
	}
}
