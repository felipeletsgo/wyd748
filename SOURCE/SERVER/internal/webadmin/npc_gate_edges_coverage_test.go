package webadmin

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"

	"wydgo/internal/control"
)

func TestNPCDefinitionStaffReloadAndSessionMismatch(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	h.cfg.NPCDefinitions = &npcHTTPTestSource{}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.NPCDefinitionCapability}}
	cookie, session, _ := loginTest(t, h)

	calls := 0
	h.cfg.Staff = func() (map[string]Staff, error) {
		calls++
		if calls == 2 {
			return nil, errors.New("staff reload failed")
		}
		return entries, nil
	}
	if response := request(h, "GET", "/api/v1/staff/npcs", "", cookie, ""); response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "staff_unavailable") {
		t.Fatalf("NPC staff reload: %d %s", response.Code, response.Body.String())
	}
	h.cfg.Staff = func() (map[string]Staff, error) { return entries, nil }
	cookie, session, _ = loginTest(t, h)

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
	body := `{"version":1,"channel":1,"expectedVersion":1,"name":"Aki","reason":"audit edit","definition":{"name":"Aki"}}`
	response := request(h, "PUT", "/api/v1/staff/npcs/Aki", body, cookie, session.CSRF)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "staff_revoked") {
		t.Fatalf("NPC session changed during request: %d %s", response.Code, response.Body.String())
	}
}
