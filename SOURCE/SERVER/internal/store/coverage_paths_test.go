package store

import (
	"context"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestPostgresStoreReadAndWriteAdmissionValidation(t *testing.T) {
	closed := &PostgresStore{closed: true}
	if err := closed.Ping(context.Background()); err == nil {
		t.Fatal("closed store ping succeeded")
	}
	var nilStore *PostgresStore
	if err := nilStore.Ping(context.Background()); err == nil {
		t.Fatal("nil store ping succeeded")
	}

	if _, err := closed.ReadPersistentPlayer(nil, "user", "uid"); err == nil || !strings.Contains(err.Error(), "missing context") {
		t.Fatalf("nil persistent-player context error=%v", err)
	}
	if _, err := closed.ReadPersistentPlayer(context.Background(), " ", "uid"); err == nil {
		t.Fatal("blank account was accepted")
	}
	if _, err := closed.ReadPersistentPlayer(context.Background(), strings.Repeat("a", 13), "uid"); err == nil {
		t.Fatal("long account was accepted")
	}
	if _, err := closed.ReadPersistentPlayer(context.Background(), "user", "bad-uid"); err == nil {
		t.Fatal("invalid character UID was accepted")
	}
	if _, err := closed.ReadPersistentPlayer(context.Background(), "user", "aaaaaaaaaaaa4aaa8aaaaaaaaaaaaaaa"); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed persistent-player store error=%v", err)
	}

	if _, err := closed.ReadAccountDirectory(nil, "", "", 20); err == nil {
		t.Fatal("nil account-directory context was accepted")
	}
	for _, query := range []struct {
		search, cursor string
		limit          int
	}{{"bad-name", "", 20}, {"", "bad cursor", 20}, {"", "", 0}, {"", "", 51}} {
		if _, err := closed.ReadAccountDirectory(context.Background(), query.search, query.cursor, query.limit); err == nil {
			t.Errorf("invalid query was accepted: %+v", query)
		}
	}
	if _, err := closed.ReadAccountDirectory(context.Background(), "valid", "", 20); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed account-directory store error=%v", err)
	}
	readOnly := &PostgresStore{readOnly: true}
	for name, err := range map[string]error{
		"save account":        readOnly.SaveAccount(postgresTestAccount("user", "User", model.Item{})),
		"create account":      readOnly.CreateAccount(postgresTestAccount("user", "User", model.Item{})),
		"save instance state": readOnly.SaveInstanceState(nil),
	} {
		if err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("%s error=%v", name, err)
		}
	}
	if err := (&PostgresStore{}).SaveInstanceState(&model.InstanceStateSnapshot{Version: -1}); err == nil {
		t.Fatal("invalid PostgreSQL instance-state version was accepted")
	}
	if err := (&PostgresStore{closed: true}).SaveInstanceState(nil); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("closed instance-state writer error=%v", err)
	}
}
