package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

func TestApplyPostgresSchemaUpgradesVersion14(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_upgrade_%x", time.Now().UnixNano())
	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create isolated migration schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE")
	})

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	poolConfig.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated migration schema")
	}
	defer pool.Close()

	_, err = pool.Exec(ctx, `
		CREATE TABLE schema_migrations (version integer PRIMARY KEY);
		INSERT INTO schema_migrations(version) VALUES (14);
		CREATE TABLE instance_state (singleton boolean PRIMARY KEY, payload jsonb NOT NULL);
		CREATE TABLE guild_state (singleton boolean PRIMARY KEY, payload jsonb NOT NULL);`)
	if err != nil {
		t.Fatalf("prepare version-14 migration fixtures: %v", err)
	}
	if err := applyPostgresSchema(ctx, pool); err != nil {
		t.Fatalf("upgrade schema v14: %v", err)
	}

	var version, instances, channels, guildRows, guildHeaders int
	if err := pool.QueryRow(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM instance_runtime_state),
		(SELECT count(*) FROM instance_channel_state), (SELECT count(*) FROM guild_rows),
		(SELECT count(*) FROM guild_registry_state)`).Scan(&instances, &channels, &guildRows, &guildHeaders); err != nil {
		t.Fatal(err)
	}
	if version != postgresSchemaVersion || instances != 0 || channels != 0 || guildRows != 0 || guildHeaders != 0 {
		t.Fatalf("upgrade result: version=%d runtime=%d channels=%d guilds=%d headers=%d",
			version, instances, channels, guildRows, guildHeaders)
	}
	store := newPostgresStore(pool, PostgresConfig{})
	registry, err := store.LoadGuilds()
	if err != nil || registry.Version != model.GuildRegistryVersion || len(registry.Guilds) != 0 {
		t.Fatalf("missing guild header did not load an empty registry: registry=%+v err=%v", registry, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,'{"version":-1,"guilds":[]}'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadGuilds(); err == nil {
		t.Fatal("invalid guild registry passed validation")
	}
	validGuilds, err := json.Marshal(&model.GuildRegistry{Version: model.GuildRegistryVersion})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE guild_registry_state SET payload=$1 WHERE singleton=true`, validGuilds); err != nil {
		t.Fatal(err)
	}
	if registry, err := store.LoadGuilds(); err != nil || registry.Version != model.GuildRegistryVersion {
		t.Fatalf("valid guild registry failed to load: registry=%+v err=%v", registry, err)
	}
}

func TestApplyPostgresSchemaKeepsVersionWhenInstanceMigrationIsCorrupt(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_corrupt_upgrade_%x", time.Now().UnixNano())
	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create isolated migration schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE")
	})

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	poolConfig.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated migration schema")
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
		CREATE TABLE schema_migrations (version integer PRIMARY KEY);
		INSERT INTO schema_migrations(version) VALUES (14);
		CREATE TABLE instance_state (singleton boolean PRIMARY KEY, payload jsonb NOT NULL);
		INSERT INTO instance_state(singleton,payload) VALUES (true,'[]'::jsonb);
		CREATE TABLE guild_state (
			singleton boolean PRIMARY KEY, payload jsonb NOT NULL,
			updated_at timestamptz NOT NULL DEFAULT now());`)
	if err != nil {
		t.Fatalf("prepare corrupt migration fixture: %v", err)
	}
	if err := applyPostgresSchema(ctx, pool); err == nil || !strings.Contains(err.Error(), "corrupt instance state before migration") {
		t.Fatalf("corrupt legacy snapshot error=%v", err)
	}
	var version int
	if err := pool.QueryRow(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 14 {
		t.Fatalf("failed migration advanced schema to version %d", version)
	}
	var runtimeRows, channelRows int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM information_schema.tables WHERE table_schema=$1 AND table_name='instance_runtime_state'),
		(SELECT count(*) FROM information_schema.tables WHERE table_schema=$1 AND table_name='instance_channel_state')`, schema).Scan(&runtimeRows, &channelRows); err != nil {
		t.Fatal(err)
	}
	if runtimeRows != 0 || channelRows != 0 {
		t.Fatalf("failed migration retained participant tables: runtimes=%d channels=%d", runtimeRows, channelRows)
	}
}

func TestApplyPostgresSchemaRollsBackAndRetriesCorruptGuildMigration(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_corrupt_guild_upgrade_%x", time.Now().UnixNano())
	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatalf("create isolated migration schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE")
	})

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schema
	poolConfig.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated migration schema")
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
		CREATE TABLE schema_migrations (version integer PRIMARY KEY);
		INSERT INTO schema_migrations(version) VALUES (15);
		CREATE TABLE guild_state (singleton boolean PRIMARY KEY, payload jsonb NOT NULL);
		INSERT INTO guild_state(singleton,payload) VALUES (true,'[]'::jsonb);`)
	if err != nil {
		t.Fatalf("prepare corrupt guild migration fixture: %v", err)
	}
	if err := applyPostgresSchema(ctx, pool); err == nil || !strings.Contains(err.Error(), "corrupt guild state before migration") {
		t.Fatalf("corrupt guild snapshot error=%v", err)
	}
	var version, participantTables int
	if err := pool.QueryRow(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema=$1 AND table_name IN ('guild_rows','guild_registry_state')`, schema).Scan(&participantTables); err != nil {
		t.Fatal(err)
	}
	if version != 15 || participantTables != 0 {
		t.Fatalf("failed migration was not rolled back: version=%d participant tables=%d", version, participantTables)
	}

	valid, err := json.Marshal(&model.GuildRegistry{Version: model.GuildRegistryVersion})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE guild_state SET payload=$1 WHERE singleton=true`, valid); err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool); err != nil {
		t.Fatalf("retry repaired guild migration: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != postgresSchemaVersion {
		t.Fatalf("retry schema version=%d, want %d", version, postgresSchemaVersion)
	}
}

func TestApplyPostgresSchemaReturnsAdvisoryLockError(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	if _, err := admin.Exec(ctx, `SELECT pg_advisory_lock($1)`, postgresSchemaAdvisoryLock); err != nil {
		t.Fatalf("hold schema lock for failure test: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, postgresSchemaAdvisoryLock)
	}()

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.MaxConns = 1
	poolConfig.ConnConfig.RuntimeParams["statement_timeout"] = "100ms"
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated pool")
	}
	defer pool.Close()

	applyCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	err = applyPostgresSchema(applyCtx, pool)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "statement timeout") {
		t.Fatalf("advisory lock timeout error=%v", err)
	}
}
