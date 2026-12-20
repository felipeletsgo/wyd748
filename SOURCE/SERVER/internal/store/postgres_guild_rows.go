package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/model"
)

// Guild participant rows (DOCS/server/server-correction-plan.md, W8). Each
// guild is one row; the registry row holds the war state of every channel,
// the Fame reset day and the format versions. A write commits only the rows
// it declares. The export feeds the public guild view.

const postgresGuildRowsSchema = `
CREATE TABLE IF NOT EXISTS guild_rows (
    guild_id    integer PRIMARY KEY CHECK (guild_id BETWEEN 1 AND 65535),
    payload     jsonb NOT NULL,
    name_key    text GENERATED ALWAYS AS (lower(btrim(payload->>'name'))) STORED,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS guild_rows_name_key_idx ON guild_rows(name_key);
CREATE TABLE IF NOT EXISTS guild_registry_state (
    singleton   boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);`

// GuildParticipant names one durable guild row; GuildID 0 is the registry.
// Version is the row version that the writer last read (W9 phase 3): 0
// skips the check, -1 expects no row, and a positive value must match.
// ReadOnly validates the row inside the transaction without rewriting it or
// advancing its version. AbsentMember, when non-empty, validates that no
// guild row contains that character as a member.
type GuildParticipant struct {
	GuildID      uint16
	Version      int64
	ReadOnly     bool
	AbsentMember string
}

