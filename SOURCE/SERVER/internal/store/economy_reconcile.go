package store

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"wydgo/internal/model"
)

// Economy audit (DOCS/server/operations.md, "Economy audit and alerts"). It
// compares the history, the accounts, the item rows and the Donate ledger in
// one snapshot. It never writes: its connection accepts only reads. The history
// cut (economy_cut.go) follows a clean audit on a second connection.

// economyAuditLock permits one audit process for each database.
const economyAuditLock int64 = 0x5759444155444954

const (
	economyAuditBatch            = 50 // accounts read together
	economyAuditStatementTimeout = 30 * time.Second
	economyAuditMaxRowless       = 200_000
)

// ErrEconomyAuditBusy reports that another process owns the audit.
var ErrEconomyAuditBusy = errors.New("store: another process runs the economy audit")

// Difference kinds. Two durable records contradict each other.
const (
	EconomyDifferenceGold       = "gold"               // history sum, payload gold
	EconomyDifferenceUnits      = "item_units"         // history sum, payload units of one index
	EconomyDifferenceMissing    = "item_missing"       // the item row exists, the payload item does not
	EconomyDifferenceUnrecorded = "item_unrecorded"    // the payload item exists, the item row does not
	EconomyDifferenceChanged    = "item_changed"       // the item row has another index, effect or deadline
	EconomyDifferenceIdentity   = "item_identity"      // the payload item has no valid UID
	EconomyDifferenceRepeated   = "item_repeated"      // one account holds the UID more than once
	EconomyDifferenceTwoOwners  = "item_two_owners"    // two accounts hold the UID
	EconomyDifferenceDonate     = "donate"             // last ledger balance, payload balance
	EconomyDifferencePayload    = "account_unreadable" // the payload does not decode
	EconomyDifferencePayment    = "payment"            // Donate of a paid order, sum of its credits
	EconomyDifferenceReview     = "payment_review"     // the provider contradicts the order
)

// EconomyDifference is one contradiction. Expected comes from the history, the
// item rows or the ledger. Actual comes from the account payload.
type EconomyDifference struct {
	Kind, Account, Other, ItemUID string // Other is an account, or the order of a payment
	ItemIndex                     uint16
	Expected, Actual              int64
}

// Growth kinds. The records agree, but the operation needs an explanation.
const (
	EconomyGrowthItem         = "unexplained_item"
	EconomyGrowthGold         = "unexplained_gold"
	EconomyGrowthGoldHour     = "gold_per_hour"
	EconomyGrowthDoublePickup = "double_pickup"
)

type EconomyGrowth struct {
	Kind, Account, Reason, Detail, ItemUID string
	ItemIndex                              uint16
	Hour                                   time.Time // start of the hour, only for gold_per_hour
	Amount                                 int64
}

// EconomyAuditConfig holds operator limits. They are not game rules.
type EconomyAuditConfig struct {
	// GoldPerHour reports an account that creates more gold in one clock hour.
	// Zero reports none, but MaxGoldHour still shows the largest value.
	GoldPerHour int64
	// MinUnexplainedUnits is the smallest item gain that the audit reports.
	MinUnexplainedUnits int64
	// MaxRows limits each list of the report. The totals stay exact.
	MaxRows int
}

type EconomyAuditReport struct {
	// Until is the database time of the snapshot. The next audit starts here.
	// Since is the start of the growth report.
	Since, Until    time.Time
	Duration        time.Duration
	Accounts, Items int
	// Pending counts accounts of the website that no game write recorded yet.
	// PendingItems counts items that receive their record with the next write.
	PendingAccounts, PendingItems int
	DifferenceTotal, GrowthTotal  int
	// HistoryDifferences omits the payment kinds. They compare only the payment
	// tables, so the item and gold history is no evidence for them.
	HistoryDifferences int
	Differences        []EconomyDifference
	Growth             []EconomyGrowth
	MaxGoldHour        int64
}

