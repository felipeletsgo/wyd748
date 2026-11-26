package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type accountAPITestStore struct {
	pingErr error
	closed  int
}

func (s *accountAPITestStore) AccountNameExists(string) (bool, error) { return false, nil }
func (s *accountAPITestStore) CreateAccount(*model.Account) error     { return nil }
func (s *accountAPITestStore) Ping(context.Context) error             { return s.pingErr }
func (s *accountAPITestStore) Close()                                 { s.closed++ }

func accountAPITestDependencies(st *accountAPITestStore) accountAPIDependencies {
	return accountAPIDependencies{
		getenv: func(name string) string {
			if name == "TEST_DATABASE_URL" || name == "WYD_DATABASE_URL" {
				return "postgres://test.invalid/wyd"
			}
			return ""
		},
		openStore: func(context.Context, store.PostgresConfig) (accountAPIStore, error) {
			return st, nil
		},
		listenAndServe: func(*http.Server) error { return http.ErrServerClosed },
		notify:         func(chan<- os.Signal, ...os.Signal) {},
		stop:           func(chan<- os.Signal) {},
		shutdown:       func(*http.Server, context.Context) error { return nil },
	}
}

func TestAccountAPIRunReturnsSetupErrors(t *testing.T) {
	openErr := errors.New("database unavailable")
	tests := []struct {
		name string
		args []string
		deps func(*accountAPITestStore) accountAPIDependencies
		want string
	}{
		{
			name: "unknown flag",
			args: []string{"-not-a-flag"},
			deps: accountAPITestDependencies,
			want: "flag provided but not defined",
		},
		{
			name: "empty database URL",
			deps: func(st *accountAPITestStore) accountAPIDependencies {
				deps := accountAPITestDependencies(st)
				deps.getenv = func(string) string { return "" }
				return deps
			},
			want: "variable WYD_DATABASE_URL is empty",
		},
		{
			name: "store open failure",
			deps: func(st *accountAPITestStore) accountAPIDependencies {
				deps := accountAPITestDependencies(st)
				deps.openStore = func(context.Context, store.PostgresConfig) (accountAPIStore, error) {
					return nil, openErr
				}
				return deps
			},
			want: "open PostgreSQL: database unavailable",
		},
		{
			name: "invalid trusted proxy after store opens",
			args: []string{"-trusted-proxies", "not-a-prefix"},
			deps: accountAPITestDependencies,
			want: "trusted proxy",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := &accountAPITestStore{}
			err := run(tc.args, tc.deps(st))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("run error=%v, want substring %q", err, tc.want)
			}
			if tc.name == "invalid trusted proxy after store opens" && st.closed != 1 {
				t.Fatalf("store close count=%d after proxy parse failure", st.closed)
			}
		})
	}
}

func TestAccountAPIRunConfiguresHTTPServiceAndAcceptsServerClosed(t *testing.T) {
	st := &accountAPITestStore{}
	deps := accountAPITestDependencies(st)
	var gotConfig store.PostgresConfig
	deps.openStore = func(_ context.Context, cfg store.PostgresConfig) (accountAPIStore, error) {
		gotConfig = cfg
		return st, nil
	}
	var gotSignals []os.Signal
	notifyCalls, stopCalls := 0, 0
	deps.notify = func(_ chan<- os.Signal, signals ...os.Signal) {
		notifyCalls++
		gotSignals = append(gotSignals, signals...)
	}
	deps.stop = func(chan<- os.Signal) { stopCalls++ }
	serveCalls := 0
	deps.listenAndServe = func(server *http.Server) error {
		serveCalls++
		if server.Addr != "127.0.0.1:9123" || server.ReadHeaderTimeout != 5*time.Second ||
			server.ReadTimeout != 10*time.Second || server.WriteTimeout != 15*time.Second ||
			server.IdleTimeout != 60*time.Second || server.MaxHeaderBytes != 8<<10 {
			t.Fatalf("HTTP server config=%+v", server)
		}
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		res := httptest.NewRecorder()
		server.Handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("readiness status=%d body=%s", res.Code, res.Body.String())
		}
		return http.ErrServerClosed
	}

	err := run([]string{
		"-addr", "127.0.0.1:9123", "-database-url-env", "TEST_DATABASE_URL",
		"-database-max-conns", "7", "-requests-per-minute", "23", "-hash-concurrency", "6",
		"-trusted-proxies", "10.0.0.0/8, 192.0.2.0/24",
	}, deps)
	if err != nil {
		t.Fatalf("run returned error for http.ErrServerClosed: %v", err)
	}
	if gotConfig.URL != "postgres://test.invalid/wyd" || gotConfig.MaxConns != 7 {
		t.Fatalf("PostgreSQL config=%+v", gotConfig)
	}
	if serveCalls != 1 || notifyCalls != 1 || stopCalls != 1 || st.closed != 1 {
		t.Fatalf("serve=%d notify=%d stop=%d close=%d", serveCalls, notifyCalls, stopCalls, st.closed)
	}
	if !reflect.DeepEqual(gotSignals, []os.Signal{os.Interrupt, syscall.SIGTERM}) {
		t.Fatalf("notified signals=%v", gotSignals)
	}
}

