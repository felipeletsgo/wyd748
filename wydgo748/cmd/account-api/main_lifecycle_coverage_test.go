package main

import (
	"flag"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccountAPIMainStartsAndStopsHTTPService(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "account-api.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()

	cmd := exec.Command(os.Args[0], "-test.run=^TestAccountAPIMainHelperProcess$")
	prepareAccountAPICommand(cmd)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "WYD_ACCOUNT_API_HELPER=") &&
			!strings.HasPrefix(entry, "WYD_TEST_ACCOUNT_API_DATABASE_URL=") &&
			!strings.HasPrefix(entry, "WYD_TEST_ACCOUNT_API_ADDRESS=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env,
		"WYD_ACCOUNT_API_HELPER=1",
		"WYD_TEST_ACCOUNT_API_DATABASE_URL="+databaseURL,
		"WYD_TEST_ACCOUNT_API_ADDRESS="+address,
	)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()

	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(30 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		select {
		case err := <-finished:
			t.Fatalf("account-api exited before readiness: err=%v log=%s", err, accountAPITestLog(t, logFile, logPath))
		default:
		}
		response, err := client.Get("http://" + address + "/readyz")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		stopAccountAPIProcess(t, cmd, finished)
		t.Fatalf("account-api did not become ready: log=%s", accountAPITestLog(t, logFile, logPath))
	}
	response, err := client.Get("http://" + address + "/healthz")
	if err != nil {
		stopAccountAPIProcess(t, cmd, finished)
		t.Fatalf("account-api health request failed: %v", err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		stopAccountAPIProcess(t, cmd, finished)
		t.Fatalf("account-api health status=%s", response.Status)
	}

	if err := interruptAccountAPIProcess(cmd); err != nil {
		stopAccountAPIProcess(t, cmd, finished)
		t.Fatalf("interrupt account-api: %v", err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("account-api did not stop cleanly: %v; log=%s", err, accountAPITestLog(t, logFile, logPath))
		}
	case <-time.After(10 * time.Second):
		stopAccountAPIProcess(t, cmd, finished)
		t.Fatalf("account-api did not stop after interrupt: log=%s", accountAPITestLog(t, logFile, logPath))
	}
}

func stopAccountAPIProcess(t *testing.T, cmd *exec.Cmd, finished <-chan error) {
	t.Helper()
	if cmd.Process != nil {
		_ = interruptAccountAPIProcess(cmd)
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
			t.Error("account-api helper process did not exit after kill")
		}
	}
}

func accountAPITestLog(t *testing.T, file *os.File, path string) string {
	t.Helper()
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), os.Getenv("WYD_TEST_POSTGRES_URL"), "<test database URL>")
}

func TestAccountAPIMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_ACCOUNT_API_HELPER") != "1" {
		return
	}
	flag.CommandLine = flag.NewFlagSet("account-api", flag.ExitOnError)
	os.Args = []string{
		"account-api",
		"-database-url-env", "WYD_TEST_ACCOUNT_API_DATABASE_URL",
		"-addr", os.Getenv("WYD_TEST_ACCOUNT_API_ADDRESS"),
		"-database-max-conns", "2",
	}
	main()
}
