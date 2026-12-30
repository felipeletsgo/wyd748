package webadmin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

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
	h.startAuditWriter(auditPruneFirst)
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

	before := metricAuditOverflow.Value()
	h.persistAudit(control.AuditEntry{Action: "server.shutdown", Result: "requested"})
	if len(h.auditQueue) != auditQueueSize {
		t.Fatalf("full audit queue length = %d, want %d", len(h.auditQueue), auditQueueSize)
	}
	if !strings.Contains(auditLog.String(), "web_admin_audit_dropped") {
		t.Fatal("full audit queue did not emit a drop warning")
	}
	if got := metricAuditOverflow.Value() - before; got != 1 {
		t.Fatalf("audit overflow increased by %d, want 1", got)
	}
}

type blockingAuditWorkerStore struct {
	testAuditStore
	pruneStarted chan struct{}
	appendCalls  chan control.AuditEntry
	blockAppend  bool
}

func (s *blockingAuditWorkerStore) PruneStaffAudit(ctx context.Context, _ time.Time, _ int) (int64, error) {
	close(s.pruneStarted)
	<-ctx.Done()
	return 0, ctx.Err()
}

func (s *blockingAuditWorkerStore) AppendStaffAudit(ctx context.Context, entry control.AuditEntry) error {
	s.appendCalls <- entry
	if s.blockAppend {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func TestAuditWriterDrainsWhileRetentionIsStalled(t *testing.T) {
	h, _, _, auditLog := newTestHandler(t)
	store := &blockingAuditWorkerStore{pruneStarted: make(chan struct{}), appendCalls: make(chan control.AuditEntry, 2)}
	h.cfg.AuditStore = store
	h.startAuditWriter(0)
	t.Cleanup(h.Close)
	select {
	case <-store.pruneStarted:
	case <-time.After(10 * time.Second):
		t.Fatal("audit retention did not start")
	}

	h.persistAudit(control.AuditEntry{Action: "server.notice"})
	select {
	case entry := <-store.appendCalls:
		if entry.Action != "server.notice" {
			t.Fatal(entry)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("retention blocked an audit append")
	}

	h.persistAudit(control.AuditEntry{Action: "server.shutdown"})
	h.Close()
	select {
	case entry := <-store.appendCalls:
		if entry.Action != "server.shutdown" {
			t.Fatal(entry)
		}
	default:
		t.Fatal("shutdown lost an accepted audit entry")
	}
	select {
	case <-h.pruneDone:
	default:
		t.Fatal("shutdown returned before cancelled retention finished")
	}
	if strings.Contains(auditLog.String(), "web_admin_audit_flush_timeout") {
		t.Fatal("cancelled retention caused an audit flush timeout")
	}
}

func TestAuditShutdownReportsBacklogAndDropsSeparately(t *testing.T) {
	h, _, _, auditLog := newTestHandler(t)
	store := &blockingAuditWorkerStore{appendCalls: make(chan control.AuditEntry, 2), blockAppend: true}
	h.cfg.AuditStore = store
	h.startAuditWriter(auditPruneFirst)
	t.Cleanup(h.Close)
	before := metricAuditShutdownDropped.Value()
	h.persistAudit(control.AuditEntry{Action: "in-flight"})
	select {
	case <-store.appendCalls:
	case <-time.After(10 * time.Second):
		t.Fatal("audit write did not start")
	}
	h.persistAudit(control.AuditEntry{Action: "queued"})
	h.closeOnce.Do(func() { h.closeAudit(20 * time.Millisecond) })
	select {
	case <-h.auditDone:
	case <-time.After(10 * time.Second):
		t.Fatal("audit writer did not respect shutdown cancellation")
	}
	if got := metricAuditShutdownDropped.Value() - before; got != 2 {
		t.Fatalf("shutdown dropped %d records, want 2", got)
	}
	if len(store.appendCalls) != 0 {
		t.Fatal("audit writer attempted a new database write after cancellation")
	}
	for _, want := range []string{`"msg":"web_admin_audit_flush_timeout","queued":1`,
		`"msg":"web_admin_audit_shutdown_dropped","count":2`} {
		if !strings.Contains(auditLog.String(), want) {
			t.Fatalf("missing %s in audit log %s", want, auditLog)
		}
	}
}
