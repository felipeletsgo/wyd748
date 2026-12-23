package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"testing"
	"time"
)

// W9 phase 2 durable channel tickets.

func ticketHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func channelTicketsStore(t *testing.T, accounts ...string) *PostgresStore {
	t.Helper()
	st, conn := accountLeasesStore(t, accounts...)
	ctx := context.Background()
	cleanup := func() {
		_, _ = conn.Exec(ctx, `DELETE FROM channel_tickets WHERE account_key = ANY($1::text[])`, accounts)
	}
	cleanup()
	t.Cleanup(cleanup)
	registerLeaseTestProcesses(t, conn, "w9-test/store/source", "w9-test/store/target", "w9-test/store/other")
	return st
}

func sourceTicket(hash []byte, account string, slot int, session int64) ChannelTicketReservation {
	return ChannelTicketReservation{Hash: hash, Account: account, Channel: 2, Slot: slot,
		SourceProcess: "w9-test/store/source", SourceSession: session}
}

func TestChannelTicketMovesTheAccountLease(t *testing.T) {
	const account = "w9ticket1"
	st := channelTicketsStore(t, account)
	ctx := context.Background()
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/source", 1, 5, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("source claim: owner=%q err=%v", owner, err)
	}
	token := ticketHash("*2.ticket-one")
	ticket := sourceTicket(token, account, 3, 5)
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	pending := sourceTicket(ticketHash("*2.ticket-two"), account, 1, 5)
	if err := st.ReserveChannelTicket(ctx, pending, time.Minute); !errors.Is(err, ErrChannelTransferPending) {
		t.Fatalf("second ticket: %v", err)
	}
	if _, err := st.ClaimAccountLease(account, "w9-test/store/other", 1, 9, LeaseOrigin{}); !errors.Is(err, ErrChannelTransferPending) {
		t.Fatalf("plain login during a transfer: %v", err)
	}
	if valid, err := st.ChannelTicketValid(token, account, 2); err != nil || valid {
		t.Fatalf("reservation valid=%t err=%v", valid, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(account, "w9-test/store/target", 2, 7, token, LeaseOrigin{}); !errors.Is(err, ErrChannelTicketInvalid) {
		t.Fatalf("consume before activation: %v", err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); !errors.Is(err, ErrChannelTicketInvalid) {
		t.Fatalf("second activation: %v", err)
	}
	if valid, err := st.ChannelTicketValid(token, account, 2); err != nil || !valid {
		t.Fatalf("ticket valid=%t err=%v", valid, err)
	}
	if valid, _ := st.ChannelTicketValid(token, account, 1); valid {
		t.Fatal("ticket is valid on another channel")
	}
	if _, err := st.ClaimAccountLeaseWithTicket("w9ticket2", "w9-test/store/target", 2, 7, token, LeaseOrigin{}); !errors.Is(err, ErrChannelTicketInvalid) {
		t.Fatalf("ticket of another account: %v", err)
	}
	// The source process is alive and still holds the lease; the ticket moves it.
	slot, err := st.ClaimAccountLeaseWithTicket(account, "w9-test/store/target", 2, 7, token, LeaseOrigin{})
	if err != nil || slot != 3 {
		t.Fatalf("consume: slot=%d err=%v", slot, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(account, "w9-test/store/target", 2, 8, token, LeaseOrigin{}); !errors.Is(err, ErrChannelTicketInvalid) {
		t.Fatalf("replayed ticket: %v", err)
	}
	// The source's late release does not remove the target's lease.
	if err := st.ReleaseAccountLease(account, "w9-test/store/source", 5); err != nil {
		t.Fatal(err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/other", 1, 9, LeaseOrigin{}); err != nil || owner != "w9-test/store/target" {
		t.Fatalf("lease after transfer: owner=%q err=%v", owner, err)
	}
}

func TestChannelTicketExpiresAndCancels(t *testing.T) {
	const account = "w9ticket3"
	st := channelTicketsStore(t, account)
	_, conn := instanceRowsStore(t)
	ctx := context.Background()
	if _, err := st.ClaimAccountLease(account, "w9-test/store/source", 1, 2, LeaseOrigin{}); err != nil {
		t.Fatal(err)
	}
	token := ticketHash("*2.expiring")
	ticket := sourceTicket(token, account, 0, 2)
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `UPDATE channel_tickets SET expires_at = now() - interval '1 second'
		WHERE token_hash=$1`, token); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(account, "w9-test/store/target", 2, 1, token, LeaseOrigin{}); !errors.Is(err, ErrChannelTicketInvalid) {
		t.Fatalf("expired ticket: %v", err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/source", 1, 2, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("login after expiry: owner=%q err=%v", owner, err)
	}
	cancelled := ticketHash("*2.cancelled")
	if err := st.ReserveChannelTicket(ctx, sourceTicket(cancelled, account, 0, 2), time.Minute); err != nil {
		t.Fatalf("ticket after an expired one: %v", err)
	}
	if err := st.CancelChannelTicket(cancelled); err != nil {
		t.Fatal(err)
	}
	if owner, err := st.ClaimAccountLease(account, "w9-test/store/source", 1, 3, LeaseOrigin{}); err != nil || owner != "" {
		t.Fatalf("login after cancel: owner=%q err=%v", owner, err)
	}
}

func TestChannelTicketHasOneConsumer(t *testing.T) {
	const account = "w9ticket4"
	st := channelTicketsStore(t, account)
	ctx := context.Background()
	if _, err := st.ClaimAccountLease(account, "w9-test/store/source", 1, 5, LeaseOrigin{}); err != nil {
		t.Fatal(err)
	}
	token := ticketHash("*2.contended")
	ticket := sourceTicket(token, account, 1, 5)
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = st.ClaimAccountLeaseWithTicket(account, "w9-test/store/target", 2, int64(i+1), token, LeaseOrigin{})
		}(i)
	}
	wg.Wait()
	consumed := 0
	for _, err := range errs {
		switch {
		case err == nil:
			consumed++
		case !errors.Is(err, ErrChannelTicketInvalid):
			t.Fatalf("consume: %v", err)
		}
	}
	if consumed != 1 {
		t.Fatalf("%d sessions consumed one ticket", consumed)
	}
}

func TestChannelTicketActivationRollsBackAfterSourceLeaseLoss(t *testing.T) {
	const account = "w9ticket5"
	st := channelTicketsStore(t, account)
	ctx := context.Background()
	ticket := sourceTicket(ticketHash("*2.source-lost"), account, 0, 5)
	if _, err := st.ClaimAccountLease(account, ticket.SourceProcess, 1, ticket.SourceSession, LeaseOrigin{}); err != nil {
		t.Fatal(err)
	}
	if err := st.ReserveChannelTicket(ctx, ticket, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.ReleaseAccountLease(account, ticket.SourceProcess, ticket.SourceSession); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateChannelTicket(ctx, ticket, time.Minute); !errors.Is(err, ErrAccountLeaseFenced) {
		t.Fatalf("activation after loss of lease: %v", err)
	}
	if valid, err := st.ChannelTicketValid(ticket.Hash, account, 2); err != nil || valid {
		t.Fatalf("ticket valid=%t err=%v", valid, err)
	}
}
