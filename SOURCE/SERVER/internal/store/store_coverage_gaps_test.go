package store

import (
	"strings"
	"testing"

	"wydgo/internal/disposabledb/dbtest"
)

func TestPostgresBeginWriteRejectsClosedAndReadOnlyStores(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store *PostgresStore
		want  string
	}{
		{name: "closed", store: &PostgresStore{closed: true}, want: "closed"},
		{name: "read-only", store: &PostgresStore{readOnly: true}, want: "read-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if release, err := tc.store.beginPostgresWrite(); err == nil || release != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("beginPostgresWrite() = release-nil:%t, %v; want %q rejection", release == nil, err, tc.want)
			}
		})
	}
	open := &PostgresStore{}
	release, err := open.beginPostgresWrite()
	if err != nil || release == nil {
		t.Fatalf("open writable store rejected: release-nil=%t err=%v", release == nil, err)
	}
	release()
}

func TestPostgresGuildExportAndCharStateReadReportClosedPool(t *testing.T) {
	if err := (&PostgresStore{pool: dbtest.ClosedPool(t)}).exportGuildSingleton(); err == nil {
		t.Fatal("guild singleton export accepted a closed pool")
	}
	store := &PostgresStore{pool: dbtest.ClosedPool(t)}
	if state, err := store.LoadCharState("11111111-1111-4111-8111-111111111111"); err == nil || state != nil {
		t.Fatalf("charstate read accepted a closed pool: state=%+v err=%v", state, err)
	}
}
