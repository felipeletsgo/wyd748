package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunValidatesAdminSetupAfterDatabaseConnects(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_WEB_DATABASE_URL", databaseURL)
	t.Setenv("WYD_WEB_AUDIT_LOG", "")
	const validStaff = `{"operator":{"capabilities":["server.status"]}}`

	for _, test := range []struct {
		name  string
		setup func(*testing.T) []string
		want  string
	}{
		{
			name: "production requires a Turnstile secret",
			setup: func(t *testing.T) []string {
				t.Setenv("WYD_TURNSTILE_SECRET", "")
				return []string{"-dev-http=false", "-origin", "https://admin.example.test"}
			},
			want: "WYD_TURNSTILE_SECRET is required",
		},
		{
			name:  "admin handler validates the exact origin",
			setup: func(*testing.T) []string { return []string{"-origin", "://bad"} },
			want:  "expected an exact public origin",
		},
		{
			name: "static admin build is required",
			setup: func(t *testing.T) []string {
				return []string{"-origin", "http://127.0.0.1:8082", "-static", filepath.Join(t.TempDir(), "missing-static")}
			},
			want: "admin build missing",
		},
		{
			name: "audit destination must be a file",
			setup: func(t *testing.T) []string {
				return []string{"-audit-file", t.TempDir()}
			},
			want: "open audit file",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			configPath, staffPath := writeWebAPITestInputs(t, "admin_access_pin=001234\n", validStaff)
			extra := append([]string{"-addr", listener.Addr().String()}, test.setup(t)...)
			err = runWebAPITest(t, configPath, staffPath, extra...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("run error=%v, want %q", err, test.want)
			}
		})
	}
}

func TestRunGracefullyShutsDownAndWritesAuditFile(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_WEB_DATABASE_URL", databaseURL)
	t.Setenv("WYD_CONTROL_TOKEN", strings.Repeat("x", 32))
	t.Setenv("WYD_WEB_AUDIT_LOG", "")

	reserved, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reserved.Addr().String()
	if err := reserved.Close(); err != nil {
		t.Fatal(err)
	}

	configPath, staffPath := writeWebAPITestInputs(t, "admin_access_pin=001234\n", `{"operator":{"capabilities":["server.status"]}}`)
	staticPath := filepath.Join(t.TempDir(), "dist")
	adminPath := filepath.Join(staticPath, "admin")
	if err := os.MkdirAll(adminPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adminPath, "index.html"), []byte("<!doctype html><title>admin</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	setCommandArgs(t,
		"-addr", address,
		"-origin", "http://127.0.0.1:8082",
		"-staff-file", staffPath,
		"-config", configPath,
		"-dev-http",
		"-static", staticPath,
		"-audit-file", auditPath,
	)
	cancelReady := make(chan context.CancelFunc, 1)
	result := make(chan error, 1)
	go func() {
		result <- runWithSignals(func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancelReady <- cancel
			return ctx, cancel
		})
	}()
	cancel := <-cancelReady
	defer cancel()

	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case err := <-result:
			t.Fatalf("server stopped before listener became available: %v", err)
		default:
		}
		conn, err := net.DialTimeout("tcp", address, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("listener did not start: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("graceful shutdown returned an error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after signal context cancellation")
	}

	audit, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(audit), `"event":"web_admin_started"`) && !strings.Contains(string(audit), `"msg":"web_admin_started"`) {
		t.Fatalf("audit file did not record startup: %s", audit)
	}
}
