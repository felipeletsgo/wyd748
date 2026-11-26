package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
)

func TestDonateSummaryRejectsInvalidAccountBeforeDatabase(t *testing.T) {
	st := &PostgresStore{}
	for _, account := range []string{"", strings.Repeat("x", 13)} {
		if _, err := st.DonateSummary(context.Background(), account, 10); err == nil || !strings.Contains(err.Error(), "invalid account") {
			t.Fatalf("DonateSummary(%q) error = %v, want invalid account", account, err)
		}
	}
}

func TestDonateSummaryHandlesMissingAccountAndInvalidBalances(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	suffix := time.Now().UnixNano() % 100_000_000_000
	missing := fmt.Sprintf("m%011d", suffix)
	if _, err := st.DonateSummary(ctx, missing, 0); !IsAccountMissing(err) {
		t.Fatalf("DonateSummary() for missing account error = %v", err)
	}
	ownerName := fmt.Sprintf("d%011d", suffix)
	owner := postgresTestAccount(ownerName, "DonateCoverage", model.Item{Index: 4011})
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(owner.Name))
	})
	valid, err := st.DonateSummary(ctx, "  "+strings.ToUpper(owner.Name)+"  ", 101)
	if err != nil || valid.Account != owner.Name || valid.Balance != 0 {
		t.Fatalf("DonateSummary() normalized valid account: %+v err=%v", valid, err)
	}
	for _, balance := range []int64{-1, int64(model.MaxDonateBalance) + 1} {
		if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{donate}',to_jsonb($2::bigint)) WHERE name_key=$1`, owner.Name, balance); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DonateSummary(ctx, owner.Name, 0); err == nil || !strings.Contains(err.Error(), "invalid donate balance") {
			t.Fatalf("DonateSummary() balance %d error = %v, want invalid balance", balance, err)
		}
	}
}

func TestDonateSummaryReturnsClosedPoolError(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	if _, err := (&PostgresStore{pool: pool}).DonateSummary(context.Background(), "valid", 10); err == nil {
		t.Fatal("DonateSummary() accepted a closed pool")
	}
}
