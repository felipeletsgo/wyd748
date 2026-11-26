package main

import (
	"bytes"
	"flag"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPlayerAPIRunStopsGracefullyOnProcessInterrupt(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate player-api test source")
	}
	dataDir := filepath.Join(filepath.Dir(sourceFile), "..", "..", "data")
	cmd := exec.Command(os.Args[0], "-test.run=^TestPlayerAPIRunHelperProcess$")
	preparePlayerAPIRunCommand(cmd)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "WYD_PLAYER_API_RUN_HELPER=") &&
			!strings.HasPrefix(entry, "WYD_PLAYER_API_RUN_ADDRESS=") &&
			!strings.HasPrefix(entry, "WYD_PLAYER_API_RUN_DATA=") &&
			!strings.HasPrefix(entry, "WYD_PLAYER_DATABASE_URL=") &&
			!strings.HasPrefix(entry, "WYD_TURNSTILE_SECRET=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env,
		"WYD_PLAYER_API_RUN_HELPER=1",
		"WYD_PLAYER_API_RUN_ADDRESS="+address,
		"WYD_PLAYER_API_RUN_DATA="+dataDir,
		"WYD_PLAYER_DATABASE_URL="+databaseURL,
		"WYD_TURNSTILE_SECRET="+strings.Repeat("s", 32),
	)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()

	deadline := time.Now().Add(20 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		select {
		case err := <-finished:
			t.Fatalf("player-api exited before listening: err=%v output=%s", err, logs.String())
		default:
		}
		conn, err := net.DialTimeout("tcp", address, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		<-finished
		t.Fatalf("player-api did not listen: output=%s", logs.String())
	}
	if err := interruptPlayerAPIRunProcess(cmd); err != nil {
		_ = cmd.Process.Kill()
		<-finished
		t.Fatalf("send player-api interrupt: %v", err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("player-api did not stop cleanly: err=%v output=%s", err, logs.String())
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		<-finished
		t.Fatalf("player-api did not stop after interrupt: output=%s", logs.String())
	}
}

func TestPlayerAPIRunHelperProcess(t *testing.T) {
	if os.Getenv("WYD_PLAYER_API_RUN_HELPER") != "1" {
		return
	}
	flag.CommandLine = flag.NewFlagSet("player-api", flag.ExitOnError)
	os.Args = []string{"player-api", "-addr", os.Getenv("WYD_PLAYER_API_RUN_ADDRESS"),
		"-origin", "https://player.example.test", "-data-dir", os.Getenv("WYD_PLAYER_API_RUN_DATA")}
	if err := run(); err != nil {
		t.Error(err)
		os.Exit(2)
	}
	os.Exit(0)
}
