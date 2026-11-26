package webadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"wydgo/internal/control"
)

type npcHTTPFailureSource struct{ err error }

func (s npcHTTPFailureSource) NPCDefinitions(context.Context, uint8) (control.NPCDefinitionCatalogView, error) {
	return control.NPCDefinitionCatalogView{}, s.err
}

func (s npcHTTPFailureSource) SaveNPCDefinition(_ context.Context, _ string, _ control.NPCDefinitionCommand, authorize func() bool) (control.NPCDefinitionResult, error) {
	if !authorize() {
		return control.NPCDefinitionResult{Code: "capability_required"}, nil
	}
	return control.NPCDefinitionResult{}, s.err
}

func npcDefinitionStaffHandler(t *testing.T, source control.NPCDefinitionSource) (*Handler, *http.Cookie, testSession) {
	t.Helper()
	h, entries, _, _ := newTestHandler(t)
	h.cfg.NPCDefinitions = source
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.NPCDefinitionCapability}}
	cookie, session, _ := loginTest(t, h)
	t.Cleanup(h.Close)
	return h, cookie, session
}

func validNPCDefinitionBody(t *testing.T) string {
	t.Helper()
	body, err := json.Marshal(control.NPCDefinitionCommand{Version: 1, Channel: 1, ExpectedVersion: 1,
		Name: "Aki", Reason: "Audit edit", Definition: json.RawMessage(`{"name":"Aki"}`)})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestNPCDefinitionRoutesReportBackendFailures(t *testing.T) {
	for _, tc := range []struct {
		name       string
		method     string
		path       string
		err        error
		wantStatus int
		wantError  string
	}{
		{name: "busy catalog read", method: "GET", path: "/api/v1/staff/npcs", err: control.ErrBusy, wantStatus: http.StatusTooManyRequests, wantError: "control_busy"},
		{name: "failed catalog read", method: "GET", path: "/api/v1/staff/npcs", err: errors.New("database unavailable"), wantStatus: http.StatusServiceUnavailable, wantError: "server_unavailable"},
		{name: "busy save", method: "PUT", path: "/api/v1/staff/npcs/Aki", err: control.ErrBusy, wantStatus: http.StatusTooManyRequests, wantError: "control_busy"},
		{name: "unknown save outcome", method: "PUT", path: "/api/v1/staff/npcs/Aki", err: errors.New("database unavailable"), wantStatus: http.StatusServiceUnavailable, wantError: "server_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, cookie, session := npcDefinitionStaffHandler(t, npcHTTPFailureSource{err: tc.err})
			body := ""
			csrf := ""
			if tc.method != http.MethodGet {
				body, csrf = validNPCDefinitionBody(t), session.CSRF
			}
			r := request(h, tc.method, tc.path, body, cookie, csrf)
			if r.Code != tc.wantStatus || !strings.Contains(r.Body.String(), tc.wantError) {
				t.Fatalf("response = %d %s, want %d %q", r.Code, r.Body.String(), tc.wantStatus, tc.wantError)
			}
		})
	}
}

func TestNPCDefinitionStaffGateRejectsInvalidMediaTypeAndMissingService(t *testing.T) {
	t.Run("invalid media type", func(t *testing.T) {
		h, cookie, session := npcDefinitionStaffHandler(t, &npcHTTPTestSource{})
		r := requestWithContentType(h, http.MethodPut, "/api/v1/staff/npcs/Aki", validNPCDefinitionBody(t), cookie, session.CSRF, "text/plain")
		if r.Code != http.StatusUnsupportedMediaType || !strings.Contains(r.Body.String(), "invalid_content_type") {
			t.Fatalf("response = %d %s", r.Code, r.Body.String())
		}
	})

	t.Run("missing service", func(t *testing.T) {
		h, cookie, _ := npcDefinitionStaffHandler(t, &npcHTTPTestSource{})
		h.cfg.NPCDefinitions = nil
		r := request(h, http.MethodGet, "/api/v1/staff/npcs", "", cookie, "")
		if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "npc_unavailable") {
			t.Fatalf("response = %d %s", r.Code, r.Body.String())
		}
	})
}

func TestNPCDefinitionReadRejectsNonNumericChannel(t *testing.T) {
	h, cookie, _ := npcDefinitionStaffHandler(t, &npcHTTPTestSource{})
	r := request(h, http.MethodGet, "/api/v1/staff/npcs?channel=not-a-number", "", cookie, "")
	if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "invalid_channel") {
		t.Fatalf("response = %d %s", r.Code, r.Body.String())
	}
}

func TestNPCDefinitionStaffGateEnforcesItsReadQuota(t *testing.T) {
	h, cookie, _ := npcDefinitionStaffHandler(t, &npcHTTPTestSource{})
	for i := 0; i < 30; i++ {
		if r := request(h, http.MethodGet, "/api/v1/staff/npcs", "", cookie, ""); r.Code != http.StatusOK {
			t.Fatalf("request %d before limit: %d %s", i+1, r.Code, r.Body.String())
		}
	}
	r := request(h, http.MethodGet, "/api/v1/staff/npcs", "", cookie, "")
	if r.Code != http.StatusTooManyRequests || !strings.Contains(r.Body.String(), "rate_limited") {
		t.Fatalf("request above limit: %d %s", r.Code, r.Body.String())
	}
}
