package store

import (
	"strings"
	"testing"
)

func TestPostgresEnqueueRejectsClosedStoreAndFullBarrier(t *testing.T) {
	closed := &PostgresStore{closed: true}
	if err := closed.enqueue(postgresWriteJob{run: func() error { return nil }}); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed store enqueue error=%v", err)
	}

	full := &PostgresStore{writeQueue: make(chan postgresWriteJob, 1)}
	full.writeQueue <- postgresWriteJob{label: "occupy queue", run: func() error { return nil }}
	if err := full.enqueue(postgresWriteJob{label: "flush barrier", done: make(chan struct{})}); err == nil ||
		!strings.Contains(err.Error(), "queue full") {
		t.Fatalf("full barrier enqueue error=%v", err)
	}
}