func TestAccountAPIRunReturnsListenErrorAndClosesStore(t *testing.T) {
	st := &accountAPITestStore{}
	deps := accountAPITestDependencies(st)
	wantErr := errors.New("listener failed")
	deps.listenAndServe = func(*http.Server) error { return wantErr }
	if err := run(nil, deps); !errors.Is(err, wantErr) {
		t.Fatalf("run error=%v, want %v", err, wantErr)
	}
	if st.closed != 1 {
		t.Fatalf("store close count=%d", st.closed)
	}
}

func TestAccountAPIRunShutsDownOnSignalAndStopsNotification(t *testing.T) {
	st := &accountAPITestStore{}
	deps := accountAPITestDependencies(st)
	serveFinished := make(chan struct{})
	deps.listenAndServe = func(*http.Server) error {
		<-serveFinished
		return http.ErrServerClosed
	}
	deps.notify = func(ch chan<- os.Signal, signals ...os.Signal) {
		if !reflect.DeepEqual(signals, []os.Signal{os.Interrupt, syscall.SIGTERM}) {
			t.Errorf("notified signals=%v", signals)
		}
		ch <- os.Interrupt
	}
	shutdownErr := errors.New("graceful shutdown timed out")
	shutdownCalls := 0
	deps.shutdown = func(_ *http.Server, ctx context.Context) error {
		shutdownCalls++
		if _, ok := ctx.Deadline(); !ok {
			t.Error("shutdown context has no deadline")
		}
		close(serveFinished)
		return shutdownErr
	}
	stopCalls := 0
	deps.stop = func(chan<- os.Signal) { stopCalls++ }
	if err := run(nil, deps); err != nil {
		t.Fatalf("shutdown error should be logged, run returned %v", err)
	}
	if shutdownCalls != 1 || stopCalls != 1 || st.closed != 1 {
		t.Fatalf("shutdown=%d stop=%d close=%d", shutdownCalls, stopCalls, st.closed)
	}
}

func TestAccountAPIRunMainReportsFailureWithoutExitingTestProcess(t *testing.T) {
	var gotErr error
	deps := accountAPITestDependencies(&accountAPITestStore{})
	deps.getenv = func(string) string { return "" }
	runMain(nil, deps, func(err error) { gotErr = err })
	if gotErr == nil || !strings.Contains(gotErr.Error(), "account-api: variable WYD_DATABASE_URL is empty") {
		t.Fatalf("fatal callback error=%v", gotErr)
	}
}

func TestAccountAPIMainHelp(t *testing.T) {
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{"account-api", "-help"}
	main()
}

func TestAccountAPIDefaultDependencyAdapters(t *testing.T) {
	deps := defaultAccountAPIDependencies()
	if got := deps.getenv("WYD_TEST_MISSING_ENV"); got != "" {
		t.Fatalf("missing environment value=%q", got)
	}
	if _, err := deps.openStore(context.Background(), store.PostgresConfig{URL: "postgres://[::1"}); err == nil {
		t.Fatal("invalid PostgreSQL URL was accepted")
	}
	if err := deps.listenAndServe(&http.Server{Addr: "not-a-host"}); err == nil {
		t.Fatal("invalid HTTP address was accepted")
	}
	if err := deps.shutdown(&http.Server{}, context.Background()); err != nil {
		t.Fatalf("shutdown of an idle server: %v", err)
	}
	stop := make(chan os.Signal, 1)
	deps.notify(stop, os.Interrupt, syscall.SIGTERM)
	deps.stop(stop)
}
