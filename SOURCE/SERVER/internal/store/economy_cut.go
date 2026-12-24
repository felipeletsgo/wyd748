package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/control"
)

// Economy history cut (DOCS/server/staff-operations.md, "Retention"). It
// replaces old events by daily sums, so the history stops growing. An item that
// exists keeps its first record, its owners and its attribute changes.
//
// Every event is examined once by each rule, in id order. The end of an item is
// a new event, so the cut finds an item also when it ends after its first
// events were examined. It then removes the complete history of that item.

const (
	economyCutBatch    = 5000 // events examined in one transaction
	economyCutMinBatch = 50   // after statement timeouts
	economyFoldBatch   = 100  // accounts whose daily sums become monthly together
	economyCutMaxPause = time.Second

	// EconomyCutLong is the detail of exchanges and of every reason that is not
	// ordinary. A new reason is thus safe by default.
	EconomyCutLong = 30 * 24 * time.Hour
	// EconomyCutMonthly is the age of a daily sum that becomes a monthly sum.
	EconomyCutMonthly = 90 * 24 * time.Hour
)

// economyCutTimeout limits one statement of the cut. It is a variable for tests.
var economyCutTimeout = economyAuditStatementTimeout

// EconomyCutConfig holds the age of the events that each rule removes.
type EconomyCutConfig struct {
	Short, Long, Monthly time.Duration
	// Off keeps every event. A difference still pauses the cut of another process.
	Off bool
}

type EconomyCutReport struct {
	Removed int64 // events of this run
	// Paused reports that an audit found a difference, now or earlier. The
	// events are evidence, so only an operator continues the cut.
	Paused   bool
	Bytes    int64         // history and sums, with their indexes
	Behind   time.Duration // time since the last complete cut, before this one
	Duration time.Duration
}

const (
	// A record that ends the instance. Its balance is zero.
	economyCutEnds = `('destroy','merge_out','ground_expiry','ground_lost')`
	// The kinds and reasons of an item that one player got and lost. An item that
	// gave units to another one is the origin of these units, so it stays longer.
	economyCutKinds = `('create','destroy','quantity','split_in','merge_in','ground_drop','ground_pickup',
		'ground_expiry','ground_lost')`
	economyCutReasons = `('kill','discard','ground','consumable','shop_sale','shop_purchase','item_expiry','stack','registration')`
	economyCutGold    = `('kill','shop_sale','shop_purchase','npc_service','consumable')`
	economyCutDay     = `(created_at AT TIME ZONE 'UTC')::date`
)

