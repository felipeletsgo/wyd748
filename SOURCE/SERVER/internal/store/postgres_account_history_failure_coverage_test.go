package store

import (
	"context"
	"testing"
	"wydgo/internal/disposabledb/dbtest"
)

func TestAccountHistoryListFunctionsReturnClosedPoolErrors(t *testing.T) {
	st := &PostgresStore{pool: dbtest.ClosedPool(t)}
	if _, _, err := st.ListStaffAuditForAccount(context.Background(), "validaccount", 1); err == nil {
		t.Fatal("ListStaffAuditForAccount accepted a closed pool")
	}
	if _, _, err := st.ListAccountNotes(context.Background(), "validaccount", 1); err == nil {
		t.Fatal("ListAccountNotes accepted a closed pool")
	}
}

func TestListAccountNotesReportsMissingAccount(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	if _, _, err := st.ListAccountNotes(ctx, "missing", 10); !IsAccountMissing(err) {
		t.Fatalf("ListAccountNotes() error = %v, want missing account", err)
	}
}
