package webadmin

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestPremiumRoutesCoverAuthorizationAndTransportFailures(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability, PlayersCapability, control.PremiumCatalogCapability, control.DonateCreditCapability,
	}}
	premium := &testPremium{}
	h.cfg.Premium = premium
	cookie, session, _ := loginTest(t, h)
	catalogPath := "/api/v1/staff/premium-shop"
	donatePath := "/api/v1/staff/accounts/player/donate"

	if response := request(h, "GET", catalogPath, "", nil, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous premium request: %d %s", response.Code, response.Body.String())
	}

	calls := 0
	h.cfg.Staff = func() (map[string]Staff, error) {
		calls++
		if calls == 2 {
			return nil, errors.New("staff reload failed")
		}
		return entries, nil
	}
	if response := request(h, "GET", catalogPath, "", cookie, ""); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "staff_unavailable") {
		t.Fatalf("premium staff reload: %d %s", response.Code, response.Body.String())
	}
	h.cfg.Staff = func() (map[string]Staff, error) { return entries, nil }

	h.mu.Lock()
	h.rates["premium:operator"] = rate{count: 30, until: h.now().Add(time.Minute)}
	h.mu.Unlock()
	if response := request(h, "GET", catalogPath, "", cookie, ""); response.Code != http.StatusTooManyRequests {
		t.Fatalf("premium rate limit: %d %s", response.Code, response.Body.String())
	}
	h.mu.Lock()
	delete(h.rates, "premium:operator")
	h.mu.Unlock()

	premium.catalogErr = errors.New("catalog transport failed")
	if response := request(h, "GET", catalogPath, "", cookie, ""); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
		t.Fatalf("catalog read error: %d %s", response.Code, response.Body.String())
	}
	premium.catalogErr = nil

	if response := requestContentType(h, "PUT", catalogPath, catalogBody(), "text/plain", cookie, session.CSRF); response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("catalog content type: %d %s", response.Code, response.Body.String())
	}

	calls = 0
	sessionKey := sha256.Sum256([]byte(cookie.Value))
	h.cfg.Staff = func() (map[string]Staff, error) {
		calls++
		if calls == 2 {
			h.mu.Lock()
			current := h.sessions[sessionKey]
			current.Actor = "other-operator"
			h.sessions[sessionKey] = current
			h.mu.Unlock()
		}
		return entries, nil
	}
	if response := request(h, "PUT", catalogPath, catalogBody(), cookie, session.CSRF); response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "staff_revoked") {
		t.Fatalf("catalog session changed: %d %s", response.Code, response.Body.String())
	}
	h.cfg.Staff = func() (map[string]Staff, error) { return entries, nil }
	cookie, session, _ = loginTest(t, h)

	premium.saveErr = errors.New("catalog save transport failed")
	if response := request(h, "PUT", catalogPath, catalogBody(), cookie, session.CSRF); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
		t.Fatalf("catalog save error: %d %s", response.Code, response.Body.String())
	}
	premium.saveErr = nil

	if response := request(h, "GET", "/api/v1/staff/accounts/invalid_name/donate", "", cookie, ""); response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "invalid_account") {
		t.Fatalf("invalid donation account: %d %s", response.Code, response.Body.String())
	}
	premium.donateReadErr = errors.New("donate read transport failed")
	if response := request(h, "GET", donatePath, "", cookie, ""); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
		t.Fatalf("donate account read error: %d %s", response.Code, response.Body.String())
	}
	premium.donateReadErr = nil
	premium.creditErr = errors.New("credit transport failed")
	if response := request(h, "POST", donatePath, creditBody("player"), cookie, session.CSRF); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
		t.Fatalf("donate credit error: %d %s", response.Code, response.Body.String())
	}
}
