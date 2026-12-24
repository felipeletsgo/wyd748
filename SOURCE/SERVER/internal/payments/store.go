package payments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Order states (DOCS/protocol/donate-payments.md#order).
const (
	StateRequested = "requested"
	StateOpen      = "open"
	StatePaid      = "paid"
	StateExpired   = "expired"
	StateFailed    = "failed"
	StateReview    = "review"
)

type Order struct {
	ID, Account, PackageID, Locale, State string
	Currency, SessionID, PaymentIntent    string
	Priced                                bool
	Amount                                int64
	Donate                                int32
	Attempts                              int32
	// Checks identifies one claim. An event or a newer claim increases it.
	Checks    int64
	CreatedAt time.Time
	PaidAt    *time.Time
	Now       time.Time // database time of the claim
}

// ErrSuperseded means that an event arrived after the claim. The next claim
// reads the provider again.
var ErrSuperseded = errors.New("payments: a newer event replaced this check")

// errOtherCheckout means that the player paid a checkout that the order does
// not know. The provider repeats the event and reports it to the operator.
var errOtherCheckout = errors.New("payments: the order has another checkout")

// claimTime returns an order to the queue when the process stops during a check.
const claimTime = time.Minute

type Store struct{ pool *pgxpool.Pool }

func OpenStore(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("payments: invalid database configuration")
	}
	cfg.MaxConns = 2
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["application_name"] = "wyd-payment"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err == nil {
		err = pool.Ping(ctx)
	}
	if err != nil {
		if pool != nil {
			pool.Close()
		}
		return nil, errors.New("payments: database unavailable")
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Claim takes the next order that needs a check, or returns nil.
// A player waits for a new order, so it comes before the later checks of paid orders.
func (s *Store) Claim(ctx context.Context, live bool) (*Order, error) {
	var o Order
	err := s.pool.QueryRow(ctx, `UPDATE payment_orders SET checks=checks+1, next_check_at=now()+make_interval(secs => $2)
		WHERE order_id=(SELECT order_id FROM payment_orders WHERE next_check_at<=now() AND (live IS NULL OR live=$1)
			ORDER BY state IN ('paid','review'), next_check_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING order_id::text, account_key, package_id, locale, state, currency, COALESCE(session_id,''), COALESCE(payment_intent,''),
			live IS NOT NULL, amount, donate, attempts, checks, created_at, paid_at, now()`, live, claimTime.Seconds()).
		Scan(&o.ID, &o.Account, &o.PackageID, &o.Locale, &o.State, &o.Currency, &o.SessionID, &o.PaymentIntent,
			&o.Priced, &o.Amount, &o.Donate, &o.Attempts, &o.Checks, &o.CreatedAt, &o.PaidAt, &o.Now)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &o, err
}

func (s *Store) changed(ctx context.Context, sql string, args ...any) error {
	tag, err := s.pool.Exec(ctx, sql, args...)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrSuperseded
	}
	return err
}

// SetTerms fixes the price before the first call to the provider.
func (s *Store) SetTerms(ctx context.Context, o *Order, live bool, currency string, offer Package) error {
	err := s.changed(ctx, `UPDATE payment_orders SET live=$3, currency=$4, amount=$5, donate=$6
		WHERE order_id=$1 AND checks=$2 AND live IS NULL`, o.ID, o.Checks, live, currency, offer.Amount, offer.Donate)
	if err == nil {
		o.Priced, o.Currency, o.Amount, o.Donate = true, currency, offer.Amount, offer.Donate
	}
	return err
}

// Fail ends an order that has no checkout.
func (s *Store) Fail(ctx context.Context, o *Order, problem string) error {
	return s.changed(ctx, `UPDATE payment_orders SET state='failed', problem=$3, next_check_at=NULL
		WHERE order_id=$1 AND checks=$2 AND state='requested'`, o.ID, o.Checks, problem)
}

// Retry selects the next attempt. newKey abandons the idempotency key.
func (s *Store) Retry(ctx context.Context, o *Order, after time.Duration, newKey bool) error {
	return s.changed(ctx, `UPDATE payment_orders SET next_check_at=now()+make_interval(secs => $3), attempts=attempts+$4
		WHERE order_id=$1 AND checks=$2`, o.ID, o.Checks, after.Seconds(), map[bool]int{true: 1}[newKey])
}

func (s *Store) Open(ctx context.Context, o *Order, session, page string, after time.Duration) error {
	return s.changed(ctx, `UPDATE payment_orders SET state='open', session_id=$3, checkout_url=$4,
		next_check_at=now()+make_interval(secs => $5) WHERE order_id=$1 AND checks=$2 AND state='requested'`,
		o.ID, o.Checks, session, page, after.Seconds())
}

// Settlement is the result of one check.
type Settlement struct {
	State, PaymentIntent, Problem string
	Reversed                      int64
	KeepPage                      bool          // the checkout still accepts a payment
	Next                          time.Duration // zero ends the checks
}

// reversedDonate rounds up, so a partial refund never leaves Donate for free.
func reversedDonate(donate int32, amount, reversed int64) int32 {
	if reversed >= amount {
		return donate
	}
	return int32((int64(donate)*reversed + amount - 1) / amount)
}

// Settle writes the state and the missing Donate in one transaction. The
// credit is the difference to the rows that exist, so a repeated check, also
// after a commit without an answer, cannot give it twice.
func (s *Store) Settle(ctx context.Context, o *Order, result Settlement) (credited int64, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var checks, amount int64
	var donate, reversed int32
	if err := tx.QueryRow(ctx, `SELECT checks, amount, donate, reversed_donate FROM payment_orders WHERE order_id=$1 FOR UPDATE`, o.ID).
		Scan(&checks, &amount, &donate, &reversed); err != nil {
		return 0, err
	}
	if checks != o.Checks {
		return 0, ErrSuperseded
	}
	if result.State == StatePaid {
		reversedAmount := min(result.Reversed, amount)
		reversed = reversedDonate(donate, amount, reversedAmount)
		var given, rows int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(amount),0), count(*) FROM donate_credits WHERE payment_order=$1`, o.ID).
			Scan(&given, &rows); err != nil {
			return 0, err
		}
		if credited = int64(donate-reversed) - given; credited != 0 {
			reason := "Donate order paid"
			if credited < 0 {
				reason = "Donate order refunded or disputed"
			} else if rows > 0 {
				reason = "Donate order reversal cancelled"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO donate_credits(account_key, amount, reason, source, actor, request_id, payment_order)
				VALUES ($1,$2,$3,'web','stripe',$4,$5)`, o.Account, credited, reason, fmt.Sprintf("order:%s:%d", o.ID, rows+1), o.ID); err != nil {
				return 0, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE payment_orders SET reversed_amount=$2, reversed_donate=$3, paid_at=COALESCE(paid_at, now())
			WHERE order_id=$1`, o.ID, reversedAmount, reversed); err != nil {
			return 0, err
		}
	}
	var next any
	if result.Next > 0 {
		next = result.Next.Seconds()
	}
	if _, err := tx.Exec(ctx, `UPDATE payment_orders SET state=$2, problem=$3, payment_intent=COALESCE(NULLIF($4,''), payment_intent),
		checkout_url=CASE WHEN $5 THEN checkout_url ELSE '' END, next_check_at=now()+make_interval(secs => $6::double precision)
		WHERE order_id=$1`, o.ID, result.State, result.Problem, result.PaymentIntent, result.KeepPage, next); err != nil {
		return 0, err
	}
	return credited, tx.Commit(ctx)
}

// accountRemoved reports a credit for an account that no longer exists, or for
// a newer account with the same name (payment-privileges.sql).
func accountRemoved(err error) bool {
	var refused *pgconn.PgError
	return errors.As(err, &refused) && refused.Code == "23503"
}

// Record stores a verified event once and requests a check of its order. known
// is false for an event of another product of the same provider account.
func (s *Store) Record(ctx context.Context, event Event) (known bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var order, session string
	var id pgtype.UUID
	_ = id.Scan(event.OrderID) // Another product can send any text. It then matches no order.
	err = tx.QueryRow(ctx, `SELECT order_id::text, COALESCE(session_id,'') FROM payment_orders
		WHERE live=$3 AND (order_id=$1 OR payment_intent=NULLIF($2,'')) FOR UPDATE`,
		id, event.PaymentIntent, event.Live).Scan(&order, &session)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payment_events(event_id, kind, order_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
		event.ID, event.Kind, order)
	if err != nil {
		return false, err
	}
	paid := event.Kind == "checkout.session.completed" || event.Kind == "checkout.session.async_payment_succeeded"
	if paid && event.SessionID != "" && session != "" && session != event.SessionID {
		return false, errOtherCheckout
	}
	if tag.RowsAffected() == 1 {
		// The answer that created the checkout can be lost. Adopt its address when
		// the player paid it. Without a checkout there is nothing to check.
		if _, err := tx.Exec(ctx, `UPDATE payment_orders SET checks=checks+1, next_check_at=now(),
			session_id=COALESCE(session_id, CASE WHEN $2 THEN NULLIF($3,'') END)
			WHERE order_id=$1 AND (state<>'failed' OR session_id IS NOT NULL OR $2)`, order, paid, event.SessionID); err != nil {
			return false, err
		}
	}
	return true, tx.Commit(ctx)
}
