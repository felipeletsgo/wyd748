// The account-api command exposes only registration and health. It does not
// know the protocol, world, characters or gameplay; it shares only the account/store layer.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/accountapi"
	"wydgo/internal/store"
)

type accountAPIStore interface {
	account.RegistrationStore
	Ping(context.Context) error
	Close()
}

type accountAPIDependencies struct {
	getenv         func(string) string
	openStore      func(context.Context, store.PostgresConfig) (accountAPIStore, error)
	listenAndServe func(*http.Server) error
	notify         func(chan<- os.Signal, ...os.Signal)
	stop           func(chan<- os.Signal)
	shutdown       func(*http.Server, context.Context) error
}

func main() {
	runMain(os.Args[1:], defaultAccountAPIDependencies(), func(err error) { log.Fatal(err) })
}

func defaultAccountAPIDependencies() accountAPIDependencies {
	return accountAPIDependencies{
		getenv: os.Getenv,
		openStore: func(ctx context.Context, cfg store.PostgresConfig) (accountAPIStore, error) {
			return store.NewPostgresStore(ctx, cfg)
		},
		listenAndServe: func(server *http.Server) error { return server.ListenAndServe() },
		notify:         signal.Notify,
		stop:           signal.Stop,
		shutdown:       func(server *http.Server, ctx context.Context) error { return server.Shutdown(ctx) },
	}
}

func runMain(args []string, deps accountAPIDependencies, fatal func(error)) {
	if err := run(args, deps); err != nil {
		fatal(fmt.Errorf("account-api: %w", err))
	}
}

func run(args []string, deps accountAPIDependencies) error {
	flags := flag.NewFlagSet("account-api", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP address; publish it through an HTTPS proxy")
	databaseURLEnv := flags.String("database-url-env", "WYD_DATABASE_URL",
		"environment variable containing the PostgreSQL URL")
	maxConns := flags.Int("database-max-conns", 4, "maximum PostgreSQL connections")
	requestsPerMinute := flags.Int("requests-per-minute", 10, "registration limit per IP per minute")
	hashConcurrency := flags.Int("hash-concurrency", 4, "maximum concurrent PBKDF2 hashes")
	trustedProxyList := flags.String("trusted-proxies", "127.0.0.0/8,::1/128",
		"CIDR prefixes of proxies allowed to set X-Forwarded-For")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	databaseURL := deps.getenv(*databaseURLEnv)
	if databaseURL == "" {
		return fmt.Errorf("variable %s is empty", *databaseURLEnv)
	}
	st, err := deps.openStore(context.Background(), store.PostgresConfig{
		URL: databaseURL, MaxConns: int32(*maxConns),
	})
	if err != nil {
		return fmt.Errorf("open PostgreSQL: %w", err)
	}
	defer st.Close()
	trustedProxies, err := parseTrustedProxies(*trustedProxyList)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: *addr,
		Handler: accountapi.NewWithConfig(st, accountapi.Config{
			RequestsPerMinute: *requestsPerMinute, HashConcurrency: *hashConcurrency,
			TrustedProxies: trustedProxies, Ready: st.Ping,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	log.Printf("WYD-Go Account API listening on http://%s", *addr)
	errCh := make(chan error, 1)
	go func() { errCh <- deps.listenAndServe(server) }()
	stop := make(chan os.Signal, 1)
	deps.notify(stop, os.Interrupt, syscall.SIGTERM)
	defer deps.stop(stop)
	select {
	case err = <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err = deps.shutdown(server, ctx); err != nil {
			log.Printf("account-api shutdown: %v", err)
		}
	}
	return nil
}

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	trustedProxies := make([]netip.Prefix, 0)
	for _, raw := range strings.Split(value, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, parseErr := netip.ParsePrefix(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", raw, parseErr)
		}
		trustedProxies = append(trustedProxies, prefix)
	}
	return trustedProxies, nil
}
