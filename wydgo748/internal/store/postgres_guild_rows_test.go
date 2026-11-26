package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

// W8 guild rows. Each test runs in a rolled-back transaction with guild IDs
// that other fixtures do not use.

func guildRowsTx(t *testing.T) (pgx.Tx, context.Context) {
	t.Helper()
	_, conn := instanceRowsStore(t) // applies migrations and skips without a database
	ctx := context.Background()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx, ctx
}

func guildRowFame(t *testing.T, tx pgx.Tx, ctx context.Context, id uint16) (int, bool) {
	t.Helper()
	var payload []byte
	err := tx.QueryRow(ctx, `SELECT payload FROM guild_rows WHERE guild_id=$1`, int32(id)).Scan(&payload)
	if err == pgx.ErrNoRows {
		return 0, false
	}
	if err != nil {
		t.Fatal(err)
	}
	var guild model.Guild
	if err := json.Unmarshal(payload, &guild); err != nil {
		t.Fatal(err)
	}
	return int(guild.Fame), true
}

func guildRowVersion(t *testing.T, tx pgx.Tx, ctx context.Context, id uint16) int64 {
	t.Helper()
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_rows WHERE guild_id=$1`, int32(id)).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func guildRegistryVersion(t *testing.T, tx pgx.Tx, ctx context.Context) int64 {
	t.Helper()
	var version int64
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_registry_state WHERE singleton=true`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestGuildRowsKeyedWriteTouchesOnlyDeclaredRows(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	const a, b = 60001, 60002
	registry := func(fameA, fameB uint32, withB bool) *model.GuildRegistry {
		r := &model.GuildRegistry{Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{{ID: a, Name: "W8A", Fame: fameA}}}
		if withB {
			r.Guilds = append(r.Guilds, model.Guild{ID: b, Name: "W8B", Fame: fameB})
		}
		return r
	}
	if err := writeGuildRows(ctx, tx, registry(1, 1, true), []GuildParticipant{{GuildID: a}, {GuildID: b}}); err != nil {
		t.Fatal(err)
	}
	// A stale copy of guild B travels with a write that declares only A.
	if err := writeGuildRows(ctx, tx, registry(2, 9, true), []GuildParticipant{{GuildID: a}}); err != nil {
		t.Fatal(err)
	}
	if fame, _ := guildRowFame(t, tx, ctx, a); fame != 2 {
		t.Fatalf("declared guild fame %d", fame)
	}
	if fame, _ := guildRowFame(t, tx, ctx, b); fame != 1 {
		t.Fatalf("undeclared guild was overwritten: fame %d", fame)
	}
	if err := writeGuildRows(ctx, tx, registry(2, 0, false), []GuildParticipant{{GuildID: b}}); err != nil {
		t.Fatal(err)
	}
	if _, present := guildRowFame(t, tx, ctx, b); present {
		t.Fatal("declared removal kept the guild row")
	}
}

func TestGuildRowsMigrationRebuildsSingleton(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	original := &model.GuildRegistry{Version: model.GuildRegistryVersion, FameResetDay: "2026-11-01",
		Guilds: []model.Guild{{ID: 7, Name: "Seven", Fame: 70, Ally: 3}, {ID: 3, Name: "Three", Fame: 30, Ally: 7}}}
	payload, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{`DELETE FROM guild_rows`, `DELETE FROM guild_registry_state`} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO guild_state(singleton,payload) VALUES(true,$1)
		ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload`, payload); err != nil {
		t.Fatal(err)
	}
	if err := migrateGuildRows(ctx, tx); err != nil {
		t.Fatalf("migration: %v", err)
	}
	rebuilt, ok, err := loadGuildRows(ctx, tx)
	if err != nil || !ok || !equalGuildRegistries(original, rebuilt) || len(rebuilt.Guilds) != 2 || rebuilt.Guilds[0].ID != 3 {
		t.Fatalf("rebuilt registry differs: %+v ok=%t err=%v", rebuilt, ok, err)
	}
	if err := migrateGuildRows(ctx, tx); err == nil {
		t.Fatal("a second migration merged into existing rows")
	}
}

func TestGuildRowsMigrationSkipsMissingSingletonAndRejectsCorruptPayload(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	for _, table := range []string{"guild_rows", "guild_registry_state", "guild_state"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateGuildRows(ctx, tx); err != nil {
		t.Fatalf("migration without a legacy singleton should be a no-op: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO guild_state(singleton,payload) VALUES(true,$1::jsonb)`, `"not a registry"`); err != nil {
		t.Fatal(err)
	}
	if err := migrateGuildRows(ctx, tx); err == nil || !strings.Contains(err.Error(), "corrupt guild state") {
		t.Fatalf("corrupt legacy singleton error=%v", err)
	}
}

