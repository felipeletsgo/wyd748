package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestLoadPremiumCatalogRejectsCorruptPersistedValues(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	if _, err := st.pool.Exec(ctx, `INSERT INTO premium_shop(singleton,version,entries,updated_by)
		VALUES(true,4294967296,'[]'::jsonb,'coverage')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadPremiumCatalog(ctx); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("LoadPremiumCatalog() error = %v, want out-of-range version", err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE premium_shop SET version=1,entries='[{"slot":"bad"}]'::jsonb WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadPremiumCatalog(ctx); err == nil || !strings.Contains(err.Error(), "corrupted premium catalog") {
		t.Fatalf("LoadPremiumCatalog() error = %v, want corrupt catalog error", err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE premium_shop SET entries='[{"slot":0,"item":{"index":0},"price":1}]'::jsonb WHERE singleton`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadPremiumCatalog(ctx); err == nil || !strings.Contains(err.Error(), "invalid premium catalog") {
		t.Fatalf("LoadPremiumCatalog() error = %v, want invalid catalog error", err)
	}
}

func TestDonateSummaryReturnsPendingCreditAndLedgerReadErrors(t *testing.T) {
	for _, table := range []string{"donate_credits", "donate_ledger"} {
		t.Run(table, func(t *testing.T) {
			st, ctx := newIsolatedPostgresStoreForCoverage(t)
			suffix := time.Now().UnixNano() % 100_000_000_000
			owner := postgresTestAccount(fmt.Sprintf("d%011d", suffix), "DonateCoverage", model.Item{Index: 4011})
			if err := st.CreateAccount(owner); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = st.pool.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(owner.Name))
			})
			if _, err := st.pool.Exec(ctx, "DROP TABLE "+table+" CASCADE"); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DonateSummary(ctx, owner.Name, 10); err == nil || !strings.Contains(err.Error(), table) {
				t.Fatalf("DonateSummary() error = %v, want missing %s failure", err, table)
			}
		})
	}
}
