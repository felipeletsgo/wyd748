package main

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/store"
)

type adminSourceFunc func(context.Context, control.Query) (control.Overview, error)

func (f adminSourceFunc) Overview(ctx context.Context, q control.Query) (control.Overview, error) {
	return f(ctx, q)
}

type adminPresenceSource struct {
	adminSourceFunc
	presence func(context.Context, []string) (map[string]bool, error)
}

func (s adminPresenceSource) AccountPresence(ctx context.Context, accounts []string) (map[string]bool, error) {
	return s.presence(ctx, accounts)
}

func TestLocalAdminControlAccountPresence(t *testing.T) {
	base := adminSourceFunc(func(context.Context, control.Query) (control.Overview, error) {
		return control.Overview{}, nil
	})
	if _, err := (localAdminControl{source: base}).AccountPresence(context.Background(), "operator", []string{"player"}); err == nil {
		t.Fatal("unsupported account presence capability was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wantAccounts := []string{"player", "offline"}
	presenceErr := errors.New("presence unavailable")
	adapter := localAdminControl{source: adminPresenceSource{adminSourceFunc: base, presence: func(got context.Context, accounts []string) (map[string]bool, error) {
		if got != ctx || len(accounts) != len(wantAccounts) || accounts[0] != wantAccounts[0] || accounts[1] != wantAccounts[1] {
			t.Fatal("adapter changed account presence request")
		}
		return map[string]bool{"player": true}, presenceErr
	}}}
	got, err := adapter.AccountPresence(ctx, "operator", wantAccounts)
	if !errors.Is(err, presenceErr) || !got["player"] {
		t.Fatalf("presence result=%v err=%v", got, err)
	}
}

func TestServerBuildIdentityIncludesExecutableHash(t *testing.T) {
	attrs := serverBuildIdentity()
	values := make(map[string]any, len(attrs)/2)
	for i := 0; i+1 < len(attrs); i += 2 {
		key, ok := attrs[i].(string)
		if !ok {
			t.Fatalf("identity key at index %d has type %T", i, attrs[i])
		}
		values[key] = attrs[i+1]
	}
	if pid, ok := values["pid"].(int); !ok || pid < 1 {
		t.Fatalf("process ID missing from build identity: %v", values["pid"])
	}
	if version, ok := values["go_version"].(string); !ok || version == "" {
		t.Fatalf("Go build version missing: %v", values["go_version"])
	}
	hash, ok := values["executable_sha256"].(string)
	decoded, err := hex.DecodeString(hash)
	if !ok || err != nil || len(decoded) != 32 {
		t.Fatalf("invalid executable SHA-256 %q: %v", hash, err)
	}
}

func TestServeDebugReturnsForInvalidAddress(t *testing.T) {
	serveDebug("127.0.0.1:not-a-port")
}

func TestLocalAdminControlReturnsFrontendContract(t *testing.T) {
	asOf := time.Now().UTC().Add(-time.Second)
	adapter := localAdminControl{started: time.Now().Add(-5 * time.Second), source: adminSourceFunc(func(context.Context, control.Query) (control.Overview, error) {
		// World supplies gameplay only; process metadata belongs to the adapter.
		return control.Overview{Version: 1, AsOf: asOf, State: "running", Players: []control.Player{}, Online: 0}, nil
	})}
	got, err := adapter.Overview(context.Background(), "operator", control.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Diagnostics.Version != 1 || got.Diagnostics.AsOf.IsZero() || got.Players == nil || got.State != "running" {
		t.Fatalf("frontend rejects snapshot: %+v", got)
	}
	if !got.AsOf.Equal(asOf) || got.Diagnostics.AsOf.Before(asOf) {
		t.Fatal("game and process timestamps must retain independent meanings")
	}
	if got.UptimeSeconds < 5 || got.UptimeSeconds > 60 {
		t.Fatalf("invalid uptime: %d", got.UptimeSeconds)
	}
}

func TestLocalAdminControlPreservesContextQueryAndError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	query := control.Query{Search: "player", Offset: 50}
	adapter := localAdminControl{source: adminSourceFunc(func(got context.Context, q control.Query) (control.Overview, error) {
		if got != ctx || q != query {
			t.Fatal("adapter changed query/context")
		}
		return control.Overview{Version: 1, Online: 2}, got.Err()
	})}
	result, err := adapter.Overview(ctx, "operator", query)
	if result.Online != 2 || !errors.Is(err, context.Canceled) {
		t.Fatal("adapter lost result/error")
	}
}

func TestAdminDatabaseURLPrecedence(t *testing.T) {
	cfg := data.DefaultServerConfig()
	cfg.DatabaseURLEnv = "WYD_TEST_LOCAL_ADMIN_DB"
	t.Setenv(cfg.DatabaseURLEnv, "environment")
	t.Setenv("WYD_WEB_DATABASE_URL", "dedicated")
	cfg.DatabaseURL = "configured"
	if adminDatabaseURL(cfg) != "dedicated" {
		t.Fatal("dedicated URL ignored")
	}
	t.Setenv("WYD_WEB_DATABASE_URL", "")
	if adminDatabaseURL(cfg) != "configured" {
		t.Fatal("configured URL ignored")
	}
	cfg.DatabaseURL = ""
	if adminDatabaseURL(cfg) != "environment" {
		t.Fatal("environment fallback ignored")
	}
}

func adminTestConfig(t *testing.T) data.ServerConfig {
	t.Helper()
	cfg := data.DefaultServerConfig()
	cfg.WebAdminEnabled = true
	cfg.AdminAccessPIN = "001234"
	cfg.WebAdminStaticPath = t.TempDir()
	cfg.WebAdminStaffPath = filepath.Join(t.TempDir(), "staff.json")
	if err := os.WriteFile(cfg.WebAdminStaffPath, []byte(`{"operator":{"capabilities":["server.status"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.WebAdminStaticPath, "admin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.WebAdminStaticPath, "admin", "index.html"), []byte("admin fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestStartWebAdminDisabledAndInvalid(t *testing.T) {
	stop, err := startWebAdmin(data.DefaultServerConfig(), nil, nil, adminInputs{})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	for _, address := range []string{"0.0.0.0:8082", "[::]:8082", "localhost:8082", "127.0.0.1:0", "127.0.0.1:65536"} {
		cfg := data.DefaultServerConfig()
		cfg.WebAdminEnabled = true
		cfg.WebAdminAddress = address
		if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil {
			t.Fatalf("accepted %s", address)
		}
	}
	cfg := adminTestConfig(t)
	cfg.WebAdminStaticPath = t.TempDir()
	if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil || !strings.Contains(err.Error(), "admin panel build is missing") {
		t.Fatalf("missing assets: %v", err)
	}
	cfg = adminTestConfig(t)
	indexPath := filepath.Join(cfg.WebAdminStaticPath, "admin", "index.html")
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(indexPath, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil || !strings.Contains(err.Error(), "admin panel build is missing") {
		t.Fatalf("non-file asset entry: %v", err)
	}
	cfg.AdminAccessPIN = ""
	if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil {
		t.Fatal("empty PIN accepted")
	}
}

func TestStartWebAdminRejectsInvalidTrustStaffAndDatabaseConfig(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*testing.T, *data.ServerConfig)
		want string
	}{
		{name: "trusted proxy", edit: func(_ *testing.T, cfg *data.ServerConfig) { cfg.WebAdminTrustedProxies = "not-a-cidr" }, want: "web_admin_trusted_proxies"},
		{name: "database driver", edit: func(_ *testing.T, cfg *data.ServerConfig) { cfg.DatabaseDriver = "sqlite" }, want: "database_driver=postgres"},
		{name: "staff file", edit: func(_ *testing.T, cfg *data.ServerConfig) {
			cfg.WebAdminStaffPath = filepath.Join(t.TempDir(), "missing-staff.json")
		}, want: "web_admin_staff"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := adminTestConfig(t)
			test.edit(t, &cfg)
			if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("invalid %s config returned %v", test.name, err)
			}
		})
	}
}

func TestStartWebAdminOccupiedPortDoesNotStopOwner(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg := adminTestConfig(t)
	cfg.WebAdminAddress = listener.Addr().String()
	if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil || !strings.Contains(err.Error(), "admin panel port unavailable") {
		t.Fatalf("occupied port: %v", err)
	}
	conn, err := net.DialTimeout("tcp", cfg.WebAdminAddress, time.Second)
	if err != nil {
		t.Fatalf("existing listener was affected: %v", err)
	}
	conn.Close()
}

func TestServeWebAdminLifecycle(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	var closed atomic.Int32
	stop := serveWebAdmin(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), func() { closed.Add(1) })
	t.Cleanup(stop)
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://" + address)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal(response.Status)
	}
	stop()
	stop()
	if closed.Load() != 1 {
		t.Fatal("cleanup must run exactly once")
	}
	rebound, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("listener leaked: %v", err)
	}
	rebound.Close()
}

func TestStartWebAdminDatabaseFailureReleasesPort(t *testing.T) {
	t.Setenv("WYD_WEB_DATABASE_URL", "postgres://user:DO_NOT_LOG@127.0.0.1:invalid/db")
	cfg := adminTestConfig(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.WebAdminAddress = listener.Addr().String()
	listener.Close()
	_, err = startWebAdmin(cfg, nil, nil, adminInputs{})
	if err == nil || !strings.Contains(err.Error(), "admin panel database unavailable") || strings.Contains(err.Error(), "DO_NOT_LOG") {
		t.Fatalf("database error not sanitized: %v", err)
	}
	rebound, err := net.Listen("tcp", cfg.WebAdminAddress)
	if err != nil {
		t.Fatalf("failed startup leaked listener: %v", err)
	}
	rebound.Close()
}

func TestServeWebAdminImmediateStop(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	stop := serveWebAdmin(listener, http.NotFoundHandler(), func() {})
	stop()
	rebound, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("immediate stop leaked listener: %v", err)
	}
	rebound.Close()
}

func TestServeWebAdminListenerFailureRunsCleanupOnce(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var closed atomic.Int32
	stop := serveWebAdmin(listener, http.NotFoundHandler(), func() { closed.Add(1) })
	t.Cleanup(stop)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for closed.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("listener failure did not run admin cleanup")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	stop()
	if closed.Load() != 1 {
		t.Fatalf("admin cleanup count=%d, want one", closed.Load())
	}
}

func TestServeWebAdminForcesCloseWhenHandlerOutlivesShutdownDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	var closed atomic.Int32
	stop := serveWebAdmin(listener, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-releaseHandler
		w.WriteHeader(http.StatusNoContent)
	}), func() { closed.Add(1) })
	t.Cleanup(func() {
		release()
		stop()
	})

	requestDone := make(chan struct{})
	go func() {
		response, _ := (&http.Client{Timeout: 8 * time.Second}).Get("http://" + listener.Addr().String())
		if response != nil {
			response.Body.Close()
		}
		requestDone <- struct{}{}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("HTTP handler did not start")
	}
	stopDone := make(chan struct{})
	go func() { stop(); close(stopDone) }()
	select {
	case <-stopDone:
	case <-time.After(7 * time.Second):
		t.Fatal("admin shutdown did not finish after its deadline")
	}
	release()
	select {
	case <-requestDone:
	case <-time.After(2 * time.Second):
		t.Fatal("forced connection close left the HTTP request blocked")
	}
	if closed.Load() != 1 {
		t.Fatalf("admin cleanup count=%d, want one", closed.Load())
	}
}

// Explicit opt-in: real database, read-only pool, no migrations or fixture writes.
func TestStartWebAdminPostgres(t *testing.T) {
	url := os.Getenv("WYD_WEB_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires WYD_WEB_TEST_DATABASE_URL; read-only integration")
	}
	t.Setenv("WYD_WEB_DATABASE_URL", url)
	cfg := adminTestConfig(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.WebAdminAddress = listener.Addr().String()
	listener.Close()
	source := adminSourceFunc(func(context.Context, control.Query) (control.Overview, error) {
		return control.Overview{Version: 1}, nil
	})
	stop, err := startWebAdmin(cfg, source, nil, adminInputs{})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	client := &http.Client{Timeout: 3 * time.Second}
	for path, want := range map[string]int{"/admin/": 200, "/healthz": 200, "/readyz": 200, "/api/v1/auth/session": 200, "/api/v1/staff/overview": 401} {
		response, err := client.Get("http://" + cfg.WebAdminAddress + path)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", path, response.StatusCode, want)
		}
	}
}

func TestStartWebAdminWithIsolatedPostgresDatabase(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	setup, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 4})
	cancel()
	if err != nil {
		t.Fatal("initialize isolated admin test database")
	}
	setup.Close()
	t.Setenv("WYD_WEB_DATABASE_URL", databaseURL)
	t.Setenv("WYD_TURNSTILE_SECRET", "")

	t.Run("external origin requires Turnstile", func(t *testing.T) {
		cfg := adminTestConfig(t)
		cfg.WebAdminOrigin = "https://admin.example.test"
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		cfg.WebAdminAddress = listener.Addr().String()
		listener.Close()
		if _, err := startWebAdmin(cfg, nil, nil, adminInputs{}); err == nil || !strings.Contains(err.Error(), "WYD_TURNSTILE_SECRET is required") {
			t.Fatalf("missing Turnstile secret error=%v", err)
		}
		rebound, err := net.Listen("tcp", cfg.WebAdminAddress)
		if err != nil {
			t.Fatalf("failed startup leaked listener: %v", err)
		}
		rebound.Close()
	})

	t.Run("loopback panel starts and checks readiness", func(t *testing.T) {
		cfg := adminTestConfig(t)
		cfg.WebAdminLogReaderSocket = filepath.Join(t.TempDir(), "log-reader.sock")
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		cfg.WebAdminAddress = listener.Addr().String()
		listener.Close()
		source := adminSourceFunc(func(context.Context, control.Query) (control.Overview, error) {
			return control.Overview{Version: 1, State: "running"}, nil
		})
		stop, err := startWebAdmin(cfg, source, nil, adminInputs{})
		if err != nil {
			t.Fatalf("start admin panel: %v", err)
		}
		t.Cleanup(stop)
		client := &http.Client{Timeout: 3 * time.Second}
		for path, want := range map[string]int{"/admin/": http.StatusOK, "/healthz": http.StatusOK} {
			response, err := client.Get("http://" + cfg.WebAdminAddress + path)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != want {
				t.Fatalf("%s: got %d, want %d", path, response.StatusCode, want)
			}
		}
		response, err := client.Get("http://" + cfg.WebAdminAddress + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable && response.StatusCode != http.StatusOK {
			t.Fatalf("readiness returned unexpected %d", response.StatusCode)
		}
	})
}