// economyCutSQL removes the events of one batch and adds their sums. $1 and $2
// limit the batch, $3 is the time of the first event that must stay, $4 selects
// the long rule and $5 is the first day with daily sums.
//
// The growth checks of the audit report a stack move that creates units and two
// pickups without a drop between them. The short rule keeps both, and also an
// item that ended twice. The next pickup is compared with the last drop or
// pickup, so the long rule removes a drop and its pickup when it examines the
// next drop. Two pickups without a drop between them stay with the item.
const economyCutSQL = `
	WITH batch AS MATERIALIZED (
		SELECT id, kind, reason, item_uid, balance_after, account_key, delta FROM game_events
		WHERE id > $1 AND id <= $2 AND created_at < $3
	), ended AS MATERIALIZED (
		SELECT DISTINCT item_uid FROM batch b
		WHERE item_uid IS NOT NULL AND balance_after = 0 AND kind IN ` + economyCutEnds + `
			AND NOT EXISTS (SELECT 1 FROM item_instances i WHERE i.uid = b.item_uid)
	), items AS MATERIALIZED (
		SELECT item.ids FROM ended, LATERAL (
			SELECT array_agg(e.id) AS ids FROM game_events e WHERE e.item_uid = ended.item_uid
			HAVING max(e.created_at) < $3 AND (array_agg(e.kind ORDER BY e.id DESC))[1] IN ` + economyCutEnds + `
				AND ($4 OR (min(e.account_key) = max(e.account_key)
					AND bool_and(e.reason IN ` + economyCutReasons + ` AND e.kind IN ` + economyCutKinds + `
						AND NOT (e.reason = 'stack' AND e.kind IN ('create','quantity') AND e.delta > 0))
					AND count(*) FILTER (WHERE e.kind IN ` + economyCutEnds + `) = 1
					AND COALESCE(string_agg(e.kind, ' ' ORDER BY e.id) FILTER (WHERE e.kind IN ('ground_pickup','ground_drop')), '')
						NOT LIKE '%ground_pickup ground_pickup%'))
		) item
	), doomed AS MATERIALIZED (
		SELECT id FROM batch WHERE kind = 'gold' AND ($4 OR reason IN ` + economyCutGold + `)
		UNION SELECT id FROM batch WHERE kind = 'quantity' AND reason = 'consumable' AND delta < 0
		UNION SELECT unnest(ids) FROM items
		-- A split_in event is the first record of a new stack, so it stays. A
		-- merge_out event without a balance is the end of an item, as above.
		UNION SELECT id FROM batch WHERE $4 AND (kind IN ('quantity','split_out','merge_in') OR kind = 'merge_out' AND balance_after > 0)
		UNION SELECT unnest(ARRAY[pickup.id, dropped.id]) FROM batch b, LATERAL (
				SELECT e.id, e.kind, e.account_key, e.created_at FROM game_events e
				WHERE e.item_uid = b.item_uid AND e.id < b.id AND e.kind IN ('ground_drop','ground_pickup')
				ORDER BY e.id DESC LIMIT 1) pickup, LATERAL (
				SELECT e.id, e.kind, e.account_key, e.created_at FROM game_events e
				WHERE e.item_uid = b.item_uid AND e.id < pickup.id ORDER BY e.id DESC LIMIT 1) dropped
			WHERE $4 AND b.kind = 'ground_drop' AND pickup.kind = 'ground_pickup' AND dropped.kind = 'ground_drop'
				AND dropped.account_key = pickup.account_key AND greatest(pickup.created_at, dropped.created_at) < $3
	), removed AS (
		DELETE FROM game_events e USING doomed WHERE e.id = doomed.id
		RETURNING e.account_key, e.created_at, e.reason, e.kind, e.item_index, e.delta
	), stored AS (
		INSERT INTO game_event_totals AS t(account_key, account_since, day, item_index, reason, kind, events, delta, first_at, last_at)
		SELECT r.account_key, COALESCE(a.created_at, 'epoch'),
			CASE WHEN r.day < $5 THEN date_trunc('month', r.day)::date ELSE r.day END,
			r.item_index, r.reason, r.kind, count(*), sum(r.delta), min(r.created_at), max(r.created_at)
		FROM (SELECT *, ` + economyCutDay + ` AS day FROM removed) r
			LEFT JOIN accounts a ON a.name_key = r.account_key AND r.created_at >= a.created_at
		GROUP BY 1, 2, 3, 4, 5, 6
		` + economyTotalsMerge + `
	)
	SELECT count(*) FROM removed`

const economyTotalsMerge = `ON CONFLICT (account_key, account_since, day, item_index, reason, kind) DO UPDATE SET
			events = t.events + EXCLUDED.events, delta = t.delta + EXCLUDED.delta,
			first_at = least(t.first_at, EXCLUDED.first_at), last_at = greatest(t.last_at, EXCLUDED.last_at)`

// economyFoldSQL adds the daily sums of old months to one row for each month.
const economyFoldSQL = `
	WITH daily AS (
		DELETE FROM game_event_totals
		WHERE account_key = ANY($1) AND day < $2 AND day <> date_trunc('month', day)::date
		RETURNING *
	)
	INSERT INTO game_event_totals AS t(account_key, account_since, day, item_index, reason, kind, events, delta, first_at, last_at)
	SELECT account_key, account_since, date_trunc('month', day)::date, item_index, reason, kind,
		sum(events), sum(delta), min(first_at), max(last_at)
	FROM daily GROUP BY 1, 2, 3, 4, 5, 6
	` + economyTotalsMerge

type economyCut struct {
	conn, lock *pgx.Conn
	cfg        EconomyCutConfig
	audit      *EconomyAuditReport
	batch      int
	removed    int64
}

var errEconomyCutPaused = errors.New("store: the history cut is paused")

