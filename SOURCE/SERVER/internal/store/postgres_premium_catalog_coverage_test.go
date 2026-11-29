package store

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
)

func TestSavePremiumCatalogRejectsReadOnlyAndInvalidEntries(t *testing.T) {
	if _, err := (&PostgresStore{readOnly: true}).SavePremiumCatalog(context.Background(), 0, nil, "staff"); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only SavePremiumCatalog() error = %v", err)
	}
	invalid := []PremiumCatalogEntry{{Slot: 27, Item: model.Item{Index: 1}, Price: 1}}
	if _, err := (&PostgresStore{}).SavePremiumCatalog(context.Background(), 0, invalid, "staff"); err == nil {
		t.Fatal("SavePremiumCatalog accepted an invalid entry without checking it")
	}
}

func TestSavePremiumCatalogReportsClosedPoolAndVersionExhaustion(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	if _, err := (&PostgresStore{pool: pool}).SavePremiumCatalog(context.Background(), 0, nil, "staff"); err == nil {
		t.Fatal("SavePremiumCatalog accepted a closed pool")
	}

	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	if _, err := st.pool.Exec(ctx, `INSERT INTO premium_shop(singleton,version,entries,updated_by)
		VALUES(true,4294967295,'[]'::jsonb,'coverage')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePremiumCatalog(ctx, ^uint32(0), []PremiumCatalogEntry{}, "staff"); err == nil || !strings.Contains(err.Error(), "version exhausted") {
		t.Fatalf("SavePremiumCatalog() error = %v, want version exhaustion", err)
	}
}
