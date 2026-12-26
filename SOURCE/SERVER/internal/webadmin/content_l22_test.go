package webadmin

import (
	"encoding/json"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/staffcontent"
)

func TestL22ContentHTTP(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, _, _ := loginTest(t, h)
	c := model.Catalog{Items: map[uint16]model.ItemDef{}}
	for i := uint16(1); i <= 101; i++ {
		c.Items[i] = model.ItemDef{Index: i, Name: "Test_Ticket"}
	}
	build := func() {
		h.cfg.Content = staffcontent.Build(nil, nil, c, model.QuestFile{}, model.QuestZoneFile{}, [model.MaxCarry]int{}, 100, nil, time.Unix(99, 0))
	}
	build()
	fetch := func(query string, want int) (int, string) {
		r := request(h, "GET", "/api/v1/staff/content/search?q="+query, "", cookie, "")
		if r.Code != want {
			t.Fatalf("%d %s", r.Code, r.Body.String())
		}
		var page struct {
			Hits       []staffcontent.SearchHit
			NextCursor string
		}
		if err := json.Unmarshal(r.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return len(page.Hits), page.NextCursor
	}
	count, first := fetch("test_ticket", 200)
	if count != 50 || first == "" {
		t.Fatal(count)
	}
	count, second := fetch("TEST++ticket&cursor="+first, 200)
	if count != 50 || second == "" {
		t.Fatal(count)
	}
	if count, last := fetch("test_ticket&cursor="+second, 200); count != 1 || last != "" {
		t.Fatal(count, last)
	}
	fetch("ticket&cursor="+first, 400)
	fetch("test_ticket&cursor="+first+"x", 400)
	build()
	fetch("test_ticket&cursor="+first, 400)
}