func normalizeGuildParticipants(keys []GuildParticipant) ([]GuildParticipant, []string, error) {
	byID := make(map[uint16]GuildParticipant, len(keys))
	seenAbsent := make(map[string]bool)
	var absent []string
	for _, key := range keys {
		if key.AbsentMember != "" {
			name := strings.TrimSpace(key.AbsentMember)
			if name == "" {
				return nil, nil, errors.New("store: empty guild member check")
			}
			lower := strings.ToLower(name)
			if !seenAbsent[lower] {
				seenAbsent[lower] = true
				absent = append(absent, name)
			}
			continue
		}
		if existing, seen := byID[key.GuildID]; seen {
			if !key.ReadOnly {
				existing.ReadOnly = false
			}
			if existing.Version == 0 && key.Version != 0 {
				existing.Version = key.Version
			}
			byID[key.GuildID] = existing
		} else {
			byID[key.GuildID] = key
		}
	}
	rows := make([]GuildParticipant, 0, len(byID))
	for _, key := range byID {
		rows = append(rows, key)
	}
	slices.SortFunc(rows, func(a, b GuildParticipant) int { return int(a.GuildID) - int(b.GuildID) })
	slices.SortFunc(absent, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return rows, absent, nil
}

func guildKeysMutate(keys []GuildParticipant) bool {
	if keys == nil {
		return true
	}
	for _, key := range keys {
		if !key.ReadOnly && key.AbsentMember == "" {
			return true
		}
	}
	return false
}

// ErrGuildRowConflict rejects a versioned guild write whose row another
// process changed after this process read it.
var ErrGuildRowConflict = errors.New("store: guild row changed in another process")

func guildRegistryPayload(registry *model.GuildRegistry) ([]byte, error) {
	header := *registry
	// Keep the original null-or-empty form of the list; rows hold its members.
	if header.Guilds != nil {
		header.Guilds = []model.Guild{}
	}
	return json.Marshal(header)
}

// writeGuildRows commits the declared participants of registry. Nil keys
// write the registry and every guild and delete guilds absent from it.
func writeGuildRows(ctx context.Context, tx pgx.Tx, registry *model.GuildRegistry, keys []GuildParticipant) error {
	if registry == nil {
		return errors.New("store: guild rows need a registry")
	}
	if keys == nil {
		keys = append(keys, GuildParticipant{})
		present := make([]int32, 0, len(registry.Guilds))
		for _, guild := range registry.Guilds {
			keys = append(keys, GuildParticipant{GuildID: guild.ID})
			present = append(present, int32(guild.ID))
		}
		if _, err := tx.Exec(ctx, `DELETE FROM guild_rows WHERE NOT (guild_id = ANY($1::integer[]))`, present); err != nil {
			return err
		}
	}
	rowKeys, absentMembers, err := normalizeGuildParticipants(keys)
	if err != nil {
		return err
	}
	for _, character := range absentMembers {
		var foundID int32
		err := tx.QueryRow(ctx, `SELECT guild_id FROM guild_rows
			WHERE EXISTS (
				SELECT 1 FROM jsonb_array_elements(COALESCE(NULLIF(payload->'members', 'null'::jsonb), '[]'::jsonb)) AS member
				WHERE lower(member->>'character') = lower($1)
			)
			ORDER BY guild_id LIMIT 1`, character).Scan(&foundID)
		if err == nil {
			return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, foundID)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	// changed fails the write when a versioned statement found another
	// process's row version.
	changed := func(tag pgconn.CommandTag, err error, key GuildParticipant) error {
		if err != nil {
			return err
		}
		if key.Version != 0 && tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
		}
		return nil
	}
	for _, key := range rowKeys {
		if key.GuildID == 0 {
			if key.ReadOnly {
				var version int64
				err := tx.QueryRow(ctx, `SELECT version FROM guild_registry_state WHERE singleton=true FOR SHARE`).Scan(&version)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					if key.Version > 0 {
						return fmt.Errorf("%w: guild 0", ErrGuildRowConflict)
					}
				case err != nil:
					return err
				case key.Version < 0:
					return fmt.Errorf("%w: guild 0", ErrGuildRowConflict)
				case key.Version > 0 && version != key.Version:
					return fmt.Errorf("%w: guild 0", ErrGuildRowConflict)
				}
				continue
			}
			payload, err := guildRegistryPayload(registry)
			if err != nil {
				return err
			}
			switch {
			case key.Version > 0:
				tag, err := tx.Exec(ctx, `UPDATE guild_registry_state SET payload=$1,version=version+1,updated_at=now()
					WHERE singleton AND version=$2`, payload, key.Version)
				if err := changed(tag, err, key); err != nil {
					return err
				}
			case key.Version < 0:
				tag, err := tx.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,$1)
					ON CONFLICT(singleton) DO NOTHING`, payload)
				if err := changed(tag, err, key); err != nil {
					return err
				}
			default:
				if _, err := tx.Exec(ctx, `INSERT INTO guild_registry_state(singleton,payload) VALUES(true,$1)
					ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload,
						version=guild_registry_state.version+1,updated_at=now()`, payload); err != nil {
					return err
				}
			}
			continue
		}
		index := slices.IndexFunc(registry.Guilds, func(g model.Guild) bool { return g.ID == key.GuildID })
		if index < 0 {
			if key.ReadOnly {
				if key.Version > 0 {
					return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
				}
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM guild_rows WHERE guild_id=$1)`,
					int32(key.GuildID)).Scan(&exists); err != nil {
					return err
				}
				if exists {
					return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
				}
				continue
			}
			switch {
			case key.Version > 0:
				tag, err := tx.Exec(ctx, `DELETE FROM guild_rows WHERE guild_id=$1 AND version=$2`, int32(key.GuildID), key.Version)
				if err := changed(tag, err, key); err != nil {
					return err
				}
			case key.Version < 0:
				// The guild is absent on both sides.
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM guild_rows WHERE guild_id=$1)`,
					int32(key.GuildID)).Scan(&exists); err != nil {
					return err
				}
				if exists {
					return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
				}
			default:
				if _, err := tx.Exec(ctx, `DELETE FROM guild_rows WHERE guild_id=$1`, int32(key.GuildID)); err != nil {
					return err
				}
			}
			continue
		}
		payload, err := json.Marshal(registry.Guilds[index])
		if err != nil {
			return err
		}
		if key.ReadOnly {
			if key.Version < 0 {
				return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
			}
			var version int64
			var sameIncarnation, samePayload bool
			err := tx.QueryRow(ctx, `SELECT version,
				(payload->>'incarnation') IS NOT DISTINCT FROM ($2::jsonb->>'incarnation'),
				payload = $2::jsonb
				FROM guild_rows WHERE guild_id=$1 FOR SHARE`, int32(key.GuildID), payload).Scan(&version, &sameIncarnation, &samePayload)
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
			}
			if err != nil {
				return err
			}
			if !sameIncarnation || (key.Version > 0 && version != key.Version) || (key.Version == 0 && !samePayload) {
				return fmt.Errorf("%w: guild %d", ErrGuildRowConflict, key.GuildID)
			}
			continue
		}
		switch {
		case key.Version > 0:
			// A recreated guild can have the same row version as the deleted guild.
			tag, err := tx.Exec(ctx, `UPDATE guild_rows SET payload=$2,version=version+1,updated_at=now()
				WHERE guild_id=$1 AND version=$3
				AND (guild_rows.payload->>'incarnation') IS NOT DISTINCT FROM ($2::jsonb->>'incarnation')`,
				int32(key.GuildID), payload, key.Version)
			if err := changed(tag, err, key); err != nil {
				return err
			}
		case key.Version < 0:
			tag, err := tx.Exec(ctx, `INSERT INTO guild_rows(guild_id,payload) VALUES($1,$2)
				ON CONFLICT(guild_id) DO NOTHING`, int32(key.GuildID), payload)
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: %w", ErrGuildRowConflict, err)
			}
			if err := changed(tag, err, key); err != nil {
				return err
			}
		default:
			if _, err := tx.Exec(ctx, `INSERT INTO guild_rows(guild_id,payload) VALUES($1,$2)
				ON CONFLICT(guild_id) DO UPDATE SET payload=EXCLUDED.payload,
					version=guild_rows.version+1,updated_at=now()`, int32(key.GuildID), payload); err != nil {
				return err
			}
		}
	}
	return nil
}

// loadGuildRows rebuilds the registry. ok is false when no registry row
// exists, so callers can fall back to an empty registry.
func loadGuildRows(ctx context.Context, q instanceRowQuerier) (*model.GuildRegistry, bool, error) {
	states, err := readGuildSnapshot(ctx, q, nil)
	if err != nil || len(states) == 0 {
		return nil, false, err
	}
	registry := &model.GuildRegistry{Version: model.GuildRegistryVersion}
	for _, state := range states {
		if state.Header != nil {
			registry = state.Header
			registry.Guilds = nil
			continue
		}
		registry.Guilds = append(registry.Guilds, state.Guild)
	}
	return registry, true, nil
}

// scheduleGuildStateExport keeps the singleton guild_state row current for
// the public view. The newest request wins.
func (s *PostgresStore) scheduleGuildStateExport() {
	if s.sharedGuildExportWake != nil {
		return
	}
	_ = s.enqueue(postgresWriteJob{
		label:            "export public guild state",
		latestDerivedSeq: &s.guildStateExportSeq,
		run:              s.exportGuildSingleton,
	})
}

func (s *PostgresStore) exportGuildSingleton() error {
	ctx, cancel := s.postgresContext()
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	registry, ok, err := loadGuildRows(ctx, tx)
	if err != nil || !ok {
		return err
	}
	if err := writeGuildSingleton(ctx, tx, registry); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func writeGuildSingleton(ctx context.Context, tx pgx.Tx, registry *model.GuildRegistry) error {
	payload, err := json.Marshal(registry)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO guild_state(singleton,payload) VALUES(true,$1)
		ON CONFLICT(singleton) DO UPDATE SET payload=EXCLUDED.payload,
			version=guild_state.version+1,updated_at=now()
		WHERE guild_state.payload IS DISTINCT FROM EXCLUDED.payload`, payload)
	return err
}
