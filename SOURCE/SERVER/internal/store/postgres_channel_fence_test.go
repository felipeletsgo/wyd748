package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"wydgo/internal/model"
)

// W9 phase 5: a channel process fences only its own channel's previous
// process (and a previous whole-server process); the other channel's process
// keeps its backends, its registration and its account leases.
func TestChannelProcessFencesOnlyItsChannel(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	ctx := context.Background()
	open := func(channel byte) *PostgresStore {
		st, err := NewPostgresStore(ctx, PostgresConfig{URL: url, MaxConns: 2, FenceGameInstance: true, FenceChannel: channel})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		if _, err := st.RegisterGameProcess(); err != nil {
			t.Fatal(err)
		}
		return st
	}
	pid := func(st *PostgresStore) int {
		conn, err := st.pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		return int(conn.Conn().PgConn().PID())
	}
	alive := func(observer *PostgresStore, pid int) bool {
		var exists bool
		if err := observer.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1)`, pid).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}
	const one, two, nextTwo = "w9fence1", "w9fence2", "w9fence2-next"
	oldOne, channelTwo := open(1), open(2)
	oldPID, twoPID := pid(oldOne), pid(channelTwo)
	if owner, err := channelTwo.ClaimAccountLease(two, *channelTwo.leaseProcess.Load(), 2, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("channel 2 lease: owner=%q err=%v", owner, err)
	}
	if owner, err := oldOne.ClaimAccountLease(one, *oldOne.leaseProcess.Load(), 1, 1, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("channel 1 lease: owner=%q err=%v", owner, err)
	}
	t.Cleanup(func() {
		_, _ = channelTwo.pool.Exec(ctx, `DELETE FROM account_leases WHERE account_key = ANY($1::text[])`, []string{one, two, nextTwo})
	})

	newOne := open(1) // restart of channel 1
	if alive(newOne, oldPID) {
		t.Fatal("the restarted channel 1 process left the previous channel 1 backend running")
	}
	if !alive(newOne, twoPID) {
		t.Fatal("the restarted channel 1 process ended a channel 2 backend")
	}
	var leases map[string]string = map[string]string{}
	rows, err := newOne.pool.Query(ctx, `SELECT account_key, process FROM account_leases WHERE account_key = ANY($1::text[])`, []string{one, two})
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var key, process string
		if err := rows.Scan(&key, &process); err != nil {
			t.Fatal(err)
		}
		leases[key] = process
	}
	rows.Close()
	if _, kept := leases[one]; kept {
		t.Fatal("the previous channel 1 process kept its lease after the restart")
	}
	if leases[two] != *channelTwo.leaseProcess.Load() {
		t.Fatalf("channel 2 lease changed: %q", leases[two])
	}
	if err := channelTwo.HeartbeatGameProcess(ctx, *channelTwo.leaseProcess.Load()); err != nil {
		t.Fatalf("channel 2 process lost its connection: %v", err)
	}
	if owner, err := channelTwo.ClaimAccountLease(nextTwo, *channelTwo.leaseProcess.Load(), 2, 8, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("channel 2 could not admit a new account: owner=%q err=%v", owner, err)
	}

	// The old pool can reconnect even though its previous backend stopped.
	oldOne.pool.Reset()
	oldProcess := *oldOne.leaseProcess.Load()
	newProcess := *newOne.leaseProcess.Load()
	if err := oldOne.HeartbeatGameProcess(ctx, oldProcess); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced heartbeat: err=%v", err)
	}
	if _, err := oldOne.RegisterGameProcess(); err == nil {
		t.Error("a store registered the same generation again after replacement")
	}
	if owner, err := oldOne.ClaimAccountLease(one, oldProcess, 1, 2, LeaseOrigin{}); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced plain claim: owner=%q err=%v", owner, err)
	}
	if err := oldOne.ReleaseAccountLease(one, oldProcess, 2); err != nil {
		t.Fatal(err)
	}
	token := make([]byte, 32)
	token[0] = 81
	t.Cleanup(func() { _, _ = channelTwo.pool.Exec(ctx, `DELETE FROM channel_tickets WHERE token_hash=$1`, token) })
	ticket := ChannelTicketReservation{Hash: token, Account: one, Channel: 1, Slot: 2, SourceProcess: oldProcess, SourceSession: 2}
	if err := oldOne.ReserveChannelTicket(ctx, ticket, time.Minute); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced process reserved a ticket: err=%v", err)
	}
	if err := oldOne.ActivateChannelTicket(ctx, ticket, time.Minute); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced process activated a ticket: err=%v", err)
	}
	twoProcess := *channelTwo.leaseProcess.Load()
	ticket.SourceProcess, ticket.SourceSession = twoProcess, 7
	if owner, err := channelTwo.ClaimAccountLease(one, twoProcess, 2, ticket.SourceSession, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("peer claim after replacement: owner=%q err=%v", owner, err)
	}
	if err := channelTwo.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := channelTwo.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if slot, err := oldOne.ClaimAccountLeaseWithTicket(one, oldProcess, 1, 3, token, LeaseOrigin{}); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced transfer claim: slot=%d err=%v", slot, err)
	}
	if slot, err := newOne.ClaimAccountLeaseWithTicket(one, newProcess, 1, 4, token, LeaseOrigin{}); err != nil || slot != 2 {
		t.Errorf("replacement could not consume the ticket: slot=%d err=%v", slot, err)
	}
	// Check an account without a lease as well as the leased admission paths.
	const extra = "W9FenceExtra"
	t.Cleanup(func() { _, _ = channelTwo.pool.Exec(ctx, `DELETE FROM accounts WHERE name_key='w9fenceextra'`) })
	if err := oldOne.CreateAccount(&model.Account{Name: extra, PasswordHash: "hash"}); !errors.Is(err, ErrGameProcessFenced) {
		t.Errorf("replaced account write: err=%v", err)
	}

	// An expired peer heartbeat allows takeover of its leases, but a restart
	// of channel 1 must not permanently revoke channel 2's process.
	if _, err := channelTwo.pool.Exec(ctx, `UPDATE game_processes SET heartbeat_at=now() - interval '1 minute' WHERE process=$1`, twoProcess); err != nil {
		t.Fatal(err)
	}
	open(1)
	if err := channelTwo.HeartbeatGameProcess(ctx, twoProcess); err != nil {
		t.Fatalf("channel 2 could not renew after a temporary interruption: %v", err)
	}
	if owner, err := channelTwo.ClaimAccountLease(two, twoProcess, 2, 9, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("recovered channel 2 could not claim: owner=%q err=%v", owner, err)
	}
}
