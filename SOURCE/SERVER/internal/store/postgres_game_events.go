package store

import (
	"context"
	_ "embed"
	"encoding/hex"
	"errors"
	"expvar"
	"fmt"
	"log"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"wydgo/internal/model"
)

// The economy history (DOCS/server/staff-operations.md, WP8). The shared
// account writer calls this file in the transaction that changes the accounts,
// so the events and the change commit or fail together.

//go:embed postgres_game_events.sql
var postgresGameEventsSchema string

var (
	metricEconomyEvents        = expvar.NewInt("postgres_economy_events_total")
	metricEconomyUnknown       = expvar.NewInt("postgres_economy_unknown_reason_total")
	metricEconomyContextErrors = expvar.NewInt("postgres_economy_context_errors_total")
	metricEconomyRejected      = expvar.NewInt("postgres_economy_rejected_writes_total")
	economyUnknownLogged       sync.Map
)

// savedAccountPayload keeps the stored password hash, because the stored row is
// its only authority. A game session holds the hash that it loaded at login, and
// the website can replace the stored one during that session.
const savedAccountPayload = `EXCLUDED.payload ||
	jsonb_strip_nulls(jsonb_build_object('passwordHash', stored.payload->'passwordHash'))`

// upsertAccountSQL returns a row only if the write changed the account. A write
// without a change therefore reads nothing more. The subqueries see the row as
// it was before this statement.
//
// The first write of an account always changes its version. It can then record
// the starter items of the website, also if the player changed nothing.
//
// history_gold is the gold that the history already explains. A direct payload
// edit does not change it, so the next write records the difference.
const upsertAccountSQL = `
	INSERT INTO accounts AS stored(name_key, payload, history_gold)
	VALUES ($1,$2,$3)
	ON CONFLICT (name_key) DO UPDATE SET
		payload=` + savedAccountPayload + `,
		history_gold=EXCLUDED.history_gold,
		version=stored.version+1,
		updated_at=now()
	WHERE stored.payload IS DISTINCT FROM ` + savedAccountPayload + ` OR stored.history_gold <> EXCLUDED.history_gold
		OR stored.version=1
	RETURNING COALESCE((SELECT old.history_gold FROM accounts old WHERE old.name_key=$1), 0),
		CASE WHEN stored.version=2 THEN (SELECT old.payload FROM accounts old WHERE old.name_key=$1) END`

// economyHistory collects the previous state of one write.
type economyHistory struct {
	channel byte
	gold    []uint64 // previous recorded gold of each snapshot
	// registered holds starter items that no transaction recorded yet.
	registered []economyHoldings
}

func newEconomyHistory(snapshots []*accountSnapshot, channel byte) *economyHistory {
	history := &economyHistory{channel: channel, gold: make([]uint64, len(snapshots))}
	for i, snapshot := range snapshots {
		history.gold[i] = snapshot.gold
	}
	return history
}

func (h *economyHistory) upsertAccount(ctx context.Context, tx pgx.Tx, i int, snapshot *accountSnapshot) error {
	var gold int64
	var first []byte
	err := tx.QueryRow(ctx, upsertAccountSQL, snapshot.key, snapshot.payload, int64(snapshot.gold)).Scan(&gold, &first)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	h.gold[i] = uint64(gold)
	if first == nil {
		return nil
	}
	// The registration website stores the starter items only in the payload.
	// The first game write records them before it records its own changes.
	return h.registeredItems(ctx, tx, snapshot.key, first)
}

