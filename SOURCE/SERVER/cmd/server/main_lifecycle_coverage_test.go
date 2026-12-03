package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/store"
)

func TestServerMainStartsAndStopsGameProcess(t *testing.T) {
	t.Run("graceful", func(t *testing.T) { testServerMainStopsGameProcess(t, false) })
	t.Run("replacement", func(t *testing.T) { testServerMainStopsGameProcess(t, true) })
}

func testServerMainStopsGameProcess(t *testing.T, revoke bool) {
	t.Helper()
	previous := openIncumbentGameBackend(t)

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	adminListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adminAddress := adminListener.Addr().String()
	if err := adminListener.Close(); err != nil {
		t.Fatal(err)
	}
	channel2Address := reserveServerTestAddress(t)
	controlAddress := reserveServerTestAddress(t)
	debugAddress := reserveServerTestAddress(t)
	staticPath := filepath.Join(t.TempDir(), "admin-static")
	if err := os.MkdirAll(filepath.Join(staticPath, "admin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticPath, "admin", "index.html"), []byte("admin test fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	staffPath := filepath.Join(t.TempDir(), "staff.json")
	staff := `{"operator":{"capabilities":["server.status"]}}`
	if err := os.WriteFile(staffPath, []byte(staff), 0o600); err != nil {
		t.Fatal(err)
	}

	configPath := filepath.Join(t.TempDir(), "server.txt")
	config := strings.Join([]string{
		"database_driver=postgres",
		"database_url_env=WYD_TEST_POSTGRES_URL",
		"listen_address=" + address,
		"channel2_enabled=true",
		"channel2_address=" + channel2Address,
		"loadtest_account_prefix=bota",
		"loadtest_spawn=2100,2100",
		"loadtest_spawn_group_size=4",
		"web_admin_enabled=true",
		"web_admin_address=" + adminAddress,
		"web_admin_staff=" + staffPath,
		"web_admin_static=" + staticPath,
		"admin_access_pin=001234",
	}, "\n") + "\n"
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "server.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
	cmd.Dir = repoRoot
	prepareServerMainCommand(cmd)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "WYD_SERVER_MAIN_HELPER=") &&
			!strings.HasPrefix(entry, "WYD_SERVER_MAIN_CONFIG=") &&
			!strings.HasPrefix(entry, "WYD_SERVER_MAIN_ARGS=") &&
			!strings.HasPrefix(entry, "WYD_CONTROL_TOKEN=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env,
		"WYD_SERVER_MAIN_HELPER=1",
		"WYD_SERVER_MAIN_CONFIG="+configPath,
		"WYD_SERVER_MAIN_ARGS="+strings.Join([]string{"-control-address", controlAddress, "-debug_address", debugAddress}, "\x1f"),
		"WYD_CONTROL_TOKEN=0123456789abcdef0123456789abcdef",
		"WYD_WEB_DATABASE_URL="+os.Getenv("WYD_TEST_POSTGRES_URL"),
	)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()

	deadline := time.Now().Add(90 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		select {
		case err := <-finished:
			output := serverMainTestLog(t, logFile, logPath)
			t.Fatalf("server exited before accepting connections: err=%v log=%s", err, output)
		default:
		}
		conn, err := net.DialTimeout("tcp", address, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			ready = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		<-finished
		t.Fatalf("server did not accept connections: log=%s", serverMainTestLog(t, logFile, logPath))
	}
	channel2Ready := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-finished:
			t.Fatalf("server exited before opening channel 2: err=%v log=%s", err, serverMainTestLog(t, logFile, logPath))
		default:
		}
		conn, err := net.DialTimeout("tcp", channel2Address, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			channel2Ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !channel2Ready {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("channel 2 did not accept connections: log=%s", serverMainTestLog(t, logFile, logPath))
	}
	adminClient := &http.Client{Timeout: 3 * time.Second}
	adminDeadline := time.Now().Add(15 * time.Second)
	var adminStatus string
	var adminStatusCode int
	for time.Now().Before(adminDeadline) {
		select {
		case err := <-finished:
			t.Fatalf("server exited before starting admin panel: err=%v log=%s", err, serverMainTestLog(t, logFile, logPath))
		default:
		}
		response, err := adminClient.Get("http://" + adminAddress + "/admin/")
		if err == nil {
			response.Body.Close()
			adminStatus = response.Status
			adminStatusCode = response.StatusCode
			if adminStatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	if adminStatus == "" {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("admin panel did not start; log=%s", serverMainTestLog(t, logFile, logPath))
	}
	if adminStatusCode != http.StatusOK {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("admin panel returned %s", adminStatus)
	}
	debugResponse, err := adminClient.Get("http://" + debugAddress + "/debug/vars")
	if err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("private diagnostics listener did not start: %v", err)
	}
	debugResponse.Body.Close()
	if debugResponse.StatusCode != http.StatusOK {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("private diagnostics returned %s", debugResponse.Status)
	}
	controlRequest, err := http.NewRequest(http.MethodGet, "http://"+controlAddress+"/v1/overview", nil)
	if err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatal(err)
	}
	controlRequest.Header.Set("Authorization", "Bearer 0123456789abcdef0123456789abcdef")
	controlRequest.Header.Set("X-WYD-Actor", "coverage-test")
	controlResponse, err := adminClient.Do(controlRequest)
	if err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("private Control API did not start: %v", err)
	}
	controlResponse.Body.Close()
	if controlResponse.StatusCode != http.StatusOK {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("private Control API returned %s", controlResponse.Status)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	pingErr := previous.Ping(ctx)
	ctxErr := ctx.Err()
	cancel()
	if pingErr == nil || ctxErr != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("valid replacement did not fence the incumbent backend: ping=%v context=%v", pingErr, ctxErr)
	}

	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	observer, err := pgx.Connect(ctx, url)
	if err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatal(err)
	}
	defer observer.Close(context.Background())
	var process string
	if err := observer.QueryRow(ctx, `SELECT process FROM game_processes WHERE process LIKE 'wydgo-game/%'`).Scan(&process); err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("read the running process generation: %v", err)
	}
	wantLog := "shutdown complete"
	if revoke {
		replacement, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2, FenceGameInstance: true})
		if err != nil {
			stopServerMainTestProcess(t, cmd, finished)
			t.Fatal(err)
		}
		defer replacement.Close()
		generation, err := replacement.RegisterGameProcess()
		if err != nil {
			stopServerMainTestProcess(t, cmd, finished)
			t.Fatal(err)
		}
		defer replacement.ReleaseProcessLeases(generation)
		wantLog = "server stopped after process revocation"
	} else if err := interruptServerMainProcess(cmd); err != nil {
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("send server interrupt: %v", err)
	}
	select {
	case err := <-finished:
		output := serverMainTestLog(t, logFile, logPath)
		if err != nil || !strings.Contains(output, wantLog) {
			t.Fatalf("server did not exit with %q: err=%v log=%s", wantLog, err, output)
		}
		for _, channelAddress := range []string{address, channel2Address} {
			if !strings.Contains(output, "WYD-Go TMSrv listening on "+channelAddress) {
				t.Fatalf("game listener %s never started serving", channelAddress)
			}
		}
	case <-time.After(35 * time.Second):
		stopServerMainTestProcess(t, cmd, finished)
		t.Fatalf("server did not stop after interrupt: log=%s", serverMainTestLog(t, logFile, logPath))
	}
	verifyCtx, stopVerify := context.WithTimeout(context.Background(), 3*time.Second)
	defer stopVerify()
	var registered bool
	if err := observer.QueryRow(verifyCtx, `SELECT EXISTS(SELECT 1 FROM game_processes WHERE process=$1)`, process).Scan(&registered); err != nil || registered {
		t.Fatalf("stopped generation remained registered: registered=%v err=%v", registered, err)
	}
}

func reserveServerTestAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func stopServerMainTestProcess(t *testing.T, cmd *exec.Cmd, finished <-chan error) {
	t.Helper()
	if cmd.Process != nil {
		_ = interruptServerMainProcess(cmd)
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("server helper process did not exit after kill")
		}
	}
}

func serverMainTestLog(t *testing.T, file *os.File, path string) string {
	t.Helper()
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	filtered := make([]string, 0, 80)
	for _, line := range lines {
		if strings.Contains(line, "NPC definition v1 applied") {
			continue
		}
		filtered = append(filtered, line)
	}
	if len(filtered) > 80 {
		filtered = filtered[len(filtered)-80:]
	}
	return strings.ReplaceAll(strings.Join(filtered, "\n"), os.Getenv("WYD_TEST_POSTGRES_URL"), "<test database URL>")
}
