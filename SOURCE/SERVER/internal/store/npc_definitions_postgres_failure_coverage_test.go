package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
)

func newIsolatedPostgresStoreForCoverage(t *testing.T) (*PostgresStore, context.Context) {
	t.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	schema := fmt.Sprintf("wyd_store_cov_%d", time.Now().UnixNano())
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop isolated NPC schema: %v", err)
		}
	})
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatalf("apply isolated PostgreSQL schema: %v", err)
	}
	return newPostgresStore(pool, PostgresConfig{}), ctx
}

func TestLoadNPCDefinitionChangesReturnsQueryFailure(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()

	changes, err := (&PostgresStore{pool: pool}).LoadNPCDefinitionChanges(context.Background(), 1, 0)
	if err == nil || changes != nil {
		t.Fatalf("closed-pool NPC change query returned changes=%+v err=%v", changes, err)
	}
}

func TestLoadNPCDefinitionChangesRejectsCorruptRows(t *testing.T) {
	t.Run("out-of-range identity and version", func(t *testing.T) {
		st, ctx := newIsolatedPostgresStoreForCoverage(t)
		if _, err := st.pool.Exec(ctx, `DROP TABLE npc_definition_revisions`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.pool.Exec(ctx, `CREATE TABLE npc_definition_revisions (
			id bigint NOT NULL, channel_id smallint NOT NULL, npc_name text NOT NULL,
			version bigint NOT NULL, definition_json jsonb NOT NULL, actor text NOT NULL,
			created_at timestamptz NOT NULL
		)`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.pool.Exec(ctx, `INSERT INTO npc_definition_revisions VALUES
			(1, 0, 'ZeroChannel', 2, '{}'::jsonb, 'test', now()),
			(2, 1, 'TooNew', 4294967296, '{}'::jsonb, 'test', now())`); err != nil {
			t.Fatal(err)
		}
		for _, channel := range []uint8{0, 1} {
			if records, err := st.LoadNPCDefinitionChanges(ctx, channel, 0); err == nil || records != nil || !strings.Contains(err.Error(), "out-of-range") {
				t.Fatalf("channel %d corrupt revision result: records=%+v err=%v", channel, records, err)
			}
		}
	})

	t.Run("scan failure", func(t *testing.T) {
		st, ctx := newIsolatedPostgresStoreForCoverage(t)
		if _, err := st.pool.Exec(ctx, `DROP TABLE npc_definition_revisions`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.pool.Exec(ctx, `CREATE TABLE npc_definition_revisions (
			id bigint NOT NULL, channel_id smallint NOT NULL, npc_name text NOT NULL,
			version bigint NOT NULL, definition_json jsonb NOT NULL, actor text NOT NULL,
			created_at text NOT NULL
		)`); err != nil {
			t.Fatal(err)
		}
		if _, err := st.pool.Exec(ctx, `INSERT INTO npc_definition_revisions VALUES
			(3, 1, 'BadTimestamp', 2, '{}'::jsonb, 'test', 'not-a-timestamp')`); err != nil {
			t.Fatal(err)
		}
		if records, err := st.LoadNPCDefinitionChanges(ctx, 1, 0); err == nil || records != nil {
			t.Fatalf("unreadable revision result: records=%+v err=%v", records, err)
		}
	})
}

func TestSyncNPCDefinitionsRejectsCorruptStoredDocument(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	raw := []byte(`{"name":42}`)
	if _, err := st.pool.Exec(ctx, `INSERT INTO npc_definitions
		(channel_id,npc_key,npc_name,source_json,definition_json,source_hash,version)
		VALUES(1,'Corrupt','Corrupt',$1::jsonb,$1::jsonb,$2,1)`, raw, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	err := st.SyncNPCDefinitions(ctx, 1, []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop"}}})
	if err == nil || !strings.Contains(err.Error(), `decode saved NPC "Corrupt"`) {
		t.Fatalf("SyncNPCDefinitions() error = %v, want corrupt saved NPC error", err)
	}
	var count int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM npc_definitions WHERE npc_name='Shop'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed sync changed definitions: count=%d err=%v", count, err)
	}
}

func TestSyncNPCDefinitionsRollsBackWhenRevisionInsertFails(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	seed := []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop", Gold: 1}, Active: true}}
	if err := st.SyncNPCDefinitions(ctx, 1, seed); err != nil {
		t.Fatal(err)
	}
	before, err := st.LoadNPCDefinition(ctx, 1, "Shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `CREATE FUNCTION reject_npc_revision() RETURNS trigger
		LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced NPC revision failure'; END $$;
		CREATE TRIGGER reject_npc_revision BEFORE INSERT ON npc_definition_revisions
		FOR EACH ROW EXECUTE FUNCTION reject_npc_revision()`); err != nil {
		t.Fatal(err)
	}
	seed[0].Definition.Gold = 2
	err = st.SyncNPCDefinitions(ctx, 1, seed)
	if err == nil || !strings.Contains(err.Error(), "forced NPC revision failure") {
		t.Fatalf("SyncNPCDefinitions() error = %v, want forced revision failure", err)
	}
	after, err := st.LoadNPCDefinition(ctx, 1, "Shop")
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != before.Version || string(after.Definition) != string(before.Definition) {
		t.Fatalf("failed source sync was not rolled back: before=%+v after=%+v", before, after)
	}
	var revisions int
	if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM npc_definition_revisions WHERE npc_name='Shop'`).Scan(&revisions); err != nil || revisions != 0 {
		t.Fatalf("failed source sync left revisions: count=%d err=%v", revisions, err)
	}
}

func TestSyncNPCDefinitionsReturnsDatabaseFailures(t *testing.T) {
	t.Run("begin transaction with cancelled context", func(t *testing.T) {
		st, ctx := newIsolatedPostgresStoreForCoverage(t)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		err := st.SyncNPCDefinitions(cancelled, 1, []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop"}}})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("SyncNPCDefinitions() error = %v, want context.Canceled", err)
		}
	})

	t.Run("query missing definition table", func(t *testing.T) {
		st, ctx := newIsolatedPostgresStoreForCoverage(t)
		if _, err := st.pool.Exec(ctx, "DROP TABLE npc_definitions CASCADE"); err != nil {
			t.Fatal(err)
		}
		err := st.SyncNPCDefinitions(ctx, 1, []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop"}}})
		if err == nil || !strings.Contains(err.Error(), "npc_definitions") {
			t.Fatalf("SyncNPCDefinitions() error = %v, want missing table failure", err)
		}
	})

	t.Run("upsert rejected by database", func(t *testing.T) {
		st, ctx := newIsolatedPostgresStoreForCoverage(t)
		if _, err := st.pool.Exec(ctx, `CREATE FUNCTION reject_npc_insert() RETURNS trigger
			LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced NPC write failure'; END $$;
			CREATE TRIGGER reject_npc_insert BEFORE INSERT ON npc_definitions
			FOR EACH ROW EXECUTE FUNCTION reject_npc_insert()`); err != nil {
			t.Fatal(err)
		}
		err := st.SyncNPCDefinitions(ctx, 1, []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop"}, Active: true}})
		if err == nil || !strings.Contains(err.Error(), "forced NPC write failure") {
			t.Fatalf("SyncNPCDefinitions() error = %v, want forced write failure", err)
		}
		var count int
		if err := st.pool.QueryRow(ctx, `SELECT count(*) FROM npc_definitions`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("failed source sync wrote definitions: count=%d err=%v", count, err)
		}
	})
}

func TestLoadNPCDefinitionReportsMissingAndOutOfRangeRows(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	if _, err := st.LoadNPCDefinition(ctx, 1, "Missing"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("LoadNPCDefinition() error = %v, want pgx.ErrNoRows", err)
	}
	rawChannel := []byte(`{"name":"BadChannel"}`)
	rawVersion := []byte(`{"name":"BadVersion"}`)
	if _, err := st.pool.Exec(ctx, `ALTER TABLE npc_definitions
		DROP CONSTRAINT npc_definitions_channel_id_check,
		DROP CONSTRAINT npc_definitions_version_check`); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		channel int
		name    string
		raw     []byte
		version int
	}{
		{channel: 0, name: "BadChannel", raw: rawChannel, version: 1},
		{channel: 1, name: "BadVersion", raw: rawVersion, version: 0},
	} {
		if _, err := st.pool.Exec(ctx, `INSERT INTO npc_definitions
			(channel_id,npc_key,npc_name,source_json,definition_json,source_hash,version)
			VALUES($1,$2,$2,$3::jsonb,$3::jsonb,$4,$5)`, row.channel, row.name, row.raw, strings.Repeat("a", 64), row.version); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.LoadNPCDefinitions(ctx, 0); err == nil || !strings.Contains(err.Error(), "out-of-range identity or version") {
		t.Fatalf("LoadNPCDefinitions() error = %v, want out-of-range channel", err)
	}
	if _, err := st.LoadNPCDefinition(ctx, 1, "BadVersion"); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("LoadNPCDefinition() error = %v, want out-of-range version", err)
	}
}