func (h *economyHistory) registeredItems(ctx context.Context, tx pgx.Tx, key string, payload []byte) error {
	// The write replaces this payload. A defect in it cannot stop the write.
	var acc model.Account
	err := decodeAccountJSON(payload, &acc)
	var stored economyHoldings
	if err == nil {
		repairLegacyAlternateFaceUIDs(&acc)
		stored, err = economyHoldingsOf(&acc)
	}
	if err != nil {
		metricEconomyContextErrors.Add(1)
		log.Printf("ERROR: economy history: first payload of account %q: %v", key, err)
		return nil
	}
	if len(stored.Items) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT replace(uid::text,'-','') FROM item_instances WHERE account_key=$1`, key)
	if err != nil {
		return err
	}
	recorded := make(map[string]bool)
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return err
		}
		recorded[uid] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	missing := economyHoldings{Account: key}
	for _, item := range stored.Items {
		uid, err := model.NormalizeItemUID(item.UID)
		// An old payload can hold an item without an identity. The write gives it
		// one, and the comparison then records a creation.
		if err == nil && uid != "" && !recorded[uid] {
			item.UID, recorded[uid] = uid, true
			missing.Items = append(missing.Items, item)
		}
	}
	if len(missing.Items) != 0 {
		h.registered = append(h.registered, missing)
	}
	return nil
}

func (item *postgresItem) economy() economyItem {
	return economyItem{UID: item.uid, Index: item.index, Effects: item.effects,
		ActivatedUnix: item.activatedUnix, ExpiresUnix: item.expiresUnix, Location: item.location}
}

// record derives and stores the events of the write. removed holds the previous
// ledger rows that changed, and stored the changed items, by account key.
func (h *economyHistory) record(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot,
	removed, stored map[string][]economyItem, createOnly bool) error {
	changed := len(removed) != 0 || len(stored) != 0 || len(h.registered) != 0
	for i, snapshot := range snapshots {
		changed = changed || h.gold[i] != snapshot.gold
	}
	if !changed {
		return nil
	}
	var operation *model.EconomyOperation
	before, after := make([]economyHoldings, len(snapshots)), make([]economyHoldings, len(snapshots))
	for i, snapshot := range snapshots {
		before[i] = economyHoldings{Account: snapshot.key, Gold: h.gold[i], Items: removed[snapshot.key]}
		after[i] = economyHoldings{Account: snapshot.key, Gold: snapshot.gold, Items: stored[snapshot.key]}
		if operation == nil {
			operation = snapshot.economy
		}
	}
	if operation == nil {
		operation = &model.EconomyOperation{}
		if createOnly {
			operation.Reason = model.EconomyReasonRegistration
		}
	}
	if len(h.registered) != 0 {
		start := make([]economyHoldings, len(h.registered))
		for i, account := range h.registered {
			start[i].Account = account.Account
			for j := range before {
				if before[j].Account == account.Account {
					before[j].Items = append(before[j].Items, account.Items...)
				}
			}
		}
		events, err := deriveEconomyEvents(start, h.registered, nil, nil)
		if err != nil {
			return rejectEconomy(err)
		}
		if err := h.insert(ctx, tx, &model.EconomyOperation{Reason: model.EconomyReasonRegistration,
			Channel: operation.Channel}, events); err != nil {
			return err
		}
	}
	events, err := deriveEconomyEvents(before, after, economyGroundItems(operation.Picked), economyGroundItems(operation.Dropped))
	if err != nil {
		return rejectEconomy(err)
	}
	return h.insert(ctx, tx, operation, events)
}

// rejectEconomy refuses a write whose states contradict each other, for example
// one identity at two places. Nothing was committed, so the caller keeps the
// previous state. A missing reason or label never comes here.
func rejectEconomy(err error) error {
	metricEconomyRejected.Add(1)
	return err
}

// economyGroundItems drops an object without a canonical identity. Its change
// is then a creation or a destruction, which the history still shows.
func economyGroundItems(items []model.EconomyGroundItem) []economyGroundItem {
	result := make([]economyGroundItem, 0, len(items))
	for _, ground := range items {
		uid, err := model.NormalizeItemUID(ground.Item.UID)
		if err != nil || uid == "" || ground.Item.Index == 0 {
			metricEconomyContextErrors.Add(1)
			log.Printf("ERROR: economy history: ground item %d of account %q has no identity", ground.Item.Index, ground.Account)
			continue
		}
		ground.Item.UID = uid
		result = append(result, economyGroundItem{Account: ground.Account, Item: economyItemOf(ground.Item, economyGround)})
	}
	return result
}

func observeUnknownEconomyReason(operation *model.EconomyOperation) {
	metricEconomyUnknown.Add(1)
	label := string(operation.Reason) + "/" + operation.Detail
	if _, logged := economyUnknownLogged.LoadOrStore(label, true); !logged {
		log.Printf("ERROR: economy history: operation %q has no known reason; recorded as %q",
			label, model.EconomyReasonUnknown)
	}
}

func economyUUID(uid string) pgtype.UUID {
	var value pgtype.UUID
	if len(uid) == 2*len(value.Bytes) {
		_, err := hex.Decode(value.Bytes[:], []byte(uid))
		value.Valid = err == nil
	}
	return value
}

func (h *economyHistory) insert(ctx context.Context, tx pgx.Tx, operation *model.EconomyOperation, events []economyEvent) error {
	if len(events) == 0 {
		return nil
	}
	reason := operation.Reason.Known()
	if reason == model.EconomyReasonUnknown {
		observeUnknownEconomyReason(operation)
	}
	channel := operation.Channel
	if channel == 0 {
		channel = h.channel
	}
	n := len(events)
	kinds, accounts, counterparts, locations := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	characters, items, related := make([]pgtype.UUID, n), make([]pgtype.UUID, n), make([]pgtype.UUID, n)
	indices, effects := make([]int32, n), make([][]byte, n)
	expires, deltas, balances := make([]int64, n), make([]int64, n), make([]int64, n)
	for i := range events {
		event := &events[i]
		kinds[i], accounts[i], counterparts[i], locations[i] = string(event.Kind), event.Account, event.Counterpart, event.Location
		characters[i] = economyUUID(operation.Actors[event.Account])
		items[i], related[i] = economyUUID(event.ItemUID), economyUUID(event.RelatedUID)
		indices[i] = int32(event.ItemIndex)
		if event.ItemIndex != 0 {
			effects[i] = event.Effects[:]
		}
		expires[i], deltas[i], balances[i] = event.ExpiresUnix, event.Delta, event.BalanceAfter
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO game_events(operation_id,ordinal,channel,reason,detail,kind,account_key,character_uid,
			counterpart,location,item_uid,related_uid,item_index,effects,expires_unix,delta,balance_after)
		SELECT operation.id,e.position-1,$1,$2,$3,e.kind,e.account,e.character,
			e.counterpart,e.location,e.item,e.related,e.item_index,e.effects,e.expires,e.delta,e.balance
		FROM (SELECT gen_random_uuid() AS id OFFSET 0) operation,
			unnest($4::text[],$5::text[],$6::uuid[],$7::text[],$8::text[],$9::uuid[],$10::uuid[],
				$11::integer[],$12::bytea[],$13::bigint[],$14::bigint[],$15::bigint[]) WITH ORDINALITY
			AS e(kind,account,character,counterpart,location,item,related,item_index,effects,expires,delta,balance,position)
		ORDER BY e.position`,
		int16(channel), string(reason), operation.Detail, kinds, accounts, characters, counterparts, locations,
		items, related, indices, effects, expires, deltas, balances)
	if err != nil {
		return fmt.Errorf("store: record economy history: %w", err)
	}
	metricEconomyEvents.Add(int64(n))
	return nil
}

