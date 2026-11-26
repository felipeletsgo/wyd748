package store

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

func TestPostgresAccountHistoryRejectsReadOnlyAndInvalidInputs(t *testing.T) {
	ctx := context.Background()
	readOnly := &PostgresStore{readOnly: true}
	if err := readOnly.RecordAccountLogin(ctx, "player", "198.51.100.1", 1); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only login record returned %v", err)
	}

	store := &PostgresStore{}
	for _, tc := range []struct {
		name, account, clientIP string
		channel                 int
	}{
		{name: "invalid account", account: "../player", clientIP: "198.51.100.1", channel: 1},
		{name: "oversized address", account: "player", clientIP: strings.Repeat("x", 65), channel: 1},
		{name: "channel zero", account: "player", clientIP: "198.51.100.1", channel: 0},
		{name: "channel above wire range", account: "player", clientIP: "198.51.100.1", channel: 256},
	} {
		t.Run("login/"+tc.name, func(t *testing.T) {
			if err := store.RecordAccountLogin(ctx, tc.account, tc.clientIP, tc.channel); err == nil {
				t.Fatal("invalid login record was accepted")
			}
		})
	}

	for _, tc := range []struct {
		name, account string
		limit         int
	}{
		{name: "audit invalid account", account: "../player", limit: 1},
		{name: "audit zero limit", account: "player", limit: 0},
		{name: "audit limit too large", account: "player", limit: 101},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := store.ListStaffAuditForAccount(ctx, tc.account, tc.limit); err == nil {
				t.Fatal("invalid account audit query was accepted")
			}
		})
	}
	for _, limit := range []int{0, 101} {
		t.Run("notes/invalid-limit-"+strconv.Itoa(limit), func(t *testing.T) {
			if _, _, err := store.ListAccountNotes(ctx, "player", limit); err == nil {
				t.Fatalf("invalid note limit %d was accepted", limit)
			}
		})
	}
}
