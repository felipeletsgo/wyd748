package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/control"
)

// ListEconomyEvents pages the item and gold history newest first by id.
// An item search also returns the events that name the item as the other side
// of a split or merge. The conditions are constant, so each search uses its index.
func (s *PostgresStore) ListEconomyEvents(ctx context.Context, q control.EconomyQuery) (control.EconomyPage, error) {
	if !q.Valid() {
		return control.EconomyPage{}, errors.New("store: invalid economy query")
	}
	var where []string
	var args []any
	add := func(condition string, value any) {
		args = append(args, value)
		where = append(where, strings.ReplaceAll(condition, "?", fmt.Sprintf("$%d", len(args))))
	}
	if q.ItemUID != "" {
		add("(item_uid = ?::text::uuid OR related_uid = ?::text::uuid)", q.ItemUID)
	}
	if q.Account != "" {
		add("account_key = ?", q.Account)
	}
	if !q.From.IsZero() {
		add("created_at >= ?", q.From)
	}
	if !q.To.IsZero() {
		add("created_at < ?", q.To)
	}
	if q.ItemUID == "" && q.Account == "" {
		// The time index gives the id limits. Without them, the scan reads all
		// events outside the range. The addition keeps min and max on that index.
		where = append(where, `id BETWEEN (SELECT min(id+0) FROM game_events WHERE created_at >= $1 AND created_at < $2)
			AND (SELECT max(id+0) FROM game_events WHERE created_at >= $1 AND created_at < $2)`)
	}
	if q.Before != 0 {
		add("id < ?", q.Before)
	}
	args = append(args, q.Limit+1)
	entries, asOf, err := readHistory(ctx, s, "", auditStamp, `
		SELECT id, created_at, replace(operation_id::text, '-', '') AS operation, channel, reason, detail, kind, account_key,
			COALESCE(replace(character_uid::text, '-', ''), '') AS character, counterpart, location,
			COALESCE(replace(item_uid::text, '-', ''), '') AS item, COALESCE(replace(related_uid::text, '-', ''), '') AS related,
			item_index, COALESCE(effects, ''::bytea) AS effects, expires_unix, delta, balance_after
		FROM game_events WHERE `+strings.Join(where, " AND ")+fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args)),
		func(row pgx.Row) (control.EconomyEvent, error) {
			var e control.EconomyEvent
			var index int32
			var effects []byte
			err := row.Scan(&e.ID, &e.At, &e.OperationID, &e.Channel, &e.Reason, &e.Detail, &e.Kind, &e.Account,
				&e.CharacterUID, &e.Counterpart, &e.Location, &e.ItemUID, &e.RelatedUID, &index, &effects,
				&e.ExpiresUnix, &e.Delta, &e.BalanceAfter)
			e.At, e.ItemID, e.Effects = e.At.UTC(), uint16(index), make([]int, len(effects))
			for i, value := range effects {
				e.Effects[i] = int(value)
			}
			return e, err
		}, args...)
	if err != nil {
		return control.EconomyPage{}, err
	}
	page := control.EconomyPage{Version: 1, Entries: entries, AsOf: asOf.UTC()}
	if len(entries) > q.Limit {
		page.Entries = entries[:q.Limit]
		page.NextBefore = page.Entries[q.Limit-1].ID
	}
	return page, nil
}
