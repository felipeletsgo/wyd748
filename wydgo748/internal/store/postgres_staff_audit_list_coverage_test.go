package store

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/control"
)

func TestListStaffAuditRejectsInvalidQueriesBeforeDatabase(t *testing.T) {
	st := &PostgresStore{}
	for _, query := range []control.AuditQuery{
		{Limit: 0},
		{Limit: 101},
		{Limit: 1, Before: -1},
	} {
		if _, err := st.ListStaffAudit(context.Background(), query); err == nil || !strings.Contains(err.Error(), "invalid audit query") {
			t.Fatalf("ListStaffAudit(%+v) error = %v, want invalid audit query", query, err)
		}
	}
}

func TestListStaffAuditReportsCorruptStoredDetails(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	actor := fmt.Sprintf("auditcoverage-%d", time.Now().UnixNano())
	if _, err := st.pool.Exec(ctx, `INSERT INTO staff_audit(actor,action,result,details) VALUES($1,'server.notice','ok','"not-an-object"'::jsonb)`, actor); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM staff_audit WHERE actor=$1`, actor)
	})
	if _, err := st.ListStaffAudit(ctx, control.AuditQuery{Actor: actor, Limit: 1}); err == nil || !strings.Contains(err.Error(), "corrupted audit details") {
		t.Fatalf("ListStaffAudit() error = %v, want corrupt detail error", err)
	}
}

func TestListStaffAuditReturnsClosedPoolError(t *testing.T) {
	pool := closedPostgresPoolForCoverage(t)
	if _, err := (&PostgresStore{pool: pool}).ListStaffAudit(context.Background(), control.AuditQuery{Limit: 1}); err == nil {
		t.Fatal("ListStaffAudit() accepted a closed pool")
	}
}

func closedPostgresPoolForCoverage(t *testing.T) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	return pool
}

func TestAppendStaffAuditRejectsInvalidInputAndStorageFailures(t *testing.T) {
	ctx := context.Background()
	valid := control.AuditEntry{Action: "server.notice", Result: "ok"}
	if err := (&PostgresStore{readOnly: true}).AppendStaffAudit(ctx, valid); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only AppendStaffAudit() error = %v", err)
	}
	for _, entry := range []control.AuditEntry{{Result: "ok"}, {Action: "server.notice"}} {
		if err := (&PostgresStore{}).AppendStaffAudit(ctx, entry); err == nil || !strings.Contains(err.Error(), "invalid audit entry") {
			t.Fatalf("AppendStaffAudit(%+v) error = %v, want invalid entry", entry, err)
		}
	}
	unsupported := valid
	unsupported.Details = map[string]any{"callback": func() {}}
	if err := (&PostgresStore{}).AppendStaffAudit(ctx, unsupported); err == nil {
		t.Fatal("AppendStaffAudit accepted an unsupported details value")
	}
	if err := (&PostgresStore{pool: closedPostgresPoolForCoverage(t)}).AppendStaffAudit(ctx, valid); err == nil {
		t.Fatal("AppendStaffAudit accepted a closed pool")
	}
}

func TestPruneStaffAuditRejectsInvalidInputAndStorageFailures(t *testing.T) {
	ctx := context.Background()
	cutoff := time.Now()
	if _, err := (&PostgresStore{readOnly: true}).PruneStaffAudit(ctx, cutoff, 1); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only PruneStaffAudit() error = %v", err)
	}
	for _, limit := range []int{0, 10001} {
		if _, err := (&PostgresStore{}).PruneStaffAudit(ctx, cutoff, limit); err == nil || !strings.Contains(err.Error(), "invalid audit prune limit") {
			t.Fatalf("PruneStaffAudit(limit=%d) error = %v", limit, err)
		}
	}
	if _, err := (&PostgresStore{pool: closedPostgresPoolForCoverage(t)}).PruneStaffAudit(ctx, cutoff, 1); err == nil {
		t.Fatal("PruneStaffAudit accepted a closed pool")
	}
}
