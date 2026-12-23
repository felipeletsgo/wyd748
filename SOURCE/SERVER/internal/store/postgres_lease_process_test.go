package store

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

func leaseProcessFixtureURL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("WYD_TEST_POSTGRES_URL")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/wydgo_test" {
		t.Skip("requires the dedicated loopback PostgreSQL fixture")
	}
	return raw
}

func TestLeaseWriterProcess(t *testing.T) {
	key := os.Getenv("WYD_LEASE_WRITER_TEST_ACCOUNT")
	if key == "" {
		t.Skip("invoked by the two-process lease integration")
	}
	st, err := NewPostgresStore(context.Background(), PostgresConfig{URL: leaseProcessFixtureURL(t), MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	process, err := st.RegisterGameProcess()
	if err != nil {
		t.Fatal(err)
	}
	defer st.ReleaseProcessLeases(process)
	input := bufio.NewScanner(os.Stdin)
	fmt.Println("lease-worker-ready")
	if !input.Scan() {
		t.Fatal("missing lease takeover signal")
	}
	const session = 2
	if owner, err := st.ClaimAccountLease(key, process, 2, session, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("takeover owner=%q err=%v", owner, err)
	}
	account, err := st.LoadAccount(key)
	if err != nil {
		t.Fatal(err)
	}
	account.PersistenceLeaseSession = session
	account.CargoGold = 222
	if err := st.SaveCriticalAccounts(account); err != nil {
		t.Fatal(err)
	}
	fmt.Println("lease-worker-saved")
	if !input.Scan() {
		t.Fatal("missing lease release signal")
	}
	if err := st.ReleaseAccountLease(key, process, session); err != nil {
		t.Fatal(err)
	}
}

func TestAccountSnapshotLeaseCannotSurviveProcessTakeover(t *testing.T) {
	db := leaseProcessFixtureURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	schema := fmt.Sprintf("wyd_lease_%x", time.Now().UnixNano())
	if _, err := control.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer control.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	fixtureURL, _ := url.Parse(db)
	options := fixtureURL.Query()
	options.Set("search_path", schema)
	fixtureURL.RawQuery = options.Encode()
	db = fixtureURL.String()
	st, err := NewPostgresStore(ctx, PostgresConfig{URL: db, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	conn, err := pgx.Connect(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	process, err := st.RegisterGameProcess()
	if err != nil {
		t.Fatal(err)
	}
	defer st.ReleaseProcessLeases(process)
	key := fmt.Sprintf("lf%08x", uint32(time.Now().UnixNano()))
	account := &model.Account{Name: key, PasswordHash: "test-hash", CargoGold: 111}
	if err := st.CreateAccount(account); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, key)
	if owner, err := st.ClaimAccountLease(key, process, 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("initial lease owner=%q err=%v", owner, err)
	}
	account.PersistenceLeaseSession = 1
	if err := st.SaveCriticalAccounts(account); err != nil {
		t.Fatal(err)
	}
	account.CargoGold = 333
	pending, err := snapshotAccounts(account)
	if err != nil {
		t.Fatal(err)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(ctx, executable, "-test.run=^TestLeaseWriterProcess$")
	child.Env = append(os.Environ(), "WYD_TEST_POSTGRES_URL="+db, "WYD_LEASE_WRITER_TEST_ACCOUNT="+key)
	var stderr bytes.Buffer
	child.Stderr = &stderr
	in, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = in.Close()
		if child.ProcessState == nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	lines := bufio.NewScanner(out)
	if !lines.Scan() || lines.Text() != "lease-worker-ready" {
		t.Fatalf("child startup: %q", lines.Text())
	}
	if _, err := conn.Exec(ctx, `UPDATE game_processes SET heartbeat_at=now() - interval '1 minute' WHERE process=$1`, process); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(in, "claim"); err != nil {
		t.Fatal(err)
	}
	if !lines.Scan() || lines.Text() != "lease-worker-saved" {
		t.Fatalf("child write: %q", lines.Text())
	}
	checkFenced := func() {
		t.Helper()
		err := st.withCertifiedSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
			return st.persistAccountSnapshots(ctx, tx, pending, false)
		})
		if !errors.Is(err, ErrAccountLeaseFenced) || !IsWriteRejected(err) {
			t.Fatalf("old snapshot must be rejected before commit, got %v", err)
		}
	}
	checkFenced()
	if _, err := fmt.Fprintln(in, "release"); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		if testing.Verbose() {
			t.Log(lines.Text())
		}
	}
	if err := child.Wait(); err != nil {
		t.Fatalf("child shutdown: %v %s", err, &stderr)
	}
	if err := st.HeartbeatGameProcess(ctx, process); err != nil {
		t.Fatalf("the expired but registered process could not renew: %v", err)
	}
	checkFenced()
	if owner, err := st.ClaimAccountLease(key, process, 1, 3, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("new session owner=%q err=%v", owner, err)
	}
	checkFenced()
	fresh, err := st.LoadAccount(key)
	if err != nil || fresh.CargoGold != 222 || fresh.PersistenceLeaseSession != 0 {
		t.Fatalf("committed gold or persisted runtime metadata changed: %v", err)
	}
	fresh.PersistenceLeaseSession = 3
	fresh.CargoGold = 444
	if err := st.SaveCriticalAccounts(fresh); err != nil {
		t.Fatalf("new owner could not commit: %v", err)
	}
}
