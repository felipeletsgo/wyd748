package webadmin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wydgo/internal/control"
)

func requestWithContentType(h http.Handler, method, path, body string, cookie *http.Cookie, csrf, contentType string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://admin.test"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "https://admin.test")
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-CSRF-Token", csrf)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestStaffGateReportsProviderFailureAfterSessionAuthorization(t *testing.T) {
	h, entries, _ := staffOpsHandler(t, control.BanCapability)
	cookie, _, _ := loginTest(t, h)
	calls := 0
	h.cfg.Staff = func() (map[string]Staff, error) {
		calls++
		if calls == 1 {
			return entries, nil
		}
		return nil, errors.New("staff file unavailable")
	}

	r := request(h, "GET", "/api/v1/staff/accounts/player/sanctions", "", cookie, "")
	if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "staff_unavailable") {
		t.Fatalf("staff provider failure: %d %s", r.Code, r.Body.String())
	}
	if calls != 2 {
		t.Fatalf("staff provider called %d times, want authorization and gate checks", calls)
	}
}

func TestStaffGateRejectsUnavailableServiceAndWrongContentType(t *testing.T) {
	t.Run("unavailable service", func(t *testing.T) {
		h, _, _ := staffOpsHandler(t, control.BanCapability)
		cookie, _, _ := loginTest(t, h)
		h.cfg.Sanctions = nil

		r := request(h, "GET", "/api/v1/staff/accounts/player/sanctions", "", cookie, "")
		if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "sanctions_unavailable") {
			t.Fatalf("unavailable sanctions: %d %s", r.Code, r.Body.String())
		}
	})

	t.Run("wrong content type", func(t *testing.T) {
		h, _, f := staffOpsHandler(t, control.BanCapability)
		cookie, session, _ := loginTest(t, h)
		cmd := control.SanctionCommand{Version: 1, RequestID: "request-000000003", Account: "player",
			Kind: control.SanctionBan, Reason: "repeated abuse"}
		r := requestWithContentType(h, "POST", "/api/v1/staff/accounts/player/sanctions",
			jsonBody(cmd), cookie, session.CSRF, "text/plain")
		if r.Code != http.StatusUnsupportedMediaType || !strings.Contains(r.Body.String(), "invalid_content_type") {
			t.Fatalf("wrong content type: %d %s", r.Code, r.Body.String())
		}
		if len(f.sanctions) != 0 {
			t.Fatal("wrong content type reached the sanctions backend")
		}
	})
}

func TestStaffGateRateLimitsAccountSanctionReads(t *testing.T) {
	h, _, _ := staffOpsHandler(t, control.BanCapability)
	cookie, _, _ := loginTest(t, h)
	path := "/api/v1/staff/accounts/player/sanctions"
	for i := 0; i < 60; i++ {
		if r := request(h, "GET", path, "", cookie, ""); r.Code != http.StatusOK {
			t.Fatalf("request %d before quota limit: %d %s", i+1, r.Code, r.Body.String())
		}
	}
	r := request(h, "GET", path, "", cookie, "")
	if r.Code != http.StatusTooManyRequests || !strings.Contains(r.Body.String(), "rate_limited") {
		t.Fatalf("request above quota: %d %s", r.Code, r.Body.String())
	}
}

func TestRevokeSanctionChecksSelectedKindAndCommandAccount(t *testing.T) {
	h, _, f := staffOpsHandler(t, control.BanCapability)
	cookie, session, _ := loginTest(t, h)
	path := "/api/v1/staff/accounts/player/sanctions/7/revoke"

	mute := control.SanctionRevokeCommand{Version: 1, Account: "player", Kind: control.SanctionMute, Reason: "appeal accepted"}
	if r := request(h, "POST", path, jsonBody(mute), cookie, session.CSRF); r.Code != http.StatusForbidden || len(f.revoked) != 0 {
		t.Fatalf("ban capability revoked a mute: %d %s", r.Code, r.Body.String())
	}

	wrongAccount := control.SanctionRevokeCommand{Version: 1, Account: "other", Kind: control.SanctionBan, Reason: "appeal accepted"}
	if r := request(h, "POST", path, jsonBody(wrongAccount), cookie, session.CSRF); r.Code != http.StatusBadRequest || len(f.revoked) != 0 {
		t.Fatalf("mismatched account command accepted: %d %s", r.Code, r.Body.String())
	}

	invalid := control.SanctionRevokeCommand{Version: 0, Account: "player", Kind: control.SanctionBan, Reason: "appeal accepted"}
	if r := request(h, "POST", path, jsonBody(invalid), cookie, session.CSRF); r.Code != http.StatusBadRequest || len(f.revoked) != 0 {
		t.Fatalf("invalid revoke command accepted: %d %s", r.Code, r.Body.String())
	}
}
