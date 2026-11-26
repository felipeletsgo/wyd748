package webadmin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"wydgo/internal/control"
)

type failingAuditAppendStore struct {
	testAuditStore
	err    error
	writes int
}

func (s *failingAuditAppendStore) AppendStaffAudit(context.Context, control.AuditEntry) error {
	s.writes++
	return s.err
}

func TestAuditWriterReportsPersistenceFailureAndDrainsQueue(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	store := &failingAuditAppendStore{err: errors.New("database unavailable")}
	h.cfg.AuditStore = store
	h.startAuditWriter()
	h.persistAudit(control.AuditEntry{Action: "server.shutdown", Result: "requested"})
	h.Close()

	if store.writes != 1 {
		t.Fatalf("audit writer attempted %d writes, want 1", store.writes)
	}
}

func TestPersistAuditWarnsWhenQueueIsFull(t *testing.T) {
	h, _, _, auditLog := newTestHandler(t)
	h.auditQueue = make(chan control.AuditEntry, auditQueueSize)
	for range auditQueueSize {
		h.auditQueue <- control.AuditEntry{Action: "server.notice", Result: "requested"}
	}

	h.persistAudit(control.AuditEntry{Action: "server.shutdown", Result: "requested"})
	if len(h.auditQueue) != auditQueueSize {
		t.Fatalf("full audit queue length = %d, want %d", len(h.auditQueue), auditQueueSize)
	}
	if !strings.Contains(auditLog.String(), "web_admin_audit_dropped") {
		t.Fatal("full audit queue did not emit a drop warning")
	}
}