// closeGroundDropsSQL ends the history of dropped objects that no longer exist.
// Only a drop without a later event of the same identity is open, so a
// repetition adds nothing. A null UID list selects the open drops of the last
// seven days before the newest event, so an old history does not delay a start.
const closeGroundDropsSQL = `
	INSERT INTO game_events(operation_id,ordinal,channel,reason,kind,account_key,location,item_uid,item_index,effects,
		expires_unix,delta,balance_after)
	SELECT gen_random_uuid(),0,dropped.channel,'ground',$1,dropped.account_key,dropped.location,dropped.item_uid,
		dropped.item_index,dropped.effects,dropped.expires_unix,0,0
	FROM game_events dropped
	WHERE dropped.kind='ground_drop' AND ($2=0 OR dropped.channel=$2)
		AND ($3::uuid[] IS NULL OR dropped.item_uid=ANY($3::uuid[]))
		AND ($3::uuid[] IS NOT NULL OR dropped.created_at >=
			(SELECT newest.created_at FROM game_events newest ORDER BY newest.id DESC LIMIT 1) - interval '7 days')
		AND NOT EXISTS (SELECT 1 FROM game_events later WHERE later.item_uid=dropped.item_uid AND later.id>dropped.id)
	ORDER BY dropped.id`

// RecordGroundExpiry records that objects dropped by players expired. It never
// blocks the World. If the process ends first, the next start records the same
// objects as lost.
func (s *PostgresStore) RecordGroundExpiry(channel byte, uids []string) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	ids := make([]pgtype.UUID, 0, len(uids))
	for _, uid := range uids {
		if id := economyUUID(uid); id.Valid {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	return s.enqueue(postgresWriteJob{
		label: "economy history: ground expiry " + uids[0],
		run: func() error {
			ctx, cancel := s.postgresContext()
			defer cancel()
			tag, err := s.pool.Exec(ctx, closeGroundDropsSQL, string(economyGroundExpiry), int16(channel), ids)
			metricEconomyEvents.Add(tag.RowsAffected())
			return err
		},
	})
}

// recordLostGroundDrops runs after the process fence. Ground objects exist only
// in the ended process, so its open drops are lost. A failure delays the record
// to the next start and never stops the server.
func (s *PostgresStore) recordLostGroundDrops(ctx context.Context, channel byte) {
	tag, err := s.pool.Exec(ctx, closeGroundDropsSQL, string(economyGroundLost), int16(channel), nil)
	if err != nil {
		metricEconomyContextErrors.Add(1)
		log.Printf("ERROR: economy history: record lost ground items: %v", err)
		return
	}
	metricEconomyEvents.Add(tag.RowsAffected())
	if lost := tag.RowsAffected(); lost != 0 {
		log.Printf("store: recorded %d ground item(s) lost with the previous process", lost)
	}
}
