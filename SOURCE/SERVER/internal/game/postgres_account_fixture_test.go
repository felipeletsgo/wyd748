package game

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/store"
)

func newIsolatedAccountStore(t *testing.T) *store.PostgresStore {
	t.Helper()
	st, _ := newIsolatedAccountStoreWithConn(t)
	return st
}

func newIsolatedAccountStoreWithConn(t *testing.T) (*store.PostgresStore, *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	conn, database := isolatedAuditProcessSchema(t, ctx)
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st, conn
}
