package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

const originA, originB = "w9-test/store/origin-a", "w9-test/store/origin-b"

func leaseOriginStore(t *testing.T, accounts int) (*PostgresStore, []string, func(string)) {
	t.Helper()
	names := make([]string, accounts)
	for i := range names {
		names[i] = fmt.Sprintf("w9origin%d", i)
	}
	st, conn := accountLeasesStore(t, names...)
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `DELETE FROM channel_tickets WHERE account_key = ANY($1::text[])`, names)
	})
	registerLeaseTestProcesses(t, conn, originA, originB)
	return st, names, func(sql string) {
		t.Helper()
		if _, err := conn.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLeaseOriginLimitCoversBothChannels(t *testing.T) {
	st, accounts, exec := leaseOriginStore(t, 16)
	home := LeaseOrigin{Key: "203.0.113.7", Limit: 4}
	processes := []string{originA, originB}
	for round := range 5 {
		errs := make([]error, len(accounts))
		start := make(chan struct{})
		var wait sync.WaitGroup
		for i, account := range accounts {
			wait.Go(func() {
				<-start
				owner, err := st.ClaimAccountLease(account, processes[i%2], byte(i%2+1), int64(i+1), home)
				if owner != "" {
					err = errors.New("lease held by " + owner)
				}
				errs[i] = err
			})
		}
		close(start)
		wait.Wait()
		admitted := 0
		for i, err := range errs {
			switch {
			case err == nil:
				admitted++
			case !errors.Is(err, ErrLeaseOriginLimit):
				t.Fatalf("round %d account %d: %v", round, i, err)
			}
		}
		if admitted != 4 {
			t.Fatalf("round %d admitted %d accounts from one address", round, admitted)
		}
		exec(`DELETE FROM account_leases WHERE account_key LIKE 'w9origin%'`)
	}
}

func TestLeaseOriginLimitFollowsTheLease(t *testing.T) {
	st, accounts, exec := leaseOriginStore(t, 7)
	home := LeaseOrigin{Key: "203.0.113.7", Limit: 4}
	claim := func(account, process string, session int64, origin LeaseOrigin) error {
		owner, err := st.ClaimAccountLease(account, process, 1, session, origin)
		if err == nil && owner != "" {
			err = errors.New("lease held by " + owner)
		}
		return err
	}
	for i, account := range accounts[:4] {
		if err := claim(account, []string{originA, originB}[i%2], int64(i+1), home); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(when string) {
		t.Helper()
		if err := claim(accounts[4], originB, 5, home); !errors.Is(err, ErrLeaseOriginLimit) {
			t.Fatalf("%s: fifth account returned %v", when, err)
		}
		var rows int
		if err := st.pool.QueryRow(context.Background(), `SELECT count(*) FROM account_leases WHERE account_key=$1`, accounts[4]).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("%s: a refused account kept %d leases: %v", when, rows, err)
		}
	}
	refused("four accounts online")
	if err := claim(accounts[5], originA, 6, LeaseOrigin{Key: "203.0.113.8", Limit: 4}); err != nil {
		t.Fatalf("another address: %v", err)
	}
	// The same account signs in again on its own channel.
	if err := claim(accounts[0], originA, 11, home); err != nil {
		t.Fatalf("new session of an online account: %v", err)
	}

	// Channel transfer at the limit.
	ctx := context.Background()
	hash := ticketHash("*2.origin-transfer")
	ticket := ChannelTicketReservation{Hash: hash, Account: accounts[0], Channel: 2, Slot: 1, SourceProcess: originA, SourceSession: 11}
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if slot, err := st.ClaimAccountLeaseWithTicket(accounts[0], originB, 2, 12, hash, home); err != nil || slot != 1 {
		t.Fatalf("transfer with four accounts: slot=%d err=%v", slot, err)
	}
	refused("after the transfer")

	// A transfer cannot make a fifth place: the source left and another
	// account took the place before the ticket was used.
	hash = ticketHash("*2.origin-fifth")
	ticket = ChannelTicketReservation{Hash: hash, Account: accounts[2], Channel: 2, SourceProcess: originA, SourceSession: 3}
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ReleaseAccountLease(accounts[2], originA, 3); err != nil {
		t.Fatal(err)
	}
	if err := claim(accounts[4], originB, 5, home); err != nil {
		t.Fatalf("released place: %v", err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(accounts[2], originB, 2, 13, hash, home); !errors.Is(err, ErrLeaseOriginLimit) {
		t.Fatalf("transfer to a fifth place: %v", err)
	}
	if valid, err := st.ChannelTicketValid(hash, accounts[2], 2); err != nil || !valid {
		t.Fatalf("a refused transfer used its ticket: valid=%t err=%v", valid, err)
	}

	// A stopped channel returns its places without a cleanup step.
	if err := claim(accounts[6], originA, 7, home); !errors.Is(err, ErrLeaseOriginLimit) {
		t.Fatalf("limit before the channel stopped: %v", err)
	}
	exec(`UPDATE game_processes SET heartbeat_at=now() - interval '1 hour' WHERE process='` + originB + `'`)
	if err := claim(accounts[6], originA, 7, home); err != nil {
		t.Fatalf("places of a stopped channel: %v", err)
	}
}

func TestLeaseOriginStoresNoAddress(t *testing.T) {
	st, accounts, _ := leaseOriginStore(t, 1)
	origin := LeaseOrigin{Key: "203.0.113.7", Limit: 4}
	if _, err := st.ClaimAccountLease(accounts[0], originA, 1, 1, origin); err != nil {
		t.Fatal(err)
	}
	var row string
	var hash []byte
	if err := st.pool.QueryRow(context.Background(), `SELECT l::text, origin_hash FROM account_leases l WHERE account_key=$1`,
		accounts[0]).Scan(&row, &hash); err != nil {
		t.Fatal(err)
	}
	if len(hash) != 32 || bytes.Contains([]byte(row), []byte(origin.Key)) {
		t.Fatalf("lease row exposes the address: %s", row)
	}
	other := &PostgresStore{originKey: st.originKey}
	other.originKey[0]++
	if bytes.Equal(other.leaseOriginHash(origin), hash) {
		t.Fatal("the hash does not depend on the key")
	}
	if st.leaseOriginHash(LeaseOrigin{}) != nil {
		t.Fatal("an unknown address received an origin")
	}
}
