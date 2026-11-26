package webadmin

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	time "time"

	"wydgo/internal/control"
)

type staffRouteCoverageCase struct {
	name, path, capability, rateKey string
	body                            string
	setSource                       func(*Handler, error, error)
}

func TestStaffEventRoutesCoverFailureAndSessionEdges(t *testing.T) {
	routes := []staffRouteCoverageCase{
		{
			name: "bosses", path: "/api/v1/staff/bosses", capability: control.BossesCapability, rateKey: "bosses:",
			body: encodeStaffRouteCommand(control.BossesCommand{Version: 1, OperationID: "operation-0000001", Epoch: strings.Repeat("a", 32), Action: "summon", Reason: "coverage", BossID: "test-boss", ExpectedRevision: 2}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.Bosses = &testBosses{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "colosseum", path: "/api/v1/staff/events/colosseum", capability: control.ColosseumCapability, rateKey: "colosseum:",
			body: encodeStaffRouteCommand(control.ColosseumCommand{Version: 1, OperationID: "operation-0000001", Tier: "N", Epoch: strings.Repeat("a", 32), ExpectedRevision: 1, Reason: "coverage"}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.Colosseum = &testColosseum{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "global drop", path: "/api/v1/staff/events/global-drop", capability: control.GlobalDropCapability, rateKey: "global-drop:",
			body: encodeStaffRouteCommand(control.GlobalDropCommand{Version: 1, OperationID: "operation-0000001", Epoch: strings.Repeat("a", 32), Action: "start", Reason: "coverage", ItemID: 500, RatePercent: 50, MaxDrops: 10000}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.GlobalDrop = &testGlobalDrop{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "OX event", path: "/api/v1/staff/events/ox", capability: control.OXEventCapability, rateKey: "ox-event:",
			body: encodeStaffRouteCommand(control.OXEventCommand{Version: 1, OperationID: "operation-0000001", Action: "mode_on", Reason: "coverage"}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.OXEvent = &testOXEvent{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "persistence recovery", path: "/api/v1/staff/persistence/quarantine", capability: control.PersistenceRecoveryCapability, rateKey: "persistence-recovery:",
			body: encodeStaffRouteCommand(control.PersistenceRecheckCommand{Version: 1, OperationID: "operation-0000001", Reason: "coverage"}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.PersistenceRecovery = &testPersistenceRecovery{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "PVP door", path: "/api/v1/staff/world/pvp-door", capability: control.PvPDoorCapability, rateKey: "pvp-door:",
			body: encodeStaffRouteCommand(control.PvPDoorCommand{Version: 1, OperationID: "operation-0000001", Action: "lock", Reason: "coverage"}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.PvPDoor = &testPvPDoor{statusErr: statusErr, commandErr: commandErr}
			},
		},
		{
			name: "quiz", path: "/api/v1/staff/events/quiz", capability: control.QuizCapability, rateKey: "quiz:",
			body: encodeStaffRouteCommand(control.QuizCommand{Version: 1, OperationID: "operation-0000001", Epoch: strings.Repeat("a", 32), Action: "start", Reason: "coverage", ItemID: 500, RewardQuantity: 1, DurationSeconds: 60}),
			setSource: func(h *Handler, statusErr, commandErr error) {
				h.cfg.Quiz = &testQuiz{statusErr: statusErr, commandErr: commandErr}
			},
		},
	}

	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			t.Run("unauthenticated request", func(t *testing.T) {
				h, _, _, _ := staffRouteHandler(t, route, nil, nil)
				response := request(h, http.MethodGet, route.path, "", nil, "")
				if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "authentication_required") {
					t.Fatalf("unauthenticated request returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("staff source fails after initial authorization", func(t *testing.T) {
				h, entries, cookie, _ := staffRouteHandler(t, route, nil, nil)
				calls := 0
				h.cfg.Staff = func() (map[string]Staff, error) {
					calls++
					if calls == 2 {
						return nil, errors.New("staff source unavailable")
					}
					return entries, nil
				}
				response := request(h, http.MethodGet, route.path, "", cookie, "")
				if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "staff_unavailable") {
					t.Fatalf("staff source failure returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("status transport failure", func(t *testing.T) {
				h, _, cookie, _ := staffRouteHandler(t, route, errors.New("status unavailable"), nil)
				response := request(h, http.MethodGet, route.path, "", cookie, "")
				if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
					t.Fatalf("status failure returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("command outcome unknown", func(t *testing.T) {
				h, _, cookie, session := staffRouteHandler(t, route, nil, errors.New("command transport unavailable"))
				response := request(h, http.MethodPost, route.path, route.body, cookie, session.CSRF)
				if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "server_unavailable") {
					t.Fatalf("command failure returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("rate limit", func(t *testing.T) {
				h, _, cookie, _ := staffRouteHandler(t, route, nil, nil)
				h.rates[route.rateKey+"operator"] = rate{count: 30, until: h.now().Add(time.Minute)}
				response := request(h, http.MethodGet, route.path, "", cookie, "")
				if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), "rate_limited") {
					t.Fatalf("rate limit returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("content type required", func(t *testing.T) {
				h, _, cookie, session := staffRouteHandler(t, route, nil, nil)
				response := requestStaffRouteWithoutContentType(h, route.path, route.body, cookie, session.CSRF)
				if response.Code != http.StatusUnsupportedMediaType || !strings.Contains(response.Body.String(), "invalid_content_type") {
					t.Fatalf("missing content type returned %d %s", response.Code, response.Body.String())
				}
			})

			t.Run("session changed between authorization and CSRF check", func(t *testing.T) {
				h, entries, cookie, session := staffRouteHandler(t, route, nil, nil)
				calls := 0
				h.cfg.Staff = func() (map[string]Staff, error) {
					calls++
					if calls == 2 {
						h.mu.Lock()
						for key, current := range h.sessions {
							if current.Actor == "operator" {
								current.StaffFingerprint[0] ^= 1
								h.sessions[key] = current
							}
						}
						h.mu.Unlock()
					}
					return entries, nil
				}
				response := request(h, http.MethodPost, route.path, route.body, cookie, session.CSRF)
				if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "staff_revoked") {
					t.Fatalf("changed session returned %d %s", response.Code, response.Body.String())
				}
			})
		})
	}
}

func staffRouteHandler(t *testing.T, route staffRouteCoverageCase, statusErr, commandErr error) (*Handler, map[string]Staff, *http.Cookie, testSession) {
	t.Helper()
	h, entries, _, _ := newTestHandler(t)
	t.Cleanup(h.Close)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, route.capability}}
	route.setSource(h, statusErr, commandErr)
	cookie, current, _ := loginTest(t, h)
	return h, entries, cookie, current
}

func requestStaffRouteWithoutContentType(h *Handler, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "https://admin.test"+path, strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("Origin", "https://admin.test")
	request.Header.Set("X-CSRF-Token", csrf)
	request.AddCookie(cookie)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response
}

func encodeStaffRouteCommand(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
