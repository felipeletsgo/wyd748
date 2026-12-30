package store

import (
	"context"
	"testing"

	"wydgo/internal/control"
	"wydgo/internal/disposabledb/dbtest"
)

func TestPostgresSanctionMethodsRejectInvalidInputBeforeStorage(t *testing.T) {
	valid := control.SanctionCommand{Version: 1, RequestID: "request-000000001", Account: "player",
		Kind: control.SanctionBan, Reason: "confirmed abuse"}

	for _, tc := range []struct {
		name  string
		store *PostgresStore
		actor string
		cmd   control.SanctionCommand
	}{
		{name: "read only", store: &PostgresStore{readOnly: true}, actor: "operator", cmd: valid},
		{name: "invalid command", store: &PostgresStore{}, actor: "operator", cmd: control.SanctionCommand{}},
		{name: "missing actor", store: &PostgresStore{}, actor: "", cmd: valid},
	} {
		t.Run("add/"+tc.name, func(t *testing.T) {
			if _, _, err := tc.store.AddSanction(context.Background(), tc.actor, tc.cmd); err == nil {
				t.Fatal("AddSanction accepted invalid input")
			}
		})
	}

	for _, tc := range []struct {
		name, account, kind, actor, reason string
		id                                 int64
	}{
		{name: "zero id", id: 0, account: "player", kind: control.SanctionBan, actor: "operator", reason: "appeal accepted"},
		{name: "invalid account", id: 1, account: "bad account", kind: control.SanctionBan, actor: "operator", reason: "appeal accepted"},
		{name: "invalid kind", id: 1, account: "player", kind: "kick", actor: "operator", reason: "appeal accepted"},
		{name: "missing actor", id: 1, account: "player", kind: control.SanctionBan, actor: "", reason: "appeal accepted"},
		{name: "blank reason", id: 1, account: "player", kind: control.SanctionBan, actor: "operator", reason: " "},
	} {
		t.Run("revoke/"+tc.name, func(t *testing.T) {
			if _, _, err := (&PostgresStore{}).RevokeSanction(context.Background(), tc.id, tc.account, tc.kind, tc.actor, tc.reason); err == nil {
				t.Fatal("RevokeSanction accepted invalid input")
			}
		})
	}

	for _, tc := range []struct {
		name    string
		account string
		limit   int
	}{
		{name: "empty account", account: "", limit: 1},
		{name: "zero limit", account: "player", limit: 0},
		{name: "excessive limit", account: "player", limit: 201},
	} {
		t.Run("list/"+tc.name, func(t *testing.T) {
			if _, _, err := (&PostgresStore{}).ListSanctions(context.Background(), tc.account, tc.limit); err == nil {
				t.Fatal("ListSanctions accepted an invalid query")
			}
		})
	}
}

func TestPostgresSanctionMethodsReportClosedPoolFailures(t *testing.T) {
	st := &PostgresStore{pool: dbtest.ClosedPool(t)}
	ctx := context.Background()
	cmd := control.SanctionCommand{Version: 1, RequestID: "request-000000002", Account: "player",
		Kind: control.SanctionBan, Reason: "confirmed abuse"}
	if _, _, err := st.AddSanction(ctx, "operator", cmd); err == nil {
		t.Fatal("AddSanction accepted a closed pool")
	}
	if _, _, err := st.RevokeSanction(ctx, 1, "player", control.SanctionBan, "operator", "appeal accepted"); err == nil {
		t.Fatal("RevokeSanction accepted a closed pool")
	}
	if _, _, err := st.ListSanctions(ctx, "player", 10); err == nil {
		t.Fatal("ListSanctions accepted a closed pool")
	}
}
