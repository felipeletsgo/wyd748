package store

import (
	"context"
	"errors"
	"math"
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
		VALUES(true,$1,'[]'::jsonb,'coverage')`, int64(math.MaxUint32-1)); err != nil {
		t.Fatal(err)
	}
	last, err := st.SavePremiumCatalog(ctx, math.MaxUint32-1, nil, "last-editor")
	if err != nil || last.Version != math.MaxUint32 {
		t.Fatalf("save at last supported revision returned %+v %v", last, err)
	}
	if _, err := st.SavePremiumCatalog(ctx, math.MaxUint32, nil, "staff"); !errors.Is(err, ErrPremiumCatalogExhausted) {
		t.Fatalf("SavePremiumCatalog() error = %v, want version exhaustion", err)
	}
	catalog, err := st.LoadPremiumCatalog(ctx)
	if err != nil || catalog.Version != math.MaxUint32 || catalog.UpdatedBy != "last-editor" || !catalog.UpdatedAt.Equal(last.UpdatedAt) {
		t.Fatalf("exhausted edit modified the catalog: %+v %v", catalog, err)
	}
	if _, err := st.SavePremiumCatalog(ctx, math.MaxUint32-1, nil, "staff"); !errors.Is(err, ErrPremiumCatalogStale) {
		t.Fatalf("stale revision at the boundary returned %v", err)
	}
}