// EconomyAuditor owns one connection outside the game pool. The connection
// holds the advisory lock, so one process stays the runner until it ends.
type EconomyAuditor struct {
	store *PostgresStore
	cfg   EconomyAuditConfig
	conn  *pgx.Conn
	pause bool // a history difference that game_event_cut does not have yet
}

func (s *PostgresStore) NewEconomyAuditor(cfg EconomyAuditConfig) *EconomyAuditor {
	return &EconomyAuditor{store: s, cfg: cfg}
}

// Close ends the connection and releases the lock.
func (a *EconomyAuditor) Close() {
	if a.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = a.conn.Close(ctx)
		a.conn = nil
	}
}

// connect opens a connection with the limits of the background work. The
// application name stays, so the instance fence also ends this backend.
func (a *EconomyAuditor) connect(ctx context.Context, parameters map[string]string) (*pgx.Conn, error) {
	config := a.store.pool.Config().ConnConfig.Copy()
	config.RuntimeParams["statement_timeout"] = fmt.Sprint(economyAuditStatementTimeout.Milliseconds())
	config.RuntimeParams["lock_timeout"] = "1000"
	config.RuntimeParams["idle_in_transaction_session_timeout"] = "60000"
	config.RuntimeParams["max_parallel_workers_per_gather"] = "0"
	for name, value := range parameters {
		config.RuntimeParams[name] = value
	}
	return pgx.ConnectConfig(ctx, config)
}

func (a *EconomyAuditor) acquire(ctx context.Context) error {
	if a.conn != nil && !a.conn.IsClosed() {
		return nil
	}
	conn, err := a.connect(ctx, map[string]string{"default_transaction_read_only": "on"})
	if err != nil {
		return err
	}
	a.conn = conn
	var owner bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, economyAuditLock).Scan(&owner); err != nil {
		return err
	}
	if !owner {
		return ErrEconomyAuditBusy
	}
	return nil
}