// Cut removes old events after an audit of this process. It needs the audit
// lock, so call it directly after Run. A difference in the history pauses it.
// A failure loses no work: the position moves with the events of each batch.
func (a *EconomyAuditor) Cut(ctx context.Context, cfg EconomyCutConfig, audit *EconomyAuditReport) (EconomyCutReport, error) {
	var report EconomyCutReport
	if a.store.readOnly {
		return report, errors.New("store: PostgreSQL is read-only")
	}
	if a.conn == nil || audit == nil || audit.Until.IsZero() ||
		!cfg.Off && (cfg.Long < cfg.Short || cfg.Monthly < cfg.Long || cfg.Short < 0) {
		return report, errors.New("store: the history cut needs a complete audit and increasing ages")
	}
	a.pause = a.pause || audit.HistoryDifferences != 0
	started := time.Now()
	// The planner must see the size of each batch, also after many batches. The
	// cut locks nothing that the game changes, so it can wait for its own row.
	limit := fmt.Sprint(economyCutTimeout.Milliseconds())
	conn, err := a.connect(ctx, map[string]string{"plan_cache_mode": "force_custom_plan", "jit": "off",
		"statement_timeout": limit, "lock_timeout": limit})
	if err != nil {
		return report, err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(ctx)
	}()
	// The pause does not need the audit lock, so it comes before any other check.
	if err := a.savePause(ctx, conn); err != nil {
		return report, err
	}
	const size = `SELECT pg_total_relation_size('game_events') + pg_total_relation_size('game_event_totals')`
	var behind float64
	if err := conn.QueryRow(ctx, `UPDATE game_event_cut SET audited_at = greatest(audited_at, $1)
		RETURNING (`+size+`), extract(epoch FROM now() - completed_at)::float8`, audit.Until).Scan(&report.Bytes, &behind); err != nil || cfg.Off {
		return report, err
	}
	report.Behind = time.Duration(behind * float64(time.Second))
	if err := a.conn.Ping(ctx); err != nil {
		a.Close()
		return report, fmt.Errorf("store: the audit lock is lost: %w", err)
	}
	cut := economyCut{conn: conn, lock: a.conn, cfg: cfg, audit: audit, batch: economyCutBatch}
	err = cut.run(ctx)
	if report.Paused = errors.Is(err, errEconomyCutPaused); report.Paused {
		err = nil
	}
	report.Removed = cut.removed
	if err != nil {
		return report, err
	}
	_ = conn.QueryRow(ctx, size).Scan(&report.Bytes) // the cut is complete; the earlier size is enough
	report.Duration = time.Since(started)
	return report, nil
}

// savePause creates the row of the cut and stores a pause of this process. A
// pause that does not reach the database stays here, and the next call of Run
// or Cut repeats it.
func (a *EconomyAuditor) savePause(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, `INSERT INTO game_event_cut(singleton, paused_at) VALUES (true, CASE WHEN $1 THEN now() END)
		ON CONFLICT (singleton) DO UPDATE SET paused_at = COALESCE(game_event_cut.paused_at, EXCLUDED.paused_at)`, a.pause); err != nil {
		return err
	}
	a.pause = false
	return nil
}

func (c *economyCut) run(ctx context.Context) error {
	if err := c.rule(ctx, false, c.cfg.Short); err != nil {
		return err
	}
	if err := c.rule(ctx, true, c.cfg.Long); err != nil {
		return err
	}
	if err := c.fold(ctx); err != nil {
		return err
	}
	_, err := c.conn.Exec(ctx, `UPDATE game_event_cut SET completed_at = now()`)
	return err
}

type economyCutState struct {
	short, long int64
	monthly     time.Time
}

// step runs one small transaction. It ends when this process loses its audit
// lock, because another process can then find a difference. A pause stops the
// cut before the next batch.
func (c *economyCut) step(ctx context.Context, work func(pgx.Tx, economyCutState) error) error {
	started := time.Now()
	err := pgx.BeginTxFunc(ctx, c.conn, pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadWrite}, func(tx pgx.Tx) error {
		var state economyCutState
		var paused bool
		if err := tx.QueryRow(ctx, `SELECT short_id, long_id, monthly_before, paused_at IS NOT NULL FROM game_event_cut FOR UPDATE`).
			Scan(&state.short, &state.long, &state.monthly, &paused); err != nil {
			return err
		}
		if paused {
			return errEconomyCutPaused
		}
		if err := c.lock.Ping(ctx); err != nil {
			return fmt.Errorf("store: the audit lock is lost: %w", err)
		}
		return work(tx, state)
	})
	if err != nil {
		return err
	}
	// Leave half of the time to the game, as the audit does.
	select {
	case <-time.After(min(time.Since(started), economyCutMaxPause)):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// rule examines the events that are older than age. An event that no earlier
// audit examined stays, for example after some days without an audit. A growth
// finding of this event then has its evidence for the next cut.
func (c *economyCut) rule(ctx context.Context, long bool, age time.Duration) error {
	column := "short_id"
	if long {
		column = "long_id"
	}
	before := c.audit.Until.Add(-age)
	if since := c.audit.Since; !since.IsZero() && since.Before(before) {
		before = since
	}
	// An id can commit after a higher one, but never as late as the shortest
	// age. The last old event is thus a safe limit for the position.
	var limit int64
	if err := c.conn.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM game_events
		WHERE created_at = (SELECT max(created_at) FROM game_events WHERE created_at < $1)`, before).Scan(&limit); err != nil {
		return err
	}
	for more := true; more; {
		var removed int64
		err := c.step(ctx, func(tx pgx.Tx, state economyCutState) error {
			last := state.short
			if long {
				last = state.long
			}
			// The clock of the host can move. The batch ends before the first newer
			// event, so the position cannot pass one that is not old yet. An event
			// from the future of the audit would stop it there: it stays forever.
			var next *int64
			if err := tx.QueryRow(ctx, `SELECT max(id) FILTER (WHERE NOT newer), NOT COALESCE(bool_or(newer), true) FROM (
				SELECT id, bool_or(created_at >= $4 AND created_at <= $5) OVER (ORDER BY id) AS newer FROM (
					SELECT id, created_at FROM game_events WHERE id > $1 AND id <= $2 ORDER BY id LIMIT $3) old) batch`,
				last, limit, c.batch, before, c.audit.Until).Scan(&next, &more); err != nil || next == nil {
				return err
			}
			if err := tx.QueryRow(ctx, economyCutSQL, last, *next, before, long, state.monthly).Scan(&removed); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE game_event_cut SET `+column+` = $1, removed = removed + $2`, *next, removed)
			return err
		})
		if slowEconomyBatch(ctx, err) && c.batch > economyCutMinBatch {
			c.batch, more = max(c.batch/10, economyCutMinBatch), true
			continue
		}
		if err != nil {
			return err
		}
		c.removed += removed
	}
	return nil
}

