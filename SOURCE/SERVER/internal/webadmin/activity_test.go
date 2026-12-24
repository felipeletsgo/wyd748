package webadmin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"wydgo/internal/control"
)

type testActivity struct {
	account string
	err     error
}

func (s *testActivity) Activity(_ context.Context, account string) (control.ActivityView, error) {
	s.account = account
	return control.ActivityView{Version: 1, Players: []control.ActivityPlayer{{Name: "Bot", Score: 70}}}, s.err
}

func (s *testActivity) ReadActivityRelations(_ context.Context, account string) (control.ActivityRelations, error) {
	s.account = account
	return control.ActivityRelations{Version: 1, Account: account, SameNetwork: []string{"mule"}, RecentNetwork: []control.ActivityNeighbor{}, Partners: []control.ActivityPartner{}}, s.err
}

func TestActivityRoutes(t *testing.T) {
	const path = "/api/v1/staff/activity"
	h, entries, _, _ := newTestHandler(t)
	source := &testActivity{}
	routes := []string{path, path + "/Player/relations"}
	for _, route := range routes {
		if r := request(h, "GET", route, "", nil, ""); r.Code != 401 {
			t.Fatal("anonymous read", route, r.Code)
		}
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.EconomyReadCapability, control.AccountIPCapability}}
	cookie, _, _ := loginTest(t, h)
	for _, route := range routes {
		if r := request(h, "GET", route, "", cookie, ""); r.Code != 403 {
			t.Fatal("read without the capability", route, r.Code)
		}
	}
	entries["operator"] = Staff{Capabilities: []string{control.ActivityReadCapability}}
	cookie, _, _ = loginTest(t, h)
	for _, route := range routes {
		if r := request(h, "GET", route, "", cookie, ""); r.Code != 503 {
			t.Fatal("read without a source", route, r.Code)
		}
	}
	h.cfg.Activity, h.cfg.ActivityRelations = source, source
	for _, route := range []string{path + "?account=bad%20name", path + "/bad%20name/relations"} {
		if r := request(h, "GET", route, "", cookie, ""); r.Code != 400 {
			t.Fatal("invalid account accepted", route, r.Code)
		}
	}
	r := request(h, "GET", path+"?account=Player", "", cookie, "")
	var view control.ActivityView
	if r.Code != 200 || source.account != "player" || json.Unmarshal(r.Body.Bytes(), &view) != nil || view.Players[0].Score != 70 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := request(h, "GET", path+"/Player/relations", "", cookie, ""); r.Code != 200 || source.account != "player" || !strings.Contains(r.Body.String(), "mule") {
		t.Fatal(r.Code, r.Body.String())
	}
	source.err = control.ErrBusy
	if r := request(h, "GET", path, "", cookie, ""); r.Code != 429 {
		t.Fatal("busy World", r.Code)
	}
	source.err = errors.New("database secret")
	for _, route := range routes {
		if r := request(h, "GET", route, "", cookie, ""); r.Code != 503 || strings.Contains(r.Body.String(), "secret") {
			t.Fatal(r.Code, r.Body.String())
		}
	}
}