// Run does one audit. since limits the growth report to newer events. After an
// error the connection closes, so another process can take the lock.
func (a *EconomyAuditor) Run(ctx context.Context, since time.Time) (report *EconomyAuditReport, err error) {
	complete := false
	defer func() {
		if !complete { // This also covers a panic.
			a.Close()
		}
	}()
	if a.pause { // Another process can own the audit now, and it must also see the pause.
		// A batch of that process can hold the row for the time of one statement.
		conn, err := a.connect(ctx, map[string]string{"lock_timeout": fmt.Sprint(economyCutTimeout.Milliseconds())})
		if err != nil {
			return nil, err
		}
		err = a.savePause(ctx, conn)
		_ = conn.Close(ctx)
		if err != nil {
			return nil, err
		}
	}
	if err := a.acquire(ctx); err != nil {
		return nil, err
	}
	started := time.Now()
	tx, err := a.conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() {
		// A lost network path must not keep this goroutine and the lock.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = tx.Rollback(ctx)
	}()
	run := economyAudit{tx: tx, cfg: a.cfg, report: &EconomyAuditReport{}, rowless: make(map[[16]byte]string)}
	// The first audit after a long stop continues where the last one ended, less
	// the time of a transaction that was open then. The cut keeps the events that
	// a growth finding needs for the same time. Without an earlier audit, since stays.
	if err := tx.QueryRow(ctx, `SELECT now(), least($1::timestamptz, greatest(now() - $2::interval,
			COALESCE((SELECT audited_at - interval '5 minutes' FROM game_event_cut), $1::timestamptz)))`,
		since, EconomyCutLong).Scan(&run.report.Until, &since); err != nil {
		return nil, err
	}
	run.report.Since = since
	for after, more := "", true; more; {
		batch := time.Now()
		if after, more, err = run.accounts(ctx, after); err != nil {
			return nil, err
		}
		// Leave half of the time to the game, which shares the processor.
		select {
		case <-time.After(min(time.Since(batch), time.Second)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := run.payments(ctx); err != nil {
		return nil, err
	}
	if err := run.growth(ctx, since); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	run.report.Duration = time.Since(started)
	complete = true
	return run.report, nil
}

type economyAudit struct {
	tx     pgx.Tx
	cfg    EconomyAuditConfig
	report *EconomyAuditReport
	// rowless maps a payload UID without an item row to its first account.
	rowless map[[16]byte]string
	listed  map[[2]string]int
}

// lists limits the rows of each kind and of each account in it. One account
// with many findings must not hide the others.
func (r *economyAudit) lists(kind, account string) bool {
	const accountRows = 5
	if r.listed == nil {
		r.listed = make(map[[2]string]int)
	}
	all, own := [2]string{kind}, [2]string{kind, "account " + account}
	if r.listed[all] >= r.cfg.MaxRows || r.listed[own] >= accountRows {
		return false
	}
	r.listed[all]++
	r.listed[own]++
	return true
}

func (r *economyAudit) differs(difference EconomyDifference) {
	r.report.DifferenceTotal++
	if difference.Kind != EconomyDifferencePayment && difference.Kind != EconomyDifferenceReview {
		r.report.HistoryDifferences++
	}
	if r.lists(difference.Kind, difference.Account) {
		r.report.Differences = append(r.report.Differences, difference)
	}
}

func (r *economyAudit) grows(growth EconomyGrowth) {
	r.report.GrowthTotal++
	if r.lists(growth.Kind, growth.Account) {
		r.report.Growth = append(r.report.Growth, growth)
	}
}

// auditAccount collects the four records of one account.
type auditAccount struct {
	key      string
	payload  []byte
	version  int64
	recorded bool             // the history has an event of a game write
	history  map[uint16]int64 // index 0 is gold
	rows     map[string]economyItem
	donate   int64 // last ledger balance
}

// each reads a query and calls visit after each row is scanned into targets.
func (r *economyAudit) each(ctx context.Context, sql string, args, targets []any, visit func() error) error {
	rows, err := r.tx.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, targets, visit)
	return err
}

func (r *economyAudit) accounts(ctx context.Context, after string) (last string, more bool, err error) {
	var batch []*auditAccount
	var keys []string
	byKey := make(map[string]*auditAccount, economyAuditBatch)
	var row auditAccount
	if err := r.each(ctx, `SELECT name_key, payload-'passwordHash', version FROM accounts
		WHERE name_key > $1 ORDER BY name_key LIMIT $2`, []any{after, economyAuditBatch},
		[]any{&row.key, &row.payload, &row.version}, func() error {
			account := &auditAccount{key: row.key, payload: append([]byte(nil), row.payload...), version: row.version,
				history: map[uint16]int64{}, rows: map[string]economyItem{}}
			batch, keys, byKey[account.key] = append(batch, account), append(keys, account.key), account
			return nil
		}); err != nil || len(batch) == 0 {
		return "", false, err
	}
	var key string
	var index int32
	var amount int64
	var recorded bool
	// Older events with this name belong to a deleted account. The cut keeps the
	// sums of the events that it removed, each with the account of its time.
	if err := r.each(ctx, `SELECT account_key, item_index, sum(delta)::bigint, bool_or(recorded) FROM (
			SELECT e.account_key, e.item_index, e.delta, e.reason <> 'opening' AS recorded
			FROM accounts a JOIN game_events e ON e.account_key=a.name_key AND e.created_at >= a.created_at
			WHERE a.name_key=ANY($1)
			UNION ALL SELECT t.account_key, t.item_index, t.delta, t.reason <> 'opening'
			FROM accounts a JOIN game_event_totals t ON t.account_key=a.name_key AND t.account_since = a.created_at
			WHERE a.name_key=ANY($1)) history
		GROUP BY 1, 2`, []any{keys}, []any{&key, &index, &amount, &recorded}, func() error {
		account := byKey[key]
		account.history[uint16(index)] = amount
		account.recorded = account.recorded || recorded
		return nil
	}); err != nil {
		return "", false, err
	}
	var uid pgtype.UUID
	var item economyItem
	var effects []byte
	if err := r.each(ctx, `SELECT account_key, uid, item_index, effects, activated_unix, expires_unix
		FROM item_instances WHERE account_key=ANY($1)`, []any{keys},
		[]any{&key, &uid, &index, &effects, &item.ActivatedUnix, &item.ExpiresUnix}, func() error {
			item.UID, item.Index = hex.EncodeToString(uid.Bytes[:]), uint16(index)
			copy(item.Effects[:], effects)
			byKey[key].rows[item.UID] = item
			return nil
		}); err != nil {
		return "", false, err
	}
	if err := r.each(ctx, `SELECT DISTINCT ON (account_key) account_key, balance_after FROM donate_ledger
		WHERE account_key=ANY($1) ORDER BY account_key, id DESC`, []any{keys}, []any{&key, &amount}, func() error {
		byKey[key].donate = amount
		return nil
	}); err != nil {
		return "", false, err
	}
	var unmatched []rowlessItem
	for _, account := range batch {
		unmatched = append(unmatched, r.compare(account)...)
	}
	return keys[len(keys)-1], len(batch) == economyAuditBatch, r.findOwners(ctx, unmatched)
}

// rowlessItem is a payload item without an item row of its account.
type rowlessItem struct {
	account string
	item    economyItem
	pending bool
}

// compare checks one account and returns its items without an item row.
func (r *economyAudit) compare(account *auditAccount) []rowlessItem {
	r.report.Accounts++
	var stored model.Account
	if err := decodeAccountJSON(account.payload, &stored); err != nil {
		r.differs(EconomyDifference{Kind: EconomyDifferencePayload, Account: account.key})
		return nil
	}
	repairLegacyAlternateFaceUIDs(&stored)
	// The website stores the starter items only in the payload, and it stores no
	// gold. The first game write records these items.
	pending := account.version == 1 && !account.recorded
	if pending {
		r.report.PendingAccounts++
	}
	gold := int64(accountGold(&stored))
	if account.history[0] != gold {
		r.differs(EconomyDifference{Kind: EconomyDifferenceGold, Account: account.key, Expected: account.history[0], Actual: gold})
	}
	if account.donate != int64(stored.Donate) {
		r.differs(EconomyDifference{Kind: EconomyDifferenceDonate, Account: account.key,
			Expected: account.donate, Actual: int64(stored.Donate)})
	}

	units, seen := make(map[uint16]int64), make(map[string]bool)
	var rowless []rowlessItem
	for ref := range accountItemRefs(&stored) {
		r.report.Items++
		item := economyItemOf(*ref.item, ref.location)
		uid, err := model.NormalizeItemUID(item.UID)
		// An old payload can hold an alternate face without its own identity.
		face := strings.HasSuffix(ref.location, "/alt-face[0]")
		if uid == "" && err == nil && item.Index != 0 && (pending || face) {
			r.report.PendingItems++
			continue
		}
		units[item.Index] += item.units()
		problem := EconomyDifference{Account: account.key, ItemUID: uid, ItemIndex: item.Index, Expected: 1, Actual: 1}
		if uid == "" || item.Index == 0 {
			problem.Kind = EconomyDifferenceIdentity
			r.differs(problem)
			continue
		}
		if seen[uid] {
			problem.Kind, problem.Actual = EconomyDifferenceRepeated, 2
			r.differs(problem)
			continue
		}
		seen[uid] = true
		item.UID = uid
		row, exists := account.rows[uid]
		if !exists {
			if pending {
				r.report.PendingItems++
				units[item.Index] -= item.units()
			}
			rowless = append(rowless, rowlessItem{account.key, item, pending})
			continue
		}
		delete(account.rows, uid)
		if row.Index != item.Index || row.Effects != item.Effects ||
			row.ActivatedUnix != item.ActivatedUnix || row.ExpiresUnix != item.ExpiresUnix {
			problem.Kind, problem.Expected, problem.Actual = EconomyDifferenceChanged, row.units(), item.units()
			r.differs(problem)
		}
	}
	for uid, row := range account.rows {
		r.differs(EconomyDifference{Kind: EconomyDifferenceMissing, Account: account.key, ItemUID: uid, ItemIndex: row.Index, Expected: 1})
	}
	delete(account.history, 0)
	delete(units, 0) // An empty slot with an identity is already reported.
	for index, held := range units {
		if expected := account.history[index]; expected != held {
			r.differs(EconomyDifference{Kind: EconomyDifferenceUnits, Account: account.key, ItemIndex: index, Expected: expected, Actual: held})
		}
		delete(account.history, index)
	}
	for index, expected := range account.history {
		if expected != 0 {
			r.differs(EconomyDifference{Kind: EconomyDifferenceUnits, Account: account.key, ItemIndex: index, Expected: expected})
		}
	}
	return rowless
}

// findOwners looks for a second account that holds the same UID. The item rows
// permit one owner, so each duplicate has at least one item without a row.
func (r *economyAudit) findOwners(ctx context.Context, items []rowlessItem) error {
	if len(items) == 0 {
		return nil
	}
	uids := make([]pgtype.UUID, len(items))
	for i := range items {
		uids[i] = economyUUID(items[i].item.UID)
	}
	owners := make(map[[16]byte]string)
	var uid pgtype.UUID
	var owner string
	if err := r.each(ctx, `SELECT uid, account_key FROM item_instances WHERE uid=ANY($1)`, []any{uids},
		[]any{&uid, &owner}, func() error {
			owners[uid.Bytes] = owner
			return nil
		}); err != nil {
		return err
	}
	for i := range items {
		found, id := &items[i], uids[i].Bytes
		other := owners[id]
		if other == "" {
			other = r.rowless[id]
		}
		if other == "" && len(r.rowless) < economyAuditMaxRowless {
			r.rowless[id] = found.account
		}
		difference := EconomyDifference{Kind: EconomyDifferenceUnrecorded, Account: found.account, Other: other,
			ItemUID: found.item.UID, ItemIndex: found.item.Index, Actual: 1}
		if other != "" {
			difference.Kind, difference.Expected, difference.Actual = EconomyDifferenceTwoOwners, 1, 2
		} else if found.pending {
			continue
		}
		r.differs(difference)
	}
	return nil
}

// payments compares each paid order with its credits. The payment process
// writes both, so this process is an independent check.
func (r *economyAudit) payments(ctx context.Context) error {
	difference := EconomyDifference{}
	return r.each(ctx, `SELECT CASE WHEN o.state = 'review' THEN $1 ELSE $2 END, o.account_key, o.order_id::text, o.expected, o.given
		FROM (SELECT p.state, p.account_key, p.order_id, p.created_at, CASE WHEN p.paid_at IS NULL THEN 0 ELSE p.donate - p.reversed_donate END::bigint AS expected,
			COALESCE((SELECT sum(c.amount) FROM donate_credits c WHERE c.payment_order = p.order_id), 0)::bigint AS given
			FROM payment_orders p) o
		WHERE o.state = 'review' OR (o.expected <> o.given AND EXISTS (SELECT 1 FROM accounts a WHERE a.name_key = o.account_key AND a.created_at <= o.created_at)) ORDER BY o.order_id`,
		[]any{EconomyDifferenceReview, EconomyDifferencePayment},
		[]any{&difference.Kind, &difference.Account, &difference.Other, &difference.Expected, &difference.Actual}, func() error {
			r.differs(difference)
			return nil
		})
}

// growth reads the events since the start of the hour that contains since.
func (r *economyAudit) growth(ctx context.Context, since time.Time) error {
	var row EconomyGrowth
	var index int32
	var uid pgtype.UUID
	targets := []any{&row.Account, &row.Reason, &row.Detail, &index, &uid, &row.Hour, &row.Amount}
	for _, query := range []struct {
		kind, sql string
		args      []any
	}{
		// An autosave, a trade and a stack move never create units. The first
		// save of an old account can name its alternate face, which has no value.
		{EconomyGrowthItem, `SELECT account_key, reason, detail, item_index, NULL::uuid, 'epoch'::timestamptz, sum(delta)::bigint
			FROM game_events WHERE created_at >= date_trunc('hour', $1::timestamptz) AND delta > 0
				AND kind IN ('create', 'quantity') AND reason IN ('unknown', 'session', 'trade', 'player_shop', 'stack')
				AND location NOT LIKE '%/alt-face[0]'
			GROUP BY 1, 2, 3, 4 HAVING sum(delta) >= $2 ORDER BY 7 DESC`, []any{since, max(1, r.cfg.MinUnexplainedUnits)}},
		{EconomyGrowthGold, `SELECT account_key, reason, detail, 0, NULL::uuid, 'epoch'::timestamptz, sum(delta)::bigint
			FROM game_events WHERE created_at >= date_trunc('hour', $1::timestamptz) AND delta > 0
				AND kind = 'gold' AND reason IN ('unknown', 'session', 'stack')
			GROUP BY 1, 2, 3 ORDER BY 7 DESC`, []any{since}},
		// The gold of one exchange has the sum zero, or less with a tax.
		{EconomyGrowthGold, `SELECT max(account_key), reason, detail, 0, NULL::uuid, 'epoch'::timestamptz, sum(delta)::bigint
			FROM game_events WHERE created_at >= date_trunc('hour', $1::timestamptz)
				AND kind = 'gold' AND reason IN ('trade', 'player_shop')
			GROUP BY operation_id, 2, 3 HAVING sum(delta) > 0 ORDER BY 7 DESC`, []any{since}},
		{EconomyGrowthDoublePickup, `SELECT account_key, reason, detail, item_index, item_uid, 'epoch'::timestamptz, delta
			FROM game_events pickup WHERE created_at >= date_trunc('hour', $1::timestamptz) AND kind = 'ground_pickup'
				AND (SELECT earlier.kind FROM game_events earlier WHERE earlier.item_uid = pickup.item_uid AND earlier.id < pickup.id
					AND earlier.kind IN ('ground_pickup', 'ground_drop') ORDER BY earlier.id DESC LIMIT 1) = 'ground_pickup'`, []any{since}},
	} {
		if err := r.each(ctx, query.sql, query.args, targets, func() error {
			found := row
			found.Kind, found.ItemIndex = query.kind, uint16(index)
			if uid.Valid {
				found.ItemUID = hex.EncodeToString(uid.Bytes[:])
			}
			r.grows(found)
			return nil
		}); err != nil {
			return err
		}
	}
	// Gold that another player paid is not new gold. The report keeps the
	// largest hour of all accounts, so the operator can select a limit.
	return r.each(ctx, `SELECT account_key, date_trunc('hour', created_at), sum(delta)::bigint
		FROM game_events WHERE created_at >= date_trunc('hour', $1::timestamptz) AND delta > 0 AND kind = 'gold'
			AND reason NOT IN ('opening', 'registration', 'trade', 'player_shop')
		GROUP BY 1, 2 ORDER BY 3 DESC`, []any{since},
		[]any{&row.Account, &row.Hour, &row.Amount}, func() error {
			r.report.MaxGoldHour = max(r.report.MaxGoldHour, row.Amount)
			if r.cfg.GoldPerHour > 0 && row.Amount > r.cfg.GoldPerHour {
				r.grows(EconomyGrowth{Kind: EconomyGrowthGoldHour, Account: row.Account, Hour: row.Hour, Amount: row.Amount})
			}
			return nil
		})
}
