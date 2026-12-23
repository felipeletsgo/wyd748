package store

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

func TestApplyPostgresSchemaFreshAndCurrentVersion(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_coverage_%x", time.Now().UnixNano())
	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to test database")
	}
	defer admin.Close(context.Background())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE")
	}()

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	poolConfig.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated schema pool")
	}
	defer pool.Close()
	ready := make(chan error, 2)
	for range 2 {
		go func() { ready <- applyPostgresSchema(ctx, pool, 0) }()
	}
	for range 2 {
		if err := <-ready; err != nil {
			t.Fatalf("initialize fresh schema concurrently: %v", err)
		}
	}
	var version int
	var markers int
	if err := pool.QueryRow(ctx, "SELECT COALESCE(MAX(version),0), count(*) FROM schema_migrations").Scan(&version, &markers); err != nil {
		t.Fatal(err)
	}
	if version != postgresSchemaVersion || markers != 1 {
		t.Fatalf("schema version=%d and markers=%d, want %d and one marker", version, markers, postgresSchemaVersion)
	}
	st := newPostgresStore(pool, PostgresConfig{})
	state := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion,
		NightmarePartyRuns: map[string]int{"coverage-window": 2}, GambleJackpot: 7}
	if err := st.SaveInstanceState(state); err != nil {
		t.Fatalf("save instance state: %v", err)
	}
	loaded, err := st.LoadInstanceState()
	if err != nil || loaded.NightmarePartyRuns["coverage-window"] != 2 || loaded.GambleJackpot != 7 {
		t.Fatalf("loaded instance state=%+v err=%v", loaded, err)
	}
	state.GambleJackpot = 9
	if err := st.SaveGameStateWithInstanceState(nil, state); err != nil {
		t.Fatalf("save combined game state: %v", err)
	}
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatalf("reapplying current schema failed: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES ($1)", postgresSchemaVersion+1); err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool, 0); err == nil {
		t.Fatal("newer schema version was accepted")
	}
}

func TestApplyPostgresSchemaRejectsOldVersionWithoutChangingData(t *testing.T) {
	pool, ctx := newSchemaBootstrapPool(t)
	if _, err := pool.Exec(ctx, `CREATE TABLE schema_migrations(version int PRIMARY KEY);
		INSERT INTO schema_migrations VALUES (21);
		CREATE TABLE accounts(name_key text PRIMARY KEY);
		INSERT INTO accounts VALUES ('old-account');`); err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool, 0); err == nil || !strings.Contains(err.Error(), "schema v21") {
		t.Fatalf("old schema returned %v", err)
	}
	var version, accounts int
	var created bool
	if err := pool.QueryRow(ctx, `SELECT MAX(version),
		(SELECT count(*) FROM accounts WHERE name_key = 'old-account'),
		to_regclass('channel_tickets') IS NOT NULL FROM schema_migrations`).Scan(&version, &accounts, &created); err != nil {
		t.Fatal(err)
	}
	if version != 21 || accounts != 1 || created {
		t.Fatalf("old database changed: version=%d accounts=%d ticket table=%t", version, accounts, created)
	}
}

func TestApplyPostgresSchemaReturnsAcquireErrorForClosedPool(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()

	if err := applyPostgresSchema(context.Background(), pool, 0); err == nil {
		t.Fatal("schema setup accepted a closed connection pool")
	}
}
