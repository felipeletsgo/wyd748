// payment-api sells Donate (DOCS/protocol/donate-payments.md). It is the only
// process with the provider key. It cannot read or change an account.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/payments"
)

func main() {
	if err := run(); err != nil {
		slog.Error("payment-api stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8084", "literal loopback HTTP listener")
	origin := flag.String("origin", "", "exact public HTTPS origin")
	packages := flag.String("packages", "", "JSON file with the Donate packages")
	flag.Parse()
	if err := control.LoopbackAddress(*addr); err != nil {
		return err
	}
	cfg, err := payments.LoadConfig(os.Getenv, *origin, *packages)
	if err != nil {
		return err
	}
	stopping, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	open, cancel := context.WithTimeout(stopping, 5*time.Second)
	store, err := payments.OpenStore(open, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer store.Close()
	handler, err := payments.NewHandler(cfg, store)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}

	worker := &payments.Worker{Store: store, Provider: payments.NewStripe(cfg.Key, cfg.Origin), Catalog: cfg.Catalog,
		Live: cfg.Live, TestAccounts: cfg.TestAccounts}
	working, stopWorker := context.WithCancel(stopping)
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); worker.Run(working) }()
	defer func() { stopWorker(); <-workerDone }()
	go func() {
		<-working.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	slog.Info("payment-api started", "address", *addr, "origin", *origin, "live", cfg.Live, "webhook", cfg.WebhookSecret != "", "packages", len(cfg.Catalog.Packages))
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
