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
	conn, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE accounts (LIKE public.accounts INCLUDING ALL);
		CREATE TABLE character_names (LIKE public.character_names INCLUDING ALL);
		CREATE TABLE characters (LIKE public.characters INCLUDING ALL);
		CREATE TABLE character_states (LIKE public.character_states INCLUDING ALL);
		CREATE TABLE item_instances (LIKE public.item_instances INCLUDING ALL);
		CREATE TABLE instance_channel_state (LIKE public.instance_channel_state INCLUDING ALL);
		CREATE TABLE instance_runtime_state (LIKE public.instance_runtime_state INCLUDING ALL);`)
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st, conn
}
