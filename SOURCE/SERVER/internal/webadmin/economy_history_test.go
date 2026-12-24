package webadmin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
)

type testEconomyHistory struct {
	query  control.EconomyQuery
	totals control.EconomyTotalsQuery
	err    error
}

func (s *testEconomyHistory) ListEconomyTotals(_ context.Context, q control.EconomyTotalsQuery) (control.EconomyTotalsPage, error) {
	s.totals = q
	return control.EconomyTotalsPage{Version: 1, CutPaused: true, NextOffset: 70,
		Entries: []control.EconomyTotal{{Day: "2026-12-20", ItemID: 801, Events: 3, Delta: -4}, {Day: "2026-12-20", Kind: "gold"}}}, s.err
}

func (s *testEconomyHistory) ListEconomyEvents(_ context.Context, q control.EconomyQuery) (control.EconomyPage, error) {
	s.query = q
	return control.EconomyPage{Version: 1, Entries: []control.EconomyEvent{{ID: 7, ItemID: 801}, {ID: 6, Kind: "gold"}}}, s.err
}

func TestEconomyHistorySearch(t *testing.T) {
	const path, item = "/api/v1/staff/economy/events", "0123456789abcdef0123456789abcdef"
	h, entries, _, _ := newTestHandler(t)
	history := &testEconomyHistory{}
	h.cfg.EconomyHistory = history
	h.cfg.ItemName = func(uint16) string { return "Sword_of_Test" }
	if r := request(h, "GET", path+"?item="+item, "", nil, ""); r.Code != 401 {
		t.Fatal("anonymous search", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.AuditReadCapability}}
	cookie, _, _ := loginTest(t, h)
	if r := request(h, "GET", path+"?item="+item, "", cookie, ""); r.Code != 403 {
		t.Fatal("search without capability", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.EconomyReadCapability}}
	cookie, _, _ = loginTest(t, h)
	for _, bad := range []string{"", "?item=abc", "?item=" + item[1:] + "g", "?account=bad%20name", "?account=player&limit=0",
		"?account=player&limit=101", "?account=player&limit=x", "?account=player&before=-1", "?account=player&from=yesterday",
		"?item=" + item + "&acount=player", "?account=player&account=other",
		"?from=2026-12-22T00:00:00Z", "?from=2026-12-20T00:00:00Z&to=2026-12-22T00:00:00Z",
		"?account=player&from=2026-12-22T00:00:00Z&to=2026-12-21T00:00:00Z"} {
		if r := request(h, "GET", path+bad, "", cookie, ""); r.Code != 400 {
			t.Fatal("invalid search accepted", bad, r.Code)
		}
	}
	r := request(h, "GET", path+"?item="+item+"&account=Player&from=2026-12-21T00:00:00Z&to=2026-12-22T00:00:00Z&before=90&limit=20", "", cookie, "")
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	if history.query != (control.EconomyQuery{ItemUID: item, Account: "player", From: from, To: from.Add(24 * time.Hour), Before: 90, Limit: 20}) {
		t.Fatal(r.Code, history.query)
	}
	var page control.EconomyPage
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &page) != nil || page.Entries[0].ItemName != "Sword of Test" || page.Entries[1].ItemName != "" {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := request(h, "GET", path+"?from=2026-12-21T00:00:00Z&to=2026-12-22T00:00:00Z", "", cookie, ""); r.Code != 200 {
		t.Fatal("one day refused", r.Code)
	}
	history.err = errors.New("database secret")
	if r := request(h, "GET", path+"?account=player", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), `"economy_unavailable"`) || strings.Contains(r.Body.String(), "secret") {
		t.Fatal(r.Code, r.Body.String())
	}
}

func TestEconomyTotalsSearch(t *testing.T) {
	const path = "/api/v1/staff/economy/totals"
	h, entries, _, _ := newTestHandler(t)
	history := &testEconomyHistory{}
	h.cfg.EconomyHistory = history
	h.cfg.ItemName = func(uint16) string { return "Sword_of_Test" }
	if r := request(h, "GET", path+"?account=player", "", nil, ""); r.Code != 401 {
		t.Fatal("anonymous search", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.AuditReadCapability}}
	cookie, _, _ := loginTest(t, h)
	if r := request(h, "GET", path+"?account=player", "", cookie, ""); r.Code != 403 {
		t.Fatal("search without capability", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.EconomyReadCapability}}
	cookie, _, _ = loginTest(t, h)
	for _, bad := range []string{"", "?account=bad%20name", "?account=player&limit=0", "?account=player&limit=101", "?account=player&offset=-1",
		"?account=player&offset=x", "?account=player&account=other", "?account=player&item=801"} {
		if r := request(h, "GET", path+bad, "", cookie, ""); r.Code != 400 {
			t.Fatal("invalid search accepted", bad, r.Code)
		}
	}
	r := request(h, "GET", path+"?account=Player&offset=50&limit=20", "", cookie, "")
	var page control.EconomyTotalsPage
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &page) != nil || history.totals != (control.EconomyTotalsQuery{Account: "player", Offset: 50, Limit: 20}) ||
		page.Entries[0].ItemName != "Sword of Test" || page.Entries[1].ItemName != "" || !page.CutPaused || page.NextOffset != 70 {
		t.Fatal(r.Code, r.Body.String(), history.totals)
	}
	history.err = errors.New("database secret")
	if r := request(h, "GET", path+"?account=player", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), `"economy_unavailable"`) || strings.Contains(r.Body.String(), "secret") {
		t.Fatal(r.Code, r.Body.String())
	}
}
