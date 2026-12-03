package game

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

func TestPremiumPollMakesProgressPastCappedCreditsPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })

	w := newZoneTestWorld()
	queue := newCriticalTestQueue(t, pg, 1, 8)
	w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(queue)
	w.commands = make(chan command, 8)
	w.accountSessions = make(map[string]*net.Session)
	seed := func(id uint16, name string, balance uint32) *Player {
		t.Helper()
		account := newShutdownAccount(name)
		account.PasswordHash, account.Donate = "premium-poll-test-hash", balance
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		account.Chars[0].UID = uid
		if err := pg.CreateAccount(account); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = conn.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", name)
		})
		p := addShutdownPlayer(w, id, account)
		claimCriticalTestPlayers(t, w, p)
		return p
	}
	capped := seed(41, "prauditcap", model.MaxDonateBalance)
	peer := seed(42, "prauditpeer", 50)
	if _, err := conn.Exec(ctx, "INSERT INTO donate_credits(account_key, amount, reason, source) SELECT $1, 1, 'poll regression', 'staff' FROM generate_series(1,$2::int)", capped.Account.Name, premiumCreditBatch); err != nil {
		t.Fatal(err)
	}
	credit, _, err := pg.AddDonateCredit(ctx, store.DonateCredit{
		Account: peer.Account.Name, Amount: 13, Source: store.DonateSourceStaff, Actor: "fixture", Reason: "poll regression"})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	poll := func() {
		t.Helper()
		w.tickPremium(now)
		select {
		case cmd := <-w.commands:
			w.handle(cmd)
		case <-time.After(5 * time.Second):
			t.Fatal("premium poll did not return")
		}
		if len(queue.pending) > 0 {
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
		}
		now = now.Add(premiumPollInterval)
	}
	for range 3 {
		poll()
	}
	summary, err := pg.DonateSummary(ctx, peer.Account.Name, 3)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Balance != 63 || peer.Account.Donate != 63 || len(summary.Pending) != 0 ||
		len(summary.Ledger) != 1 || summary.Ledger[0].CreditID != credit.ID {
		t.Fatalf("capped account starved peer's credit after three polls: live=%d stored=%d pending=%d ledger=%d",
			peer.Account.Donate, summary.Balance, len(summary.Pending), len(summary.Ledger))
	}
	pending, err := pg.PendingDonateCredits(ctx, []string{capped.Account.Name}, premiumCreditBatch)
	if err != nil || len(pending) != premiumCreditBatch {
		t.Fatalf("deferred credits were lost: count=%d err=%v", len(pending), err)
	}
	// Restore enough balance capacity to settle the oldest deferred page.
	capped.Account.Donate -= premiumCreditBatch
	if err := pg.SaveAccount(capped.Account); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		poll()
	}
	var applied int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM donate_credits WHERE account_key=$1 AND applied_at IS NOT NULL", capped.Account.Name).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != premiumCreditBatch || capped.Account.Donate != model.MaxDonateBalance || peer.Account.Donate != 63 {
		t.Fatalf("repeated polls settled incorrectly: applied=%d capped=%d peer=%d", applied, capped.Account.Donate, peer.Account.Donate)
	}
}
