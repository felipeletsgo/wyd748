package store

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/model"
)

// W9 phase 1 account leases. Each test uses its own process names and
// account keys and removes them at the end.

func accountLeasesStore(t *testing.T, accounts ...string) (*PostgresStore, *pgx.Conn) {
	t.Helper()
	st, conn := instanceRowsStore(t) // applies migrations and skips without a database
	ctx := context.Background()
	cleanup := func() {
		_, _ = conn.Exec(ctx, `DELETE FROM account_leases WHERE account_key = ANY($1::text[])`, accounts)
		_, _ = conn.Exec(ctx, `DELETE FROM game_processes WHERE process LIKE 'w9-test/store/%'`)
	}
	cleanup()
	t.Cleanup(cleanup)
	return st, conn
}

func TestAccountLeaseFixturePreservesExternalProcess(t *testing.T) {
	_, conn := instanceRowsStore(t)
	ctx := context.Background()
	const process = "w9-test/lease-fixture-other-package"
	if _, err := conn.Exec(ctx, `INSERT INTO game_processes(process) VALUES($1)`, process); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, `DELETE FROM game_processes WHERE process=$1`, process); err != nil {
			t.Error(err)
		}
	})
	t.Run("store fixture", func(t *testing.T) {
		accountLeasesStore(t, "w9leasefixtureisolation")
	})
	var retained bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_processes WHERE process=$1)`, process).Scan(&retained); err != nil || !retained {
		t.Fatalf("other package's process was removed: retained=%t err=%v", retained, err)
	}
}

func leaseOwner(t *testing.T, conn *pgx.Conn, account string) (string, int64) {
	t.Helper()
	var process string
	var session int64
	err := conn.QueryRow(context.Background(), `SELECT process, session FROM account_leases WHERE account_key=$1`,
		account).Scan(&process, &session)
	if err == pgx.ErrNoRows {
		return "", 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return process, session
}

func registerLeaseTestProcesses(t *testing.T, conn *pgx.Conn, processes ...string) {
	t.Helper()
	for _, process := range processes {
		if _, err := conn.Exec(context.Background(), `INSERT INTO game_processes(process) VALUES($1)`, process); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAccountLeaseIsSingleAcrossProcesses(t *testing.T) {
	const account = "w9lease1"
	st, conn := accountLeasesStore(t, account)
	registerLeaseTestProcesses(t, conn, "w9-test/store/a", "w9-test/store/b")
	if owner, err := st.ClaimAccountLease("W9Lease1", "w9-test/store/a", 1, 10, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("first claim: owner=%q err=%v", owner, err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/b", 2, 20, LeaseOrigin{}); err != nil || owner != "w9-test/store/a" {
		t.Fatalf("claim of a live process's account: owner=%q err=%v", owner, err)
	}
	// The same process moves the account to a newer session.
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/a", 2, 11, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("same-process claim: owner=%q err=%v", owner, err)
	}
	// A late release of the older session keeps the newer lease.
	if err := st.ReleaseAccountLease(account, "w9-test/store/a", 10); err != nil {
		t.Fatal(err)
	}
	if process, session := leaseOwner(t, conn, account); process != "w9-test/store/a" || session != 11 {
		t.Fatalf("stale release changed the lease: %q/%d", process, session)
	}
	if err := st.ReleaseAccountLease(account, "w9-test/store/a", 11); err != nil {
		t.Fatal(err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/b", 2, 20, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("claim after release: owner=%q err=%v", owner, err)
	}
}

func TestRegisterGameProcessGeneratesIdentityAndRemovesStaleLeases(t *testing.T) {
	const account = "w9leaseautoreg"
	st, conn := accountLeasesStore(t, account)
	ctx := context.Background()
	const staleProcess = "w9-test/store/stale-register"
	if _, err := conn.Exec(ctx, `INSERT INTO game_processes(process, heartbeat_at)
		VALUES($1, now() - interval '1 minute') ON CONFLICT(process) DO UPDATE
		SET heartbeat_at=EXCLUDED.heartbeat_at`, staleProcess); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO account_leases(account_key,process,channel,session)
		VALUES($1,$2,1,1) ON CONFLICT(account_key) DO UPDATE SET process=EXCLUDED.process`, account, staleProcess); err != nil {
		t.Fatal(err)
	}

	first, err := st.RegisterGameProcess()
	if err != nil || !strings.HasPrefix(first, gameInstanceApplicationPrefix) {
		t.Fatalf("generated process=%q err=%v", first, err)
	}
	t.Cleanup(func() { _ = st.ReleaseProcessLeases(first) })
	var staleProcesses, staleLeases int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM game_processes WHERE process=$1`, staleProcess).Scan(&staleProcesses); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM account_leases WHERE account_key=$1 AND process=$2`, account, staleProcess).Scan(&staleLeases); err != nil {
		t.Fatal(err)
	}
	if staleProcesses != 0 || staleLeases != 0 {
		t.Fatalf("registration retained stale process=%d lease=%d", staleProcesses, staleLeases)
	}

	second, err := st.RegisterGameProcess()
	if err != nil || !strings.HasPrefix(second, gameInstanceApplicationPrefix) || second == first {
		t.Fatalf("second generated process=%q err=%v, first=%q", second, err, first)
	}
	t.Cleanup(func() { _ = st.ReleaseProcessLeases(second) })
	var firstStillLive int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM game_processes WHERE process=$1`, first).Scan(&firstStillLive); err != nil {
		t.Fatal(err)
	}
	if firstStillLive != 1 {
		t.Fatalf("non-exclusive registration removed the previous live process: count=%d", firstStillLive)
	}
}

func TestAccountLeaseOfStoppedProcessIsTakenOver(t *testing.T) {
	const account = "w9lease2"
	st, conn := accountLeasesStore(t, account)
	registerLeaseTestProcesses(t, conn, "w9-test/store/stopped", "w9-test/store/live")
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/stopped", 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("first claim: owner=%q err=%v", owner, err)
	}
	if _, err := conn.Exec(context.Background(), `UPDATE game_processes SET heartbeat_at = now() - interval '1 minute'
		WHERE process='w9-test/store/stopped'`); err != nil {
		t.Fatal(err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/stopped", 1, 3, LeaseOrigin{}); !errors.Is(err, errGameProcessStale) {
		t.Fatalf("expired claimant: owner=%q err=%v", owner, err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/live", 2, 2, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("takeover: owner=%q err=%v", owner, err)
	}
	if process, _ := leaseOwner(t, conn, account); process != "w9-test/store/live" {
		t.Fatalf("lease owner %q after takeover", process)
	}
	if err := st.HeartbeatGameProcess(context.Background(), "w9-test/store/stopped"); err != nil {
		t.Fatalf("an expired generation still registered may renew: %v", err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/stopped", 1, 3, LeaseOrigin{}); err != nil || owner != "w9-test/store/live" {
		t.Fatalf("recovered claimant did not respect takeover: owner=%q err=%v", owner, err)
	}
}

func TestReleasedGameProcessCannotRenewOrClaim(t *testing.T) {
	const account = "w9shutdown"
	st, conn := accountLeasesStore(t, account)
	process, err := st.RegisterGameProcess()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.ReleaseProcessLeases(process) })
	if owner, err := st.ClaimAccountLease(account, process, 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("claim before shutdown: owner=%q err=%v", owner, err)
	}
	if err := st.ReleaseProcessLeases(process); err != nil {
		t.Fatal(err)
	}
	if err := st.HeartbeatGameProcess(context.Background(), process); !errors.Is(err, ErrGameProcessFenced) {
		t.Fatalf("late heartbeat: %v", err)
	}
	if owner, err := st.ClaimAccountLease(account, process, 1, 2, LeaseOrigin{}); !errors.Is(err, ErrGameProcessFenced) {
		t.Fatalf("late claim: owner=%q err=%v", owner, err)
	}
	if owner, _ := leaseOwner(t, conn, account); owner != "" {
		t.Fatalf("lease survived shutdown: %q", owner)
	}
}

func TestAccountLeaseOperationsRejectInvalidNamesAndClosedPools(t *testing.T) {
	empty := &PostgresStore{}
	if _, err := empty.ClaimAccountLease("  ", "process", 1, 1, LeaseOrigin{}); err == nil {
		t.Fatal("claim accepted an empty account name")
	}
	if err := empty.ReleaseAccountLease("", "process", 1); err == nil {
		t.Fatal("release accepted an empty account name")
	}

	const account = "w9leaseclosed"
	st, _ := accountLeasesStore(t, account)
	st.pool.Close()
	if _, err := st.ClaimAccountLease(account, "w9-test/store/closed", 1, 1, LeaseOrigin{}); err == nil {
		t.Fatal("claim hid a closed database pool")
	}
	if err := st.ReleaseAccountLease(account, "w9-test/store/closed", 1); err == nil {
		t.Fatal("release hid a closed database pool")
	}
	if _, err := st.RegisterGameProcess(); err == nil {
		t.Fatal("process registration hid a closed database pool")
	}
	if err := st.HeartbeatGameProcess(context.Background(), "w9-test/store/closed"); err == nil {
		t.Fatal("heartbeat hid a closed database pool")
	}
}

type accountLeaseTxRow struct {
	owner string
	alive bool
	err   error
}

func (r accountLeaseTxRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	switch len(dest) {
	case 1:
		*dest[0].(*string) = r.owner
	case 2:
		*dest[0].(*string) = r.owner
		*dest[1].(*bool) = r.alive
	default:
		return errors.New("unexpected account lease row shape")
	}
	return nil
}

type accountLeaseTxStub struct {
	pgx.Tx
	rows      []accountLeaseTxRow
	execErr   error
	execCalls int
}

func (tx *accountLeaseTxStub) QueryRow(context.Context, string, ...any) pgx.Row {
	if len(tx.rows) == 0 {
		return accountLeaseTxRow{err: errors.New("unexpected account lease query")}
	}
	row := tx.rows[0]
	tx.rows = tx.rows[1:]
	return row
}

func (tx *accountLeaseTxStub) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	tx.execCalls++
	return pgconn.CommandTag{}, tx.execErr
}

func TestClaimAccountLeaseTransactionCoversOwnershipAndRaceOutcomes(t *testing.T) {
	tests := []struct {
		name         string
		force        bool
		rows         []accountLeaseTxRow
		execErr      error
		wantOwner    string
		wantErr      string
		wantExecCall int
	}{
		{name: "new lease", rows: []accountLeaseTxRow{{err: pgx.ErrNoRows}, {owner: "target"}}, wantExecCall: 1},
		{name: "concurrent winner retained", rows: []accountLeaseTxRow{{err: pgx.ErrNoRows}, {owner: "source"}}, wantOwner: "source", wantExecCall: 1},
		{name: "transfer race rejected", force: true, rows: []accountLeaseTxRow{{err: pgx.ErrNoRows}, {owner: "source"}}, wantErr: "changed during a channel transfer", wantExecCall: 1},
		{name: "live owner blocks login", rows: []accountLeaseTxRow{{owner: "source", alive: true}}, wantOwner: "source"},
		{name: "same process refreshes session", rows: []accountLeaseTxRow{{owner: "target", alive: true}}, wantExecCall: 1},
		{name: "stopped owner is taken over", rows: []accountLeaseTxRow{{owner: "source", alive: false}}, wantExecCall: 1},
		{name: "ticket force moves live owner", force: true, rows: []accountLeaseTxRow{{owner: "source", alive: true}}, wantExecCall: 1},
		{name: "lease query failure", rows: []accountLeaseTxRow{{err: errors.New("lease query failed")}}, wantErr: "lease query failed"},
		{name: "new lease write failure", rows: []accountLeaseTxRow{{err: pgx.ErrNoRows}}, execErr: errors.New("lease insert failed"), wantErr: "lease insert failed", wantExecCall: 1},
		{name: "concurrent winner read failure", rows: []accountLeaseTxRow{{err: pgx.ErrNoRows}, {err: errors.New("winner read failed")}}, wantErr: "winner read failed", wantExecCall: 1},
		{name: "session refresh write failure", rows: []accountLeaseTxRow{{owner: "target", alive: true}}, execErr: errors.New("lease update failed"), wantErr: "lease update failed", wantExecCall: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tx := &accountLeaseTxStub{rows: append([]accountLeaseTxRow(nil), tc.rows...), execErr: tc.execErr}
			owner, err := claimAccountLeaseTx(context.Background(), tx, "player", "target", 2, 99, tc.force)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("claim error=%v, want %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("claim error=%v", err)
			}
			if owner != tc.wantOwner || tx.execCalls != tc.wantExecCall {
				t.Fatalf("owner=%q execCalls=%d, want %q/%d", owner, tx.execCalls, tc.wantOwner, tc.wantExecCall)
			}
		})
	}
}

func TestAccountLeaseConcurrentClaimsHaveOneWinner(t *testing.T) {
	const account = "w9lease3"
	st, conn := accountLeasesStore(t, account)
	processes := []string{"w9-test/store/c1", "w9-test/store/c2", "w9-test/store/c3", "w9-test/store/c4"}
	registerLeaseTestProcesses(t, conn, processes...)
	var wg sync.WaitGroup
	results := make([]string, len(processes))
	errs := make([]error, len(processes))
	for i, process := range processes {
		wg.Add(1)
		go func(i int, process string) {
			defer wg.Done()
			results[i], errs[i] = st.ClaimAccountLease(account, process, 1, int64(i+1), LeaseOrigin{})
		}(i, process)
	}
	wg.Wait()
	winners := 0
	for i := range processes {
		if errs[i] != nil {
			t.Fatalf("claim %d: %v", i, errs[i])
		}
		if results[i] == "" {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("%d processes own the account: %v", winners, results)
	}
}

func TestAccountLeaseReconcileKeepsHeldAndRecentLeases(t *testing.T) {
	held, recent, lost := "w9lease4", "w9lease5", "w9lease6"
	st, conn := accountLeasesStore(t, held, recent, lost)
	registerLeaseTestProcesses(t, conn, "w9-test/store/r")
	for i, account := range []string{held, recent, lost} {
		if owner, err := st.ClaimAccountLease(account, "w9-test/store/r", 1, int64(i+1), LeaseOrigin{}); err != nil || owner != "" {
			t.Fatalf("claim %s: owner=%q err=%v", account, owner, err)
		}
	}
	if _, err := conn.Exec(context.Background(), `UPDATE account_leases SET claimed_at = now() - interval '1 minute'
		WHERE account_key = ANY($1::text[])`, []string{held, lost}); err != nil {
		t.Fatal(err)
	}
	if err := st.ReconcileAccountLeases("w9-test/store/r", []string{held}); err != nil {
		t.Fatal(err)
	}
	for account, want := range map[string]bool{held: true, recent: true, lost: false} {
		if process, _ := leaseOwner(t, conn, account); (process != "") != want {
			t.Fatalf("lease %s present=%t, want %t", account, process != "", want)
		}
	}
}

func TestExclusiveProcessRegistrationEndsOtherLeases(t *testing.T) {
	const account = "w9lease7"
	st, conn := accountLeasesStore(t, account)
	registerLeaseTestProcesses(t, conn, "w9-test/store/previous")
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/previous", 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("claim: owner=%q err=%v", owner, err)
	}
	// A restarted process that fenced the previous instance owns the database.
	st.gameInstance = "w9-test/store/restarted"
	name, err := st.RegisterGameProcess()
	if err != nil || name != "w9-test/store/restarted" {
		t.Fatalf("register: %q %v", name, err)
	}
	if process, _ := leaseOwner(t, conn, account); process != "" {
		t.Fatalf("lease of the previous instance survived the restart: %q", process)
	}
	if owner, err := st.ClaimAccountLease(account, name, 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("claim after restart: owner=%q err=%v", owner, err)
	}
	if err := st.ReleaseProcessLeases(name); err != nil {
		t.Fatal(err)
	}
	if process, _ := leaseOwner(t, conn, account); process != "" {
		t.Fatalf("shutdown release kept %q", process)
	}
}

// A registered process cannot write an account that another live process
// owns; the rejection is certified. Its own lease, or the lease of a stopped
// process, does not block the write.
func TestAccountWriteIsFencedByTheLeaseOwner(t *testing.T) {
	const account = "w9lease9"
	st, conn := accountLeasesStore(t, account)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, account) })
	_, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, account)
	acc := &model.Account{Name: "W9Lease9", PasswordHash: "hash"}
	if err := st.CreateAccount(acc); err != nil {
		t.Fatal(err)
	}
	st.gameInstance = "w9-test/store/writer"
	if _, err := st.RegisterGameProcess(); err != nil {
		t.Fatal(err)
	}
	registerLeaseTestProcesses(t, conn, "w9-test/store/other")
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/other", 2, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("claim: owner=%q err=%v", owner, err)
	}
	err := st.SaveCriticalAccounts(acc)
	if !errors.Is(err, ErrAccountLeaseFenced) || !IsWriteRejected(err) {
		t.Fatalf("write of another process's account: %v", err)
	}
	if _, err := conn.Exec(ctx, `UPDATE game_processes SET heartbeat_at = now() - interval '1 minute'
		WHERE process='w9-test/store/other'`); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCriticalAccounts(acc); err != nil {
		t.Fatalf("write after the owner stopped: %v", err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/writer", 1, 2, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("takeover: owner=%q err=%v", owner, err)
	}
	if err := st.SaveCriticalAccounts(acc); err != nil {
		t.Fatalf("write of an owned account: %v", err)
	}
}
