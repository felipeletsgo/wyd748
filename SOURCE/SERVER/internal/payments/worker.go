package payments

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"
)

const (
	pollInterval    = time.Second
	outagePause     = 5 * time.Second
	checkoutTime    = time.Hour
	requestTime     = 15 * time.Minute // the player no longer waits for the page
	shortestWait    = 10 * time.Second
	closedInterval  = time.Hour
	lateTime        = 3 * 24 * time.Hour // a delayed payment method can still finish
	paidInterval    = 24 * time.Hour
	reversalTime    = 200 * 24 * time.Hour // refunds and disputes end earlier
	providerTimeout = 45 * time.Second
	databaseTimeout = 10 * time.Second
)

// Worker is the only writer of order terms, states and credits.
type Worker struct {
	Store        *Store
	Provider     Provider
	Catalog      Catalog
	Live         bool
	TestAccounts map[string]bool
}

func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		worked, err := w.Step(ctx)
		pause := time.Duration(0)
		switch {
		case err != nil:
			if ctx.Err() == nil {
				slog.Error("payment check failed", "reason", safeError(err))
			}
			pause = outagePause
		case !worked:
			pause = pollInterval
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

// safeError keeps a database address out of the log.
func safeError(err error) string {
	if errors.Is(err, ErrProviderFailed) || errors.Is(err, ErrProviderRefused) || errors.Is(err, ErrProviderUnavailable) {
		return err.Error()
	}
	return "database or internal error"
}

// Step checks one order. It returns false when no order is due.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	claim, cancel := context.WithTimeout(ctx, databaseTimeout)
	order, err := w.Store.Claim(claim, w.Live)
	cancel()
	if err != nil || order == nil {
		return false, err
	}
	if order.State == StateRequested && order.SessionID == "" {
		err = w.start(ctx, order)
	} else {
		err = w.check(ctx, order)
	}
	if errors.Is(err, ErrSuperseded) {
		err = nil
	}
	return true, err
}

func (w *Worker) start(ctx context.Context, o *Order) error {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	fail := func(problem string) error {
		slog.Warn("payment order failed", "order", o.ID, "problem", problem)
		return w.Store.Fail(ctx, o, problem)
	}
	if o.Now.Sub(o.CreatedAt) > requestTime {
		return fail("no checkout in time")
	}
	if !w.Live && !w.TestAccounts[o.Account] {
		return fail("the account is not in the test list")
	}
	if !o.Priced {
		offer, known := w.Catalog.Find(o.PackageID)
		if !known {
			return fail("unknown package")
		}
		if err := w.Store.SetTerms(ctx, o, w.Live, w.Catalog.Currency, offer); err != nil {
			return err
		}
	}
	session, page, err := w.Provider.CreateCheckout(ctx, Checkout{Key: "wyd-" + o.ID + "-" + strconv.Itoa(int(o.Attempts)),
		OrderID: o.ID, Account: o.Account, Locale: o.Locale, Currency: o.Currency, Donate: o.Donate, Amount: o.Amount,
		Expires: o.CreatedAt.Add(checkoutTime)})
	if errors.Is(err, ErrProviderRefused) {
		return errors.Join(err, fail("the provider refused the checkout"))
	}
	if err != nil {
		return errors.Join(err, w.Store.Retry(ctx, o, 3*time.Second, errors.Is(err, ErrProviderFailed)))
	}
	return w.Store.Open(ctx, o, session, page, shortestWait)
}

func (w *Worker) check(ctx context.Context, o *Order) error {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	payment, err := w.Provider.Payment(ctx, o.SessionID)
	if errors.Is(err, ErrProviderRefused) {
		payment, err = Payment{Problem: "the provider does not know the checkout"}, nil
	}
	if err != nil {
		return errors.Join(err, w.Store.Retry(ctx, o, waitFor(o.Now.Sub(o.CreatedAt), shortestWait, time.Minute), false))
	}
	result := assess(o, payment, w.Live)
	credited, err := w.Store.Settle(ctx, o, result)
	if accountRemoved(err) {
		result = review(o, "the account of the order does not exist")
		credited, err = w.Store.Settle(ctx, o, result)
	}
	if err != nil {
		return err
	}
	if result.State != o.State || credited != 0 {
		slog.Info("payment order", "order", o.ID, "account", o.Account, "state", result.State, "donate", credited, "reversed_amount", result.Reversed)
	}
	if result.State == StateReview {
		slog.Error("payment order needs review", "order", o.ID, "problem", result.Problem)
	}
	return nil
}

// waitFor checks a new order often and an old order seldom. The payments
// arrive on time without a webhook.
func waitFor(age, shortest, longest time.Duration) time.Duration {
	return min(max(age/20, shortest), longest)
}

func review(o *Order, problem string) Settlement {
	next := closedInterval
	if o.Now.Sub(o.CreatedAt) > lateTime {
		next = paidInterval
	}
	return Settlement{State: StateReview, Problem: problem, PaymentIntent: o.PaymentIntent, Next: next}
}

// assess compares the provider with the terms of the order. It never gives
// Donate for a payment that does not agree completely.
func assess(o *Order, p Payment, live bool) Settlement {
	age := o.Now.Sub(o.CreatedAt)
	switch {
	case p.Problem != "":
		return review(o, p.Problem)
	case p.OrderID != o.ID || p.SessionID != o.SessionID || p.Live != live:
		return review(o, "the checkout belongs to another order or mode")
	case p.Amount != o.Amount || p.Currency != o.Currency:
		return review(o, "the checkout has another amount or currency")
	case o.PaymentIntent != "" && p.PaymentIntent != o.PaymentIntent:
		return review(o, "the checkout has another payment")
	case p.Paid:
		result := Settlement{State: StatePaid, PaymentIntent: p.PaymentIntent, Reversed: p.Reversed, Next: waitFor(age, closedInterval, paidInterval)}
		if o.PaidAt != nil && o.Now.Sub(*o.PaidAt) > reversalTime {
			result.Next = 0
		}
		return result
	case o.PaidAt != nil:
		return review(o, "a paid checkout is no longer paid")
	case p.Status == "open":
		return Settlement{State: StateOpen, PaymentIntent: p.PaymentIntent, KeepPage: true, Next: waitFor(age, shortestWait, closedInterval)}
	case p.Status == "complete" && age < lateTime:
		// The player finished the page, and the payment method still works.
		return Settlement{State: StateOpen, PaymentIntent: p.PaymentIntent, Next: waitFor(age, shortestWait, closedInterval)}
	case p.Status == "complete" || p.Status == "expired":
		result := Settlement{State: StateExpired, PaymentIntent: p.PaymentIntent}
		if age < lateTime {
			result.Next = closedInterval
		}
		return result
	default:
		return review(o, "unknown checkout status")
	}
}
