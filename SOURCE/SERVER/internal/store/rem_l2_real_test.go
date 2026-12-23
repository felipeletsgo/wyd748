package store

import (
	"errors"
	"testing"
)

func TestRemL2CatalogReal(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)

	if err := applyPostgresSchema(ctx, st.pool, 0); err != nil {
		t.Fatalf("applyPostgresSchema rejected installed schema: %v", err)
	}

	if _, err := st.pool.Exec(ctx, `ALTER TABLE item_instances ALTER COLUMN effects DROP NOT NULL`); err != nil {
		t.Fatalf("alter item_instances.effects: %v", err)
	}

	if err := applyPostgresSchema(ctx, st.pool, 0); !errors.Is(err, ErrPostgresSchemaIncompatible) {
		t.Fatalf("expected ErrPostgresSchemaIncompatible, got %v", err)
	}
}
