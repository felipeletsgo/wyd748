package payments

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

const webhookLimit = 1 << 20

// Recorder stores verified events.
type Recorder interface {
	Record(context.Context, Event) (known bool, err error)
	Ping(context.Context) error
}

// NewHandler serves the public package list and the provider webhook. The
// webhook only requests a check: its content never gives a credit.
func NewHandler(cfg Config, store Recorder) (http.Handler, error) {
	origin, err := url.Parse(cfg.Origin)
	if err != nil {
		return nil, err
	}
	packages, err := json.Marshal(map[string]any{"version": 1, "test": !cfg.Live,
		"currency": cfg.Catalog.Currency, "packages": cfg.Catalog.Packages})
	if err != nil {
		return nil, err
	}
	answer := func(w http.ResponseWriter, code int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body+"\n")
	}
	slots := make(chan struct{}, 8)    // valid events in the database
	readers := make(chan struct{}, 32) // bodies in memory, at most 32 MB
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { answer(w, 200, `{"version":1,"status":"ok"}`) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if store.Ping(ctx) != nil {
			answer(w, 503, `{"error":"Database unavailable"}`)
			return
		}
		answer(w, 200, `{"version":1,"status":"ready"}`)
	})
	mux.HandleFunc("GET /api/payment/v1/packages", func(w http.ResponseWriter, _ *http.Request) { answer(w, 200, string(packages)) })
	mux.HandleFunc("POST /api/payment/v1/stripe", func(w http.ResponseWriter, r *http.Request) {
		if cfg.WebhookSecret == "" {
			answer(w, 404, `{"error":"Webhook not configured"}`)
			return
		}
		if r.Header.Get("Stripe-Signature") == "" {
			answer(w, 400, `{"error":"Invalid event"}`)
			return
		}
		// A slow stranger must not hold a slot of the database.
		select {
		case readers <- struct{}{}:
			defer func() { <-readers }()
		default:
			answer(w, 503, `{"error":"Service busy"}`)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookLimit))
		if err != nil {
			answer(w, 400, `{"error":"Invalid request"}`)
			return
		}
		event, err := ParseEvent(body, r.Header.Get("Stripe-Signature"), cfg.WebhookSecret, time.Now())
		if err != nil {
			slog.Warn("payment webhook refused", "reason", err.Error())
			answer(w, 400, `{"error":"Invalid event"}`)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			answer(w, 503, `{"error":"Service busy"}`)
			return
		}
		// The provider sends the event again after an answer that is not 2xx.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), databaseTimeout)
		defer cancel()
		known, err := store.Record(ctx, event)
		if err != nil {
			slog.Error("payment webhook not stored", "event", event.ID, "order", event.OrderID, "other_checkout", errors.Is(err, errOtherCheckout))
			answer(w, 503, `{"error":"Database unavailable"}`)
			return
		}
		slog.Info("payment webhook", "event", event.ID, "kind", event.Kind, "known", known)
		answer(w, 200, `{"version":1,"status":"received"}`)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != origin.Host {
			answer(w, 403, `{"error":"Invalid host"}`)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}