func TestGuildRowsMigrationRejectsUnrebuildableSingleton(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	for _, table := range []string{"guild_rows", "guild_registry_state", "guild_state"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table); err != nil {
			t.Fatal(err)
		}
	}
	invalid, err := json.Marshal(&model.GuildRegistry{Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{{ID: 0, Name: "Invalid"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO guild_state(singleton,payload) VALUES(true,$1)`, invalid); err != nil {
		t.Fatal(err)
	}
	if err := migrateGuildRows(ctx, tx); err == nil || !strings.Contains(err.Error(), "do not rebuild") {
		t.Fatalf("unrebuildable singleton migration error=%v", err)
	}
}

func TestGuildRowsMigrationReturnsSchemaAndLookupFailures(t *testing.T) {
	t.Run("canceled schema operation", func(t *testing.T) {
		tx, baseContext := guildRowsTx(t)
		ctx, cancel := context.WithCancel(baseContext)
		cancel()
		if err := migrateGuildRows(ctx, tx); err == nil {
			t.Fatal("migration accepted a canceled schema context")
		}
	})

	t.Run("missing legacy table", func(t *testing.T) {
		tx, ctx := guildRowsTx(t)
		if _, err := tx.Exec(ctx, `DROP TABLE guild_state CASCADE`); err != nil {
			t.Fatal(err)
		}
		if err := migrateGuildRows(ctx, tx); err == nil {
			t.Fatal("migration accepted a missing legacy singleton table")
		}
	})
}

func TestGuildRowsVersionedWritesFenceStaleInsertAndDelete(t *testing.T) {
	tx, ctx := guildRowsTx(t)
	const existingID, insertedID, absentID = 64011, 64012, 64013
	registry := func(guilds ...model.Guild) *model.GuildRegistry {
		return &model.GuildRegistry{Version: model.GuildRegistryVersion, FameResetDay: "2026-11-01", Guilds: guilds}
	}
	initial := registry(model.Guild{ID: existingID, Name: "Versioned", Fame: 1})
	if err := writeGuildRows(ctx, tx, initial, []GuildParticipant{{GuildID: existingID}, {}}); err != nil {
		t.Fatal(err)
	}
	rowVersion := guildRowVersion(t, tx, ctx, existingID)
	headerVersion := guildRegistryVersion(t, tx, ctx)

	staleUpdate := registry(model.Guild{ID: existingID, Name: "Versioned", Fame: 2})
	if err := writeGuildRows(ctx, tx, staleUpdate, []GuildParticipant{{GuildID: existingID, Version: rowVersion + 1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale guild update error=%v", err)
	}
	if fame, _ := guildRowFame(t, tx, ctx, existingID); fame != 1 {
		t.Fatalf("stale update changed guild fame to %d", fame)
	}
	if err := writeGuildRows(ctx, tx, staleUpdate, []GuildParticipant{{GuildID: existingID, Version: rowVersion}}); err != nil {
		t.Fatalf("current guild update: %v", err)
	}
	rowVersion++
	if got := guildRowVersion(t, tx, ctx, existingID); got != rowVersion {
		t.Fatalf("guild version=%d, want %d", got, rowVersion)
	}

	if err := writeGuildRows(ctx, tx, staleUpdate, []GuildParticipant{{Version: headerVersion + 1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale registry update error=%v", err)
	}
	updatedHeader := registry(model.Guild{ID: existingID, Name: "Versioned", Fame: 2})
	if err := writeGuildRows(ctx, tx, updatedHeader, []GuildParticipant{{Version: headerVersion}}); err != nil {
		t.Fatalf("current registry update: %v", err)
	}

	withInserted := registry(
		model.Guild{ID: existingID, Name: "Versioned", Fame: 2},
		model.Guild{ID: insertedID, Name: "Optimistic", Fame: 3})
	if err := writeGuildRows(ctx, tx, withInserted, []GuildParticipant{{GuildID: insertedID, Version: -1}}); err != nil {
		t.Fatalf("insert absent guild: %v", err)
	}
	if err := writeGuildRows(ctx, tx, withInserted, []GuildParticipant{{GuildID: insertedID, Version: -1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("duplicate optimistic insert error=%v", err)
	}
	if err := writeGuildRows(ctx, tx, withInserted, []GuildParticipant{{GuildID: absentID, Version: -1}}); err != nil {
		t.Fatalf("confirm absent guild remains absent: %v", err)
	}
	if err := writeGuildRows(ctx, tx, registry(), []GuildParticipant{{GuildID: insertedID, Version: -1}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("optimistic delete of a present guild error=%v", err)
	}
	if err := writeGuildRows(ctx, tx, registry(), []GuildParticipant{{GuildID: insertedID, Version: 2}}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("stale versioned delete error=%v", err)
	}
	if err := writeGuildRows(ctx, tx, registry(), []GuildParticipant{{GuildID: insertedID, Version: 1}}); err != nil {
		t.Fatalf("current versioned delete: %v", err)
	}
	if _, present := guildRowFame(t, tx, ctx, insertedID); present {
		t.Fatal("current versioned delete kept the guild row")
	}
}

func TestLoadGuildRowsRejectsCorruptPayloadsAndMismatchedIDs(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(*testing.T, pgx.Tx, context.Context)
		wantError string
	}{
		{
			name: "corrupt registry header",
			setup: func(t *testing.T, tx pgx.Tx, ctx context.Context) {
				if _, err := tx.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,'[]'::jsonb)
					ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload`); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "corrupt guild registry",
		},
		{
			name: "corrupt guild payload",
			setup: func(t *testing.T, tx pgx.Tx, ctx context.Context) {
				if _, err := tx.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,'{}'::jsonb)
					ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload`); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO guild_rows(guild_id,payload) VALUES(64002,'[]'::jsonb)`); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "corrupt guild 64002",
		},
		{
			name: "payload ID differs from row key",
			setup: func(t *testing.T, tx pgx.Tx, ctx context.Context) {
				if _, err := tx.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,'{}'::jsonb)
					ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload`); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO guild_rows(guild_id,payload) VALUES(64002,'{"id":64003}'::jsonb)`); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "guild row 64002 holds guild 64003",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx, ctx := guildRowsTx(t)
			if _, err := tx.Exec(ctx, `DELETE FROM guild_rows WHERE guild_id IN (64002,64003)`); err != nil {
				t.Fatal(err)
			}
			test.setup(t, tx, ctx)
			_, _, err := loadGuildRows(ctx, tx)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("loadGuildRows error = %v, want %q", err, test.wantError)
			}
		})
	}
}
