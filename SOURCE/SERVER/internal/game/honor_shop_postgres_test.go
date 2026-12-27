package game

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestHonorPurchasePostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	w, p, _, _, _ := honorShopFixture(t, 115)
	p.Account.Name, p.Char.Name = "honorpg"+time.Now().UTC().Format("150405.000000000"), "HonorPG"
	delete(w.playersByCharacterUID, p.Char.UID)
	p.Char.UID = ""
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(p.Account.Name))
	})
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	w.indexPlayerCharacter(p)
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("account admission failed")
	}
	queue := newCriticalTestQueue(t, st, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	assertDurable := func(honor uint32, items ...uint16) {
		t.Helper()
		account, err := st.LoadAccount(p.Account.Name)
		if err != nil || account == nil {
			t.Fatalf("load: %v", err)
		}
		state, err := st.LoadCharState(account.Chars[0].UID)
		if err != nil || state == nil {
			t.Fatalf("load state: %v", err)
		}
		for slot, item := range items {
			if account.Chars[0].Inv[slot].Index != item || account.Chars[0].Inv[slot] != p.Char.Inv[slot] {
				t.Fatalf("slot %d holds %+v, want item %d", slot, account.Chars[0].Inv[slot], item)
			}
		}
		if account.Chars[0].Inv[len(items)] != (model.Item{}) || account.Chars[0].Gold != 7 ||
			state.SpecialCoins[honorCounter] != honor || state.SpecialCoins[fameCounter] != 3 {
			t.Fatalf("durable balance %v, gold %d", state.SpecialCoins, account.Chars[0].Gold)
		}
	}
	for _, step := range []struct {
		slot  uint16
		honor uint32
		items []uint16
	}{{3, 65, []uint16{3336}}, {0, 5, []uint16{3336, 4144}}} {
		w.onBuyItem(p.Session, honorShopRequest(p, step.slot))
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		assertDurable(step.honor, step.items...)
	}
	// The remaining five points buy nothing.
	w.onBuyItem(p.Session, honorShopRequest(p, 1))
	if len(queue.pending) != 0 || counterBalance(p, honorCounter) != 5 {
		t.Fatal("an unpaid purchase was submitted")
	}
	assertDurable(5, 3336, 4144)
}
