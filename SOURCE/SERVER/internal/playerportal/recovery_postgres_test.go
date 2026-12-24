package playerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/account"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// testRestrictedRecovery runs inside TestPlayerDatabaseIntegration with the
// real wyd_player role.
func testRestrictedRecovery(t *testing.T, ctx context.Context, writer *store.PostgresStore, owner *pgxpool.Pool, db *Database) {
	t.Helper()
	const email = "one@example.com"
	register := func(name, address string) (*model.Account, error) {
		return account.Create(emailRegistration{Backend: db, registrar: db, email: address}, name, "Safe1234", "Safe1234")
	}
	session, err := register("MailOne", email)
	if err != nil {
		t.Fatal(err)
	}
	if !account.ValidStarterCargo(&session.Cargo) {
		t.Fatal("registration with an address lost the starter rewards")
	}
	if _, err := register("MailTwo", email); err != nil {
		t.Fatal(err)
	}
	if _, err := register("MailOther", "other@example.com"); err != nil {
		t.Fatal(err)
	}
	// An address that the database refuses must not leave an account.
	if _, err := register("MailBad", "Not An Address"); err == nil {
		t.Fatal("stored an invalid address")
	}
	if exists, err := writer.AccountNameExists("MailBad"); err != nil || exists {
		t.Fatalf("failed registration left an account: %t %v", exists, err)
	}

	start := func(address string) []string {
		t.Helper()
		var secrets []string
		var hashes [][]byte
		for range maxResetAccounts {
			secret, hash := resetToken()
			secrets, hashes = append(secrets, secret), append(hashes, hash)
		}
		names, err := db.StartPasswordReset(ctx, address, hashes)
		if err != nil {
			t.Fatal(err)
		}
		if address == email && !reflect.DeepEqual(names, []string{"MailOne", "MailTwo"}) || address != email && len(names) != 0 {
			t.Fatalf("accounts of %s: %v", address, names)
		}
		return secrets[:len(names)]
	}
	row := func(key string) (payload map[string]any, rest string) {
		t.Helper()
		var raw []byte
		if err := owner.QueryRow(ctx, `SELECT payload, version || ' ' || updated_at FROM accounts WHERE name_key=$1`, key).Scan(&raw, &rest); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload, rest
	}
	hashOf := func(password string) string {
		t.Helper()
		hash, err := account.HashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	complete := func(secret, hash, want string) {
		t.Helper()
		if name, err := db.CompletePasswordReset(ctx, resetTokenHash(secret), hash); err != nil || name != want {
			t.Fatalf("complete: %q %v, want %q", name, err, want)
		}
	}
	start("nobody@example.com")

	first, second, expired := start(email), start(email), start(email)
	if name, err := db.PasswordResetAccount(ctx, resetTokenHash(first[1])); err != nil || name != "MailTwo" {
		t.Fatalf("account of the link: %q %v", name, err)
	}
	if _, err := owner.Exec(ctx, `UPDATE password_resets SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, resetTokenHash(expired[0])); err != nil {
		t.Fatal(err)
	}
	firstHash := hashOf("Changed99")
	if name, err := db.PasswordResetAccount(ctx, resetTokenHash(expired[0])); err != nil || name != "" {
		t.Fatalf("expired link: %q %v", name, err)
	}
	complete(expired[0], firstHash, "")
	if _, err := db.CompletePasswordReset(ctx, resetTokenHash(first[0]), "plain-text"); err == nil || !strings.Contains(err.Error(), "23514") || strings.Contains(err.Error(), "plain-text") {
		t.Fatalf("invalid hash: %v", err)
	}
	before, restBefore := row("mailone")
	other, _ := row("mailtwo")
	complete(first[0], firstHash, "MailOne")
	after, restAfter := row("mailone")
	if after["passwordHash"] != firstHash || restBefore != restAfter {
		t.Fatalf("hash or row metadata: %s %s", restBefore, restAfter)
	}
	delete(before, "passwordHash")
	delete(after, "passwordHash")
	if unchanged, _ := row("mailtwo"); !reflect.DeepEqual(before, after) || !reflect.DeepEqual(other, unchanged) {
		t.Fatal("the link changed another field or account")
	}
	complete(first[0], hashOf("Another99"), "")  // the same link again
	complete(second[0], hashOf("Another99"), "") // another link from before the change
	if name, err := db.PasswordResetAccount(ctx, resetTokenHash(second[0])); err != nil || name != "" {
		t.Fatalf("link from before the change: %q %v", name, err)
	}

	// The game session still holds the previous hash and saves its progress.
	if err := writer.SaveAccount(session); err != nil {
		t.Fatal(err)
	}
	if _, err := account.Authenticate(writer, "mailone", "Changed99"); err != nil {
		t.Fatalf("new password after a game save: %v", err)
	}
	if _, err := account.Authenticate(writer, "mailone", "Safe1234"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("previous password after a game save: %v", err)
	}

	// A normal password change also ends the open links.
	open := start(email)
	if err := db.ChangePassword(ctx, "MailOne", firstHash, hashOf("Normal999")); err != nil {
		t.Fatal(err)
	}
	complete(open[0], hashOf("Another99"), "")

	// Many uses of the links of one account have one winner and no deadlock.
	links := []string{start(email)[1], start(email)[1], start(email)[1]}
	var group sync.WaitGroup
	results := make(chan string, 12)
	for i := range 12 {
		hash := "pbkdf2-sha256$600000$" + strings.Repeat("A", 22) + "$" + strings.Repeat(string(rune('a'+i)), 43)
		group.Go(func() {
			name, err := db.CompletePasswordReset(ctx, resetTokenHash(links[i%3]), hash)
			results <- fmt.Sprint(name, err)
		})
	}
	group.Wait()
	close(results)
	count := map[string]int{}
	for result := range results {
		count[result]++
	}
	if count["MailTwo<nil>"] != 1 || count["<nil>"] != 11 {
		t.Fatalf("concurrent uses: %v", count)
	}

	// Later accounts cannot remove the oldest ones from the message.
	for i := range maxResetAccounts {
		name := fmt.Sprintf("late%d", i)
		if _, err := owner.Exec(ctx, `INSERT INTO accounts(name_key,payload) SELECT $1, jsonb_set(payload,'{name}',to_jsonb($1::text)) FROM accounts WHERE name_key='mailother'`, name); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `INSERT INTO account_emails(account_key,email) VALUES($1,$2)`, name, email); err != nil {
			t.Fatal(err)
		}
	}
	hashes := make([][]byte, maxResetAccounts)
	for i := range hashes {
		_, hashes[i] = resetToken()
	}
	if names, err := db.StartPasswordReset(ctx, email, hashes); err != nil || len(names) != maxResetAccounts || names[0] != "MailOne" || names[1] != "MailTwo" {
		t.Fatalf("accounts of a crowded address: %v %v", names, err)
	}

	// The role reaches the addresses and links only through the functions.
	for _, query := range []string{
		`SELECT * FROM account_emails`, `UPDATE account_emails SET email='x@example.com'`, `INSERT INTO account_emails(account_key,email) VALUES('mailone','x@example.com')`,
		`SELECT * FROM password_resets`, `INSERT INTO password_resets(token_hash,account_key,credential,expires_at) VALUES(sha256('x'),'mailone',sha256('x'),now()+interval '1 day')`,
	} {
		var pgerr *pgconn.PgError
		if _, err := db.pool.Exec(ctx, query); !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var stored bool
	for _, name := range []string{"mailone", "webplayer"} { // with and without an address
		if err := db.pool.QueryRow(ctx, `SELECT wyd_set_registration_email($1,'thief@example.com')`, name).Scan(&stored); err != nil || stored {
			t.Fatalf("an existing account received an address: %t %v", stored, err)
		}
	}

	// Removal of an account removes its address and links.
	if _, err := owner.Exec(ctx, `DELETE FROM accounts WHERE name_key LIKE 'mail%' OR name_key LIKE 'late%'`); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM account_emails)+(SELECT count(*) FROM password_resets)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d private rows stayed: %v", left, err)
	}
}
