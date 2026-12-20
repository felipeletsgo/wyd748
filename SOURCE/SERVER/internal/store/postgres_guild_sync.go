package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

// Guild row synchronization (DOCS/server/server-correction-plan.md, W9 phase 3).
// Each committed guild write of a registered game process sends a
// notification with the process name and the written guild IDs. Other
// processes listen and reload those rows; a notification is only a wake-up
// hint, and a versioned write rejects a stale copy.

const guildRowsChannel = "wyd_guild_rows"

// GuildRowState is one guild row as stored. GuildID 0 is the registry
// header; Present is false for a removed guild.
type GuildRowState struct {
	GuildID uint16
	Present bool
	Guild   model.Guild
	Header  *model.GuildRegistry
	Version int64
}

// EnableGuildRowSync makes this process announce its guild writes. Enable it
// only when other game processes share the database.
func (s *PostgresStore) EnableGuildRowSync() { s.guildSync.Store(true) }

// persistGuildRows writes the guild rows and, in a registered process with
// sync enabled, notifies the other processes when the transaction commits.
func (s *PostgresStore) persistGuildRows(ctx context.Context, tx pgx.Tx, registry *model.GuildRegistry, keys []GuildParticipant) error {
	if err := writeGuildRows(ctx, tx, registry, keys); err != nil {
		return err
	}
	process := s.leaseProcess.Load()
	if process == nil || !s.guildSync.Load() {
		return nil
	}
	ids := "*"
	if keys != nil {
		rowKeys, _, err := normalizeGuildParticipants(keys)
		if err != nil {
			return err
		}
		parts := make([]string, 0, len(rowKeys))
		for _, key := range rowKeys {
			if key.ReadOnly {
				continue
			}
			parts = append(parts, strconv.Itoa(int(key.GuildID)))
		}
		if len(parts) == 0 {
			return nil
		}
		ids = strings.Join(parts, ",")
	}
	_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, guildRowsChannel, guildNotice(*process, ids))
	return err
}

// PostgreSQL requires a NOTIFY payload shorter than 8000 bytes.
func guildNotice(process, ids string) string {
	if len(process)+1+len(ids) >= 8000 {
		ids = "*"
	}
	return process + "|" + ids
}

// LoadGuildRowStates reads the named rows, or every row and the header when
// ids is nil. A named guild without a row is returned as not present.
func (s *PostgresStore) LoadGuildRowStates(ids []uint16) ([]GuildRowState, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	return readGuildSnapshot(ctx, s.pool, ids)
}

// Read header and participants under one statement snapshot, including at READ COMMITTED.
func readGuildSnapshot(ctx context.Context, q instanceRowQuerier, ids []uint16) ([]GuildRowState, error) {
	var states []GuildRowState
	header := ids == nil
	wanted := make(map[uint16]bool, len(ids))
	for _, id := range ids {
		if id == 0 {
			header = true
		} else {
			wanted[id] = true
		}
	}
	list := make([]int32, 0, len(wanted))
	for id := range wanted {
		list = append(list, int32(id))
	}
	rows, err := q.Query(ctx, `SELECT 0 AS guild_id,payload,version FROM guild_registry_state WHERE singleton AND $2::boolean
 UNION ALL SELECT guild_id,payload,version FROM guild_rows
 WHERE $1::integer[] IS NULL OR guild_id=ANY($1::integer[]) ORDER BY guild_id`, nilIfAll(ids == nil, list), header)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int32
		var payload []byte
		var version int64
		if err := rows.Scan(&id, &payload, &version); err != nil {
			return nil, err
		}
		if id == 0 {
			var registry model.GuildRegistry
			if err := json.Unmarshal(payload, &registry); err != nil {
				return nil, fmt.Errorf("store: corrupt guild registry: %w", err)
			}
			states = append(states, GuildRowState{Present: true, Header: &registry, Version: version})
			continue
		}
		var guild model.Guild
		if err := json.Unmarshal(payload, &guild); err != nil {
			return nil, fmt.Errorf("store: corrupt guild %d: %w", id, err)
		}
		if int32(guild.ID) != id {
			return nil, fmt.Errorf("store: guild row %d holds guild %d", id, guild.ID)
		}
		delete(wanted, uint16(id))
		states = append(states, GuildRowState{GuildID: uint16(id), Present: true, Guild: guild, Version: version})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id := range wanted {
		states = append(states, GuildRowState{GuildID: id})
	}
	return states, nil
}

func nilIfAll(all bool, list []int32) []int32 {
	if all {
		return nil
	}
	return list
}

// ListenGuildRows calls handle for each guild row notification of another
// process until ctx ends. A nil argument requests a whole-registry refresh.
// Each successful subscription first requests this refresh to cover commits
// between the last registry read and LISTEN.
func (s *PostgresStore) ListenGuildRows(ctx context.Context, self string, handle func(ids []uint16)) {
	listenGuildRows(ctx, self, handle, s.listenGuildRowsOnce, waitGuildRowsRetry)
}

func listenGuildRows(ctx context.Context, self string, handle func(ids []uint16),
	listenOnce func(context.Context, string, func([]uint16)) error, waitRetry func(context.Context)) {
	for ctx.Err() == nil {
		if err := listenOnce(ctx, self, handle); err != nil && ctx.Err() == nil {
			log.Printf("guild row notifications: %v; reconnecting", err)
			waitRetry(ctx)
		}
	}
}

func waitGuildRowsRetry(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
	}
}

func (s *PostgresStore) listenGuildRowsOnce(ctx context.Context, self string, handle func(ids []uint16)) error {
	return s.listen(ctx, guildRowsChannel, func() { handle(nil) }, func(payload string) {
		process, list, ok := strings.Cut(payload, "|")
		if !ok || process == self {
			return
		}
		if list == "*" {
			handle(nil)
			return
		}
		var ids []uint16
		for _, part := range strings.Split(list, ",") {
			if id, err := strconv.ParseUint(part, 10, 16); err == nil {
				ids = append(ids, uint16(id))
			}
		}
		handle(ids)
	})
}
