package store

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

func TestPostgresPasswordLink(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	name := fmt.Sprintf("pl%010d", time.Now().UnixNano()%10_000_000_000)
	a := postgresTestAccount(name, "LinkOwner", model.Item{Index: 4011})
	a.PasswordHash = "pbkdf2-sha256$600000$" + strings.Repeat("A", 22) + "$" + strings.Repeat("a", 43)
	if err := st.CreateAccount(a); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, name)
		_, _ = st.pool.Exec(context.Background(), `DELETE FROM staff_audit WHERE details->>'target_account'=$1`, name)
	})
	entry := control.AuditEntry{Actor: "operator", Action: "account.password_link", Result: "succeeded", Details: map[string]any{"target_account": name}}
	hash := func(text string) []byte { sum := sha256.Sum256([]byte(text)); return sum[:] }
	count := func(query string) (n int) {
		t.Helper()
		if err := st.pool.QueryRow(ctx, query, name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	links := func() int { return count(`SELECT count(*) FROM password_resets WHERE account_key=$1`) }
	audits := func() int { return count(`SELECT count(*) FROM staff_audit WHERE details->>'target_account'=$1`) }

	expires, err := st.CreatePasswordLink(ctx, name, hash("one"), entry)
	if err != nil || time.Until(expires) < 29*time.Minute || time.Until(expires) > 31*time.Minute || links() != 1 || audits() != 1 {
		t.Fatalf("link: %v %v links=%d audits=%d", expires, err, links(), audits())
	}
	if _, err := st.CreatePasswordLink(ctx, "nosuchacct1", hash("two"), entry); !IsAccountMissing(err) || audits() != 1 {
		t.Fatalf("missing account: %v audits=%d", err, audits())
	}
	// Without its audit row, the link must not exist.
	if _, err := st.CreatePasswordLink(ctx, name, hash("three"), control.AuditEntry{}); err == nil || links() != 1 {
		t.Fatalf("link without an audit row: %v links=%d", err, links())
	}
	if _, err := st.CreatePasswordLink(ctx, name, []byte("short"), entry); err == nil {
		t.Fatal("accepted an invalid hash")
	}
	next := strings.Replace(a.PasswordHash, "$aaa", "$bbb", 1)
	if next == a.PasswordHash {
		t.Fatal("the test needs two different hashes")
	}
	var owner *string
	if err := st.pool.QueryRow(ctx, `SELECT wyd_complete_password_reset($1,$2)`, hash("one"), next).Scan(&owner); err != nil || owner == nil || *owner != a.Name {
		t.Fatalf("use the link: %v %v", owner, err)
	}
	if changed, err := st.LoadAccount(name); err != nil || changed.PasswordHash != next {
		t.Fatalf("password after the link: %v", err)
	}
	if err := st.pool.QueryRow(ctx, `SELECT wyd_complete_password_reset($1,$2)`, hash("one"), a.PasswordHash).Scan(&owner); err != nil || owner != nil {
		t.Fatalf("second use: %v %v", owner, err)
	}
}
