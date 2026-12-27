package store

import (
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

// Staff follow one item from its first owner to the last one.
func TestListEconomyEvents(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	item := owner.Chars[0].Inv[0]
	owner.Chars[0].Inv[0], peer.Chars[0].Inv[1] = model.Item{}, item
	economyContext(model.EconomyReasonTrade, "player trade", owner, peer)
	if err := st.SaveCriticalAccounts(owner, peer); err != nil {
		t.Fatal(err)
	}
	search := func(q control.EconomyQuery) control.EconomyPage {
		t.Helper()
		page, err := st.ListEconomyEvents(ctx, q)
		if err != nil || page.AsOf.IsZero() {
			t.Fatal(page, err)
		}
		return page
	}
	page := search(control.EconomyQuery{ItemUID: item.UID, Limit: 100})
	if len(page.Entries) != 3 || page.NextBefore != 0 {
		t.Fatalf("item history %+v", page)
	}
	in, out, created := page.Entries[0], page.Entries[1], page.Entries[2]
	if in.Kind != "transfer_in" || in.Account != "ecopeer" || in.Counterpart != out.Account || in.Reason != "trade" || in.Detail != "player trade" ||
		in.ItemUID != item.UID || in.ItemID != item.Index || len(in.Effects) != 6 || in.Effects[1] != int(item.Eff[1]) || in.Delta != -out.Delta ||
		out.Kind != "transfer_out" || in.OperationID != out.OperationID || created.Kind != "create" {
		t.Fatalf("item history %+v", page.Entries)
	}
	first := search(control.EconomyQuery{ItemUID: item.UID, Limit: 2})
	if len(first.Entries) != 2 || first.NextBefore != out.ID {
		t.Fatalf("first page %+v", first)
	}
	if rest := search(control.EconomyQuery{ItemUID: item.UID, Limit: 2, Before: first.NextBefore}); len(rest.Entries) != 1 || rest.Entries[0].ID != created.ID {
		t.Fatalf("second page %+v", rest)
	}
	for _, event := range search(control.EconomyQuery{Account: "ecopeer", Limit: 100}).Entries {
		if event.Account != "ecopeer" {
			t.Fatalf("other account %+v", event)
		}
	}
	now := time.Now()
	if page := search(control.EconomyQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: 100}); len(page.Entries) < 4 {
		t.Fatalf("time range %+v", page)
	}
	if page := search(control.EconomyQuery{ItemUID: item.UID, From: now.Add(time.Hour), Limit: 100}); len(page.Entries) != 0 {
		t.Fatalf("future range %+v", page)
	}
	for _, q := range []control.EconomyQuery{{Limit: 50}, {ItemUID: "x", Limit: 50}, {Account: "ecopeer"}, {From: now, To: now.Add(25 * time.Hour), Limit: 50}} {
		if _, err := st.ListEconomyEvents(ctx, q); err == nil {
			t.Fatalf("invalid query accepted: %+v", q)
		}
	}
}

// A split keeps the link between the old and the new stack.
func TestListEconomyEventsFollowsASplit(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	stack := owner.Chars[0].Inv[0]
	part := stack
	part.UID, _ = model.NewItemUID()
	stack.Eff[1], part.Eff[1] = stack.Eff[1]-1, 1
	owner.Chars[0].Inv[0], owner.Chars[0].Inv[5] = stack, part
	economyContext(model.EconomyReasonStack, "split", owner)
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	page, err := st.ListEconomyEvents(ctx, control.EconomyQuery{ItemUID: part.UID, Limit: 100})
	if err != nil || len(page.Entries) != 2 {
		t.Fatalf("split history %+v %v", page, err)
	}
	for _, event := range page.Entries {
		if event.ItemUID != stack.UID && event.RelatedUID != stack.UID {
			t.Fatalf("the source stack is not named: %+v", event)
		}
	}
}

// All events of one write have the same time. A range must keep each of them.
func TestListEconomyEventsKeepsEventsWithOneTime(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	item := owner.Chars[0].Inv[0]
	owner.Chars[0].Inv[0], peer.Chars[0].Inv[1] = model.Item{}, item
	economyContext(model.EconomyReasonTrade, "player trade", owner, peer)
	if err := st.SaveCriticalAccounts(owner, peer); err != nil {
		t.Fatal(err)
	}
	var total, tied int
	if err := st.pool.QueryRow(ctx, `SELECT count(*), count(*) - count(DISTINCT created_at) FROM game_events`).Scan(&total, &tied); err != nil || tied == 0 {
		t.Fatalf("the fixture needs events with one time: tied=%d err=%v", tied, err)
	}
	now := time.Now()
	page, err := st.ListEconomyEvents(ctx, control.EconomyQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour), Limit: 100})
	if err != nil || len(page.Entries) != total {
		t.Fatalf("the range has %d of %d events: %v", len(page.Entries), total, err)
	}
}
