package game

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// The history of one item follows it through the real World: drop, pickup by
// another player, trade back, second drop and expiry. An autosave without a
// change adds nothing.
func TestEconomyHistoryFollowsWorldOperations(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(ctx) })

	suffix := time.Now().UTC().Format("150405000000")
	a, _ := networkedTestPlayer(1, "EcoA"+suffix, 2100, 2100)
	b, _ := networkedTestPlayer(3, "EcoB"+suffix, 2100, 2101)
	w, _ := economyWorld(a, b)
	w.items[412] = model.ItemDef{Index: 412}
	clock := newFakeClock(time.Now())
	w.clock = clock
	a.Char.Inv[0] = model.Item{Index: 412}
	a.Char.Gold, b.Char.Gold = 1000, 50
	names := []string{strings.ToLower(a.Account.Name), strings.ToLower(b.Account.Name)}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, `DELETE FROM accounts WHERE name_key=ANY($1)`, names); err != nil {
			t.Error(err)
		}
	})
	for _, p := range []*Player{a, b} {
		p.Char.UID = ""
		if err := st.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	claimCriticalTestPlayers(t, w, a, b)
	w.store = st
	w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, st, 1, 4))
	uid := a.Char.Inv[0].UID

	var last int64
	next := func() string {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT id, reason, detail, kind, account_key, COALESCE(replace(character_uid::text,'-',''),''),
			counterpart, COALESCE(replace(item_uid::text,'-',''),''), delta, channel FROM game_events
			WHERE id>$1 AND account_key=ANY($2) ORDER BY id`, last, names)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var reason, detail, kind, account, character, counterpart, item string
			var delta int64
			var channel int16
			if err := rows.Scan(&last, &reason, &detail, &kind, &account, &character, &counterpart, &item, &delta, &channel); err != nil {
				t.Fatal(err)
			}
			actor := map[string]*Player{names[0]: a, names[1]: b}[account]
			if reason != "registration" && kind != "ground_expiry" && character != actor.Char.UID {
				t.Errorf("%s %s names character %q, want %q", reason, kind, character, actor.Char.UID)
			}
			if item != "" && item != uid {
				t.Errorf("%s %s names item %q, want %q", reason, kind, item, uid)
			}
			if reason != "registration" && byte(channel) != w.instanceRowChannel() {
				t.Errorf("%s %s names channel %d", reason, kind, channel)
			}
			who := map[string]string{names[0]: "a", names[1]: "b"}
			if other, player := who[counterpart]; player {
				counterpart = other
			}
			lines = append(lines, strings.TrimSpace(fmt.Sprintf("%s/%s %s %s %+d %s", reason, detail, kind, who[account], delta, counterpart)))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return strings.Join(lines, "\n")
	}
	expect := func(step, want string) {
		t.Helper()
		if got := next(); got != want {
			t.Fatalf("%s recorded\n%s\nwant\n%s", step, got, want)
		}
	}
	drop := func() *GroundItem {
		t.Helper()
		w.onDropItem(a.Session, criticalDropRequest(placeInv, 0))
		settleWrites(w)
		g := pendingCriticalDrop(t, w)
		settleCritical(t, w)
		if a.Char.Inv[0].Index != 0 {
			t.Fatal("the drop was not committed")
		}
		return g
	}
	expect("registration", "registration/ create a +1\nregistration/ gold a +1000\nregistration/ gold b +50")

	g := drop()
	expect("drop", "ground/drop ground_drop a -1 ground")
	clock.Advance(groundItemProtection + time.Second)
	b.show(g.ID)
	w.onGetItem(b.Session, criticalPickupRequest(g.ID, 0))
	settleWrites(w)
	settleCritical(t, w)
	if b.Char.Inv[0].UID != uid {
		t.Fatal("the pickup was not committed")
	}
	expect("pickup", "ground/pickup ground_pickup b +1 ground")

	a.Trade = &TradeState{id: 9, OpponentID: b.ID, CarryPos: emptyTradePositions()}
	b.Trade = &TradeState{id: 9, OpponentID: a.ID, CarryPos: emptyTradePositions()}
	if err := w.queueTrade(a, b, b.Char.Inv, a.Char.Inv, a.Char.Gold-300, b.Char.Gold+300); err != nil {
		t.Fatal(err)
	}
	settleCritical(t, w)
	expect("trade", "trade/player trade transfer_out b -1 a\ntrade/player trade transfer_in a +1 b\n"+
		"trade/player trade gold a -300 b\ntrade/player trade gold b +300 a")

	for range 2 {
		if err := w.queueAccountAutoSave(a, w.now()); err != nil {
			t.Fatal(err)
		}
		settleCritical(t, w)
	}
	expect("autosave", "")

	g = drop()
	expect("second drop", "ground/drop ground_drop a -1 ground")
	clock.Advance(g.Expire.Sub(w.now()) + time.Second)
	w.expireGroundItems(w.now())
	st.Flush()
	expect("expiry", "ground/ ground_expiry a +0")

	// Picked currency leaves the world and becomes gold.
	coin, err := materializeItem(model.Item{Index: 413})
	if err != nil {
		t.Fatal(err)
	}
	uid = coin.UID
	w.items[413] = model.ItemDef{Index: 413}
	g, _ = w.createGroundDropCellWithResult(b.X, b.Y, coin, false, "", ownerOf(b))
	configureCriticalGroundCurrency(w, g, 400)
	b.show(g.ID)
	w.onGetItem(b.Session, criticalPickupRequest(g.ID, 0))
	settleWrites(w)
	settleCritical(t, w)
	if b.Char.Gold != 750 {
		t.Fatalf("the currency was not credited: %d", b.Char.Gold)
	}
	expect("currency", "ground/pickup ground_pickup b +1 ground\nground/pickup destroy b -1\nground/pickup gold b +400")

	// A refused history rejects the save. The player keeps the live state, and
	// the next autosave stores it with its history.
	constraint := pgx.Identifier{"injected_" + suffix}.Sanitize()
	if _, err := db.Exec(ctx, `ALTER TABLE game_events ADD CONSTRAINT `+constraint+
		` CHECK (account_key <> '`+names[0]+`') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	repaired := false
	repair := func() {
		if _, err := db.Exec(ctx, `ALTER TABLE game_events DROP CONSTRAINT `+constraint); err != nil {
			t.Error(err)
		}
		repaired = true
	}
	defer func() {
		if !repaired {
			repair()
		}
	}()
	durable := func() uint32 {
		t.Helper()
		loaded, err := st.LoadAccount(a.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return loaded.Chars[0].Gold
	}
	stored := durable()
	a.Char.Gold += 5
	if err := w.queueAccountAutoSave(a, w.now()); err != nil {
		t.Fatal(err)
	}
	settleCritical(t, w)
	if durable() != stored || a.Char.Gold != stored+5 || a.autoSaveRejections != 1 || a.PersistencePoisoned {
		t.Fatalf("after the refusal: durable=%d live=%d rejections=%d poisoned=%t",
			durable(), a.Char.Gold, a.autoSaveRejections, a.PersistencePoisoned)
	}
	expect("refused history", "")
	repair()
	if err := w.queueAccountAutoSave(a, w.now()); err != nil {
		t.Fatal(err)
	}
	settleCritical(t, w)
	if durable() != stored+5 || a.autoSaveRejections != 0 {
		t.Fatal("the save did not recover")
	}
	expect("recovered autosave", "session/autosave gold a +5")

	// Nothing stayed on a live account: the context belongs to the worker copy.
	if a.Account.Economy != nil || b.Account.Economy != nil || len(w.criticalWrites.groundDrops) != 0 {
		t.Fatal("the context leaked into the World")
	}
}
