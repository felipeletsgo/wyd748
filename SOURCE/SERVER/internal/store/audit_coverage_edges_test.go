package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"wydgo/internal/disposabledb/dbtest"
	"wydgo/internal/model"
)

func TestValidatePremiumEntriesRejectsAFullerCatalog(t *testing.T) {
	tooMany := make([]PremiumCatalogEntry, PremiumCatalogSlots+1)
	if err := ValidatePremiumEntries(tooMany); err == nil || !strings.Contains(err.Error(), "maximum") {
		t.Fatalf("expected maximum entries error, got %v", err)
	}

}

func TestPostgresStateFenceKeyNormalizesTheUID(t *testing.T) {
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "invalid-uid"} {
		if _, err := postgresStateFenceKey(invalid); err == nil {
			t.Errorf("accepted the charstate UID %q", invalid)
		}
	}
	if got, err := postgresStateFenceKey(strings.ToUpper(uid)); err != nil || got != uid {
		t.Fatalf("postgresStateFenceKey = (%q, %v), want %q", got, err, uid)
	}
}

func TestDonateAndNPCDefinitionWritesRefuseInvalidInput(t *testing.T) {
	closed := &PostgresStore{pool: dbtest.ClosedPool(t)}
	if credits, err := closed.PendingDonateCredits(context.Background(), nil, 10); err != nil || credits != nil {
		t.Fatalf("empty accounts PendingDonateCredits = (%v, %v)", credits, err)
	}
	if credits, err := closed.PendingDonateCredits(context.Background(), []string{"acc"}, 0); err != nil || credits != nil {
		t.Fatalf("zero limit PendingDonateCredits = (%v, %v)", credits, err)
	}
	if _, err := closed.PendingDonateCredits(context.Background(), []string{"acc"}, 5); err == nil {
		t.Fatal("expected closed pool error from PendingDonateCredits")
	}

	ro := &PostgresStore{readOnly: true}
	if err := ro.SaveDonateAccount(&model.Account{Name: "acc", PasswordHash: "h"}, nil, nil, 0); err == nil || !IsWriteRejected(err) {
		t.Fatalf("expected certified read-only rejection from SaveDonateAccount, got %v", err)
	}
	if err := closed.SaveDonateAccount(nil, nil, nil, 0); err == nil || !IsWriteRejected(err) {
		t.Fatalf("expected certified nil-account rejection from SaveDonateAccount, got %v", err)
	}

	if _, err := ro.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{{Channel: 1, Name: "Shop", ExpectedVersion: 1, RestoreSource: true}}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("expected read-only error from SaveNPCDefinitions, got %v", err)
	}
	if _, err := closed.SaveNPCDefinitions(context.Background(), nil, "admin", "valid reason"); err == nil {
		t.Fatal("expected empty batch rejection")
	}
	if _, err := closed.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{{
		Channel:         1,
		Name:            "Shop",
		ExpectedVersion: 1,
		RestoreSource:   true,
		Definition:      json.RawMessage(`{"name":"Shop"}`),
	}}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "restore cannot include a definition") {
		t.Fatalf("expected restore+definition error, got %v", err)
	}
	if _, err := closed.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{
		{Channel: 2, Name: "Shop", ExpectedVersion: 1, Definition: json.RawMessage(`{"name":"Shop"}`)},
		{Channel: 1, Name: "Other", ExpectedVersion: 1, Definition: json.RawMessage(`{"name":"Mismatch"}`)},
	}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected mismatched NPC name error, got %v", err)
	}
	if _, err := closed.LoadNPCDefinitions(context.Background(), 1); err == nil {
		t.Fatal("expected closed pool error from LoadNPCDefinitions")
	}
}
