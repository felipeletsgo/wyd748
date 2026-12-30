package store

import (
	"context"
	"testing"
	"time"
	"wydgo/internal/disposabledb/dbtest"
)

func TestChannelTicketMethodsRejectEmptyAccountsBeforeStorage(t *testing.T) {
	st := &PostgresStore{}
	token := make([]byte, 32)

	ticket := sourceTicket(token, "  ", 1, 1)
	if err := st.ReserveChannelTicket(context.Background(), ticket, time.Minute); err == nil {
		t.Fatal("ReserveChannelTicket accepted an empty account")
	}
	if err := st.ActivateChannelTicket(context.Background(), ticket, time.Minute); err == nil {
		t.Fatal("ActivateChannelTicket accepted an empty account")
	}
	if valid, err := st.ChannelTicketValid(token, "  ", 2); err != nil || valid {
		t.Fatalf("ChannelTicketValid(empty account) = (%t, %v), want (false, nil)", valid, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket("  ", "target", 2, 1, token, LeaseOrigin{}); err == nil {
		t.Fatal("ClaimAccountLeaseWithTicket accepted an empty account")
	}
}

func TestChannelTicketMethodsReportClosedPoolFailures(t *testing.T) {
	st := &PostgresStore{pool: dbtest.ClosedPool(t)}
	token := make([]byte, 32)
	account := "coverage-ticket-user"

	ticket := sourceTicket(token, account, 1, 1)
	if err := st.ReserveChannelTicket(context.Background(), ticket, time.Minute); err == nil {
		t.Fatal("ReserveChannelTicket accepted a closed pool")
	}
	if err := st.ActivateChannelTicket(context.Background(), ticket, time.Minute); err == nil {
		t.Fatal("ActivateChannelTicket accepted a closed pool")
	}
	if valid, err := st.ChannelTicketValid(token, account, 2); err == nil || valid {
		t.Fatalf("ChannelTicketValid(closed pool) = (%t, %v), want error", valid, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(account, "target", 2, 1, token, LeaseOrigin{}); err == nil {
		t.Fatal("ClaimAccountLeaseWithTicket accepted a closed pool")
	}
	if err := st.CancelChannelTicket(token); err == nil {
		t.Fatal("CancelChannelTicket accepted a closed pool")
	}
}
