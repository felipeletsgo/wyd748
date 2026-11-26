package game

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/store"
)

func TestSanctionStoreErrorMapsMissingAccount(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	account := fmt.Sprintf("s%011d", time.Now().UnixNano()%100_000_000_000)
	_, _, err = st.AddDonateCredit(ctx, store.DonateCredit{
		Account: account, Amount: 1, Reason: "sanction mapping coverage",
		Source: store.DonateSourceStaff, Actor: "coverage",
	})
	if !store.IsAccountMissing(err) {
		t.Fatalf("missing-account fixture returned %v", err)
	}
	if mapped := sanctionStoreError(err); !errors.Is(mapped, control.ErrUnknownAccount) {
		t.Fatalf("sanctionStoreError() = %v, want ErrUnknownAccount", mapped)
	}
	other := errors.New("database unavailable")
	if mapped := sanctionStoreError(other); mapped != other {
		t.Fatalf("sanctionStoreError changed a storage error: %v", mapped)
	}
}
