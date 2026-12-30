package store

import (
	"context"
	"strings"
	"testing"
	"wydgo/internal/disposabledb/dbtest"
)

func TestAddDonateCreditRejectsReadOnlyAndInvalidInput(t *testing.T) {
	valid := DonateCredit{Account: "player", Amount: 1, Reason: "coverage", Source: DonateSourceStaff, Actor: "staff"}
	if _, _, err := (&PostgresStore{readOnly: true}).AddDonateCredit(context.Background(), valid); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("read-only AddDonateCredit() error = %v", err)
	}
	if _, _, err := (&PostgresStore{}).AddDonateCredit(context.Background(), DonateCredit{}); err == nil {
		t.Fatal("AddDonateCredit accepted an invalid credit before database access")
	}
}

func TestAddDonateCreditReportsClosedPoolError(t *testing.T) {
	valid := DonateCredit{Account: "player", Amount: 1, Reason: "coverage", Source: DonateSourceStaff, Actor: "staff"}
	if _, _, err := (&PostgresStore{pool: dbtest.ClosedPool(t)}).AddDonateCredit(context.Background(), valid); err == nil {
		t.Fatal("AddDonateCredit accepted a closed pool")
	}
}