// slowEconomyBatch reports a statement timeout. A smaller batch can then work.
func slowEconomyBatch(ctx context.Context, err error) bool {
	var database *pgconn.PgError
	return errors.As(err, &database) && database.Code == "57014" && ctx.Err() == nil
}

// fold replaces the daily sums of complete old months. It runs once a month.
func (c *economyCut) fold(ctx context.Context) error {
	old := c.audit.Until.Add(-c.cfg.Monthly).UTC()
	before := time.Date(old.Year(), old.Month(), 1, 0, 0, 0, 0, time.UTC)
	var after *string
	batch := economyFoldBatch
	for more := true; more; {
		var last *string
		err := c.step(ctx, func(tx pgx.Tx, state economyCutState) error {
			if more = state.monthly.Before(before); !more {
				return nil
			}
			var accounts []string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(array_agg(account_key), '{}') FROM (SELECT DISTINCT account_key FROM game_event_totals
				WHERE $1::text IS NULL OR account_key > $1 ORDER BY 1 LIMIT $2) batch`, after, batch).Scan(&accounts); err != nil {
				return err
			}
			if len(accounts) == 0 {
				more = false
				_, err := tx.Exec(ctx, `UPDATE game_event_cut SET monthly_before = $1`, before)
				return err
			}
			// The order of the database can differ from the order of Go.
			if err := tx.QueryRow(ctx, `SELECT max(account) FROM unnest($1::text[]) account`, accounts).Scan(&last); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, economyFoldSQL, accounts, before)
			return err
		})
		if slowEconomyBatch(ctx, err) && batch > 1 {
			batch, more = batch/10, true
			continue
		}
		if err != nil {
			return err
		}
		after = last
	}
	return nil
}

// ListEconomyTotals pages the sums of one account, newest day first. A name that
// a removed account used before has the sums of both accounts.
func (s *PostgresStore) ListEconomyTotals(ctx context.Context, q control.EconomyTotalsQuery) (control.EconomyTotalsPage, error) {
	if !q.Valid() {
		return control.EconomyTotalsPage{}, errors.New("store: invalid economy query")
	}
	page := control.EconomyTotalsPage{Version: 1, Entries: []control.EconomyTotal{}}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var paused *time.Time
		if err := tx.QueryRow(ctx, `SELECT now(), (SELECT paused_at FROM game_event_cut)`).Scan(&page.AsOf, &paused); err != nil {
			return err
		}
		page.AsOf, page.CutPaused = page.AsOf.UTC(), paused != nil
		rows, err := tx.Query(ctx, `SELECT to_char(day, 'YYYY-MM-DD'),
				day < COALESCE((SELECT monthly_before FROM game_event_cut), 'epoch') AND day = date_trunc('month', day)::date,
				reason, kind, item_index, events, delta, first_at, last_at
			FROM game_event_totals WHERE account_key = $1
			ORDER BY day DESC, account_since DESC, item_index, reason, kind OFFSET $2 LIMIT $3`, strings.ToLower(q.Account), q.Offset, q.Limit+1)
		if err != nil {
			return err
		}
		var row control.EconomyTotal
		var index int32
		_, err = pgx.ForEachRow(rows, []any{&row.Day, &row.Month, &row.Reason, &row.Kind, &index, &row.Events, &row.Delta, &row.From, &row.To}, func() error {
			row.ItemID, row.From, row.To = uint16(index), row.From.UTC(), row.To.UTC()
			page.Entries = append(page.Entries, row)
			return nil
		})
		return err
	})
	if err != nil {
		return control.EconomyTotalsPage{}, fmt.Errorf("store: read economy totals: %w", err)
	}
	if len(page.Entries) > q.Limit {
		page.Entries, page.NextOffset = page.Entries[:q.Limit], q.Offset+q.Limit
	}
	return page, nil
}
