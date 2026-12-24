package webadmin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
)

type testPasswordLinks struct {
	account string
	hash    []byte
	entry   control.AuditEntry
	calls   int
	err     error
}

func (s *testPasswordLinks) CreatePasswordLink(_ context.Context, account string, hash []byte, entry control.AuditEntry) (time.Time, error) {
	s.account, s.hash, s.entry = account, hash, entry
	s.calls++
	return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC), s.err
}

func TestPasswordLinkForPlayer(t *testing.T) {
	const path = "/api/v1/staff/accounts/Player/password-link"
	h, entries, _, _ := newTestHandler(t)
	links := &testPasswordLinks{}
	h.cfg.PasswordLinks = links
	var log bytes.Buffer
	h.cfg.Audit = slog.New(slog.NewTextHandler(&log, nil))
	body := fmt.Sprintf(`{"version":1,"language":"pt","adminPin":%q}`, h.cfg.AdminAccessPIN)

	if r := request(h, "POST", path, body, nil, ""); r.Code != 401 {
		t.Fatal("anonymous request", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.BanCapability, control.DonateCreditCapability}}
	cookie, s, _ := loginTest(t, h)
	if r := request(h, "POST", path, body, cookie, s.CSRF); r.Code != 403 {
		t.Fatal("request without the capability", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.PasswordLinkCapability}}
	entries["otherstaff"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, s, _ = loginTest(t, h)
	for _, test := range []struct {
		name, path, body, csrf string
		code                   int
	}{
		{"no CSRF token", path, body, "", 403},
		{"wrong PIN", path, `{"version":1,"language":"pt","adminPin":"000000"}`, s.CSRF, 401},
		{"no PIN", path, `{"version":1,"language":"pt"}`, s.CSRF, 401},
		{"unsupported language", path, strings.Replace(body, "pt", "xx", 1), s.CSRF, 400},
		{"password in the request", path, `{"version":1,"adminPin":"1","password":"x"}`, s.CSRF, 400},
		{"own account", strings.Replace(path, "Player", "Operator", 1), body, s.CSRF, 403},
		{"other staff account", strings.Replace(path, "Player", "OtherStaff", 1), body, s.CSRF, 403},
	} {
		h.rates = map[string]rate{}
		if r := request(h, "POST", test.path, test.body, cookie, test.csrf); r.Code != test.code {
			t.Errorf("%s: %d %s", test.name, r.Code, r.Body)
		}
	}
	if links.calls != 0 {
		t.Fatal("a refused request created a link")
	}

	h.rates = map[string]rate{}
	r := request(h, "POST", path, body, cookie, s.CSRF)
	var link control.PasswordLink
	if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &link) != nil || link.Account != "player" || links.account != "player" {
		t.Fatal(r.Code, r.Body.String())
	}
	secret, found := strings.CutPrefix(link.URL, h.cfg.Origin+"/pt/new-password/#token=")
	raw, err := hex.DecodeString(secret)
	if sum := sha256.Sum256(raw); !found || err != nil || len(raw) != 32 || !bytes.Equal(sum[:], links.hash) {
		t.Fatalf("link %q", link.URL)
	}
	if links.entry.Actor != "operator" || links.entry.Action != "account.password_link" || links.entry.Details["target_account"] != "player" {
		t.Fatalf("audit %+v", links.entry)
	}
	if text := log.String(); strings.Contains(text, secret) || strings.Contains(text, h.cfg.AdminAccessPIN) || !strings.Contains(text, "target_account=player") {
		t.Fatal("log", text)
	}
	links.err = errors.New("database secret")
	if r := request(h, "POST", path, body, cookie, s.CSRF); r.Code != 503 || strings.Contains(r.Body.String(), "secret") {
		t.Fatal(r.Code, r.Body.String())
	}
	limited := 0
	for range 6 {
		if request(h, "POST", path, body, cookie, s.CSRF).Code == 429 {
			limited++
		}
	}
	if limited != 3 {
		t.Fatal("requests refused by the limit:", limited)
	}
}
