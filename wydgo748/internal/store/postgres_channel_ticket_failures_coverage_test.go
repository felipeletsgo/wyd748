package store

import (
	"testing"
	"time"
)

func TestChannelTicketMethodsRejectEmptyAccountsBeforeStorage(t *testing.T) {
	st := &PostgresStore{}
	token := make([]byte, 32)

	if err := st.IssueChannelTicket(token, "  ", 2, 1, time.Minute); err == nil {
		t.Fatal("IssueChannelTicket accepted an empty account")
	}
	if valid, err := st.ChannelTicketValid(token, "  ", 2); err != nil || valid {
		t.Fatalf("ChannelTicketValid(empty account) = (%t, %v), want (false, nil)", valid, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket("  ", "target", 2, 1, token); err == nil {
		t.Fatal("ClaimAccountLeaseWithTicket accepted an empty account")
	}
}

func TestChannelTicketMethodsReportClosedPoolFailures(t *testing.T) {
	st := &PostgresStore{pool: closedPostgresPoolForCoverage(t)}
	token := make([]byte, 32)
	account := "coverage-ticket-user"

	if err := st.IssueChannelTicket(token, account, 2, 1, time.Minute); err == nil {
		t.Fatal("IssueChannelTicket accepted a closed pool")
	}
	if valid, err := st.ChannelTicketValid(token, account, 2); err == nil || valid {
		t.Fatalf("ChannelTicketValid(closed pool) = (%t, %v), want error", valid, err)
	}
	if _, err := st.ClaimAccountLeaseWithTicket(account, "target", 2, 1, token); err == nil {
		t.Fatal("ClaimAccountLeaseWithTicket accepted a closed pool")
	}
	if err := st.CancelChannelTicket(token); err == nil {
		t.Fatal("CancelChannelTicket accepted a closed pool")
	}
}
