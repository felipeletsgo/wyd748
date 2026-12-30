package playerportal

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"wydgo/internal/authlimit"
)

// Order is a donation of the signed-in account
// (DOCS/protocol/donate-payments.md). Only the payment process changes it.
type Order struct {
	ID             string     `json:"id"`
	Package        string     `json:"package"`
	State          string     `json:"state"`
	Donate         int32      `json:"donate"`
	ReversedDonate int32      `json:"reversedDonate"`
	Amount         int64      `json:"amount"`
	Currency       string     `json:"currency"`
	CheckoutURL    string     `json:"checkoutUrl"`
	CreatedAt      time.Time  `json:"createdAt"`
	PaidAt         *time.Time `json:"paidAt,omitempty"`
}

// ErrOrderLimit means that the account has too many recent or open orders.
var ErrOrderLimit = errors.New("portal: too many payment orders")

// ErrAccountBanned means that a banned account cannot start a donation.
var ErrAccountBanned = errors.New("portal: the account is banned")

type OrderStore interface {
	RequestOrder(ctx context.Context, username, offer, locale string) (Order, error)
	Orders(ctx context.Context, username string) ([]Order, error)
}

var (
	_              OrderStore = (*Database)(nil)
	orderPackageID            = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

const orderColumns = `SELECT order_id::text, package_id, state, donate, reversed_donate, amount, currency,
	CASE WHEN state='open' THEN checkout_url ELSE '' END, created_at, paid_at FROM payment_orders `

func scanOrder(scan func(...any) error) (o Order, err error) {
	err = scan(&o.ID, &o.Package, &o.State, &o.Donate, &o.ReversedDonate, &o.Amount, &o.Currency, &o.CheckoutURL, &o.CreatedAt, &o.PaidAt)
	return o, err
}

func (d *Database) RequestOrder(ctx context.Context, username, offer, locale string) (Order, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var id pgtype.Text
	if err := d.pool.QueryRow(ctx, `SELECT public.wyd_request_payment_order($1,$2,$3)::text`,
		strings.ToLower(username), offer, locale).Scan(&id); err != nil {
		var refused *pgconn.PgError
		if errors.As(err, &refused) && refused.Code == "WYBAN" { // payment-privileges.sql
			return Order{}, ErrAccountBanned
		}
		return Order{}, err
	}
	if !id.Valid {
		return Order{}, ErrOrderLimit
	}
	return scanOrder(d.pool.QueryRow(ctx, orderColumns+`WHERE order_id=$1::uuid`, id.String).Scan)
}

func (d *Database) Orders(ctx context.Context, username string) ([]Order, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := d.pool.Query(ctx, orderColumns+`WHERE account_key=$1 ORDER BY created_at DESC, order_id LIMIT 20`, strings.ToLower(username))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := []Order{}
	for rows.Next() {
		order, err := scanOrder(rows.Scan)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

func (h *Handler) requestOrder(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(r)
	if !ok || s.Account == "" {
		failure(w, 401, "Sign in to donate")
		return
	}
	var body struct {
		Package string `json:"package"`
		Locale  string `json:"locale"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !orderPackageID.MatchString(body.Package) || body.Locale != "en" && body.Locale != "pt" {
		failure(w, 422, "Invalid package")
		return
	}
	store, ok := h.cfg.Backend.(OrderStore)
	if !ok {
		failure(w, 503, "Payments unavailable")
		return
	}
	if !h.allow("order:"+authlimit.Network(h.peer(r)), 6) || !h.allow("order:global", 60) {
		failure(w, 429, "Please wait before trying again")
		return
	}
	order, err := store.RequestOrder(r.Context(), s.Account, body.Package, body.Locale)
	switch {
	case errors.Is(err, ErrOrderLimit):
		failure(w, 429, "You have too many recent orders. Finish an open order or try again later")
	case errors.Is(err, ErrAccountBanned):
		failure(w, 409, "This account is suspended")
	case err != nil:
		slog.Error("payment order not recorded", "account", s.Account)
		failure(w, 503, "Order not confirmed. Check your order list before you try again")
	default:
		slog.Info("payment order requested", "account", s.Account, "order", order.ID, "package", order.Package)
		reply(w, 201, map[string]any{"version": 1, "order": order})
	}
}

func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.current(r)
	if !ok || s.Account == "" {
		failure(w, 401, "Sign in to see your orders")
		return
	}
	store, ok := h.cfg.Backend.(OrderStore)
	if !ok {
		failure(w, 503, "Payments unavailable")
		return
	}
	orders, err := store.Orders(r.Context(), s.Account)
	if err != nil {
		failure(w, 503, "Orders unavailable")
		return
	}
	reply(w, 200, map[string]any{"version": 1, "orders": orders})
}
