package webadmin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"wydgo/internal/control"
)

func TestHeadUsesGetRouteWithoutMutation(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability, PlayersCapability, control.BanCapability, control.NoticeCapability, control.ShutdownCapability,
		control.BossesCapability, control.ColosseumCapability, control.GlobalDropCapability,
		control.OXEventCapability, control.PersistenceRecoveryCapability, control.PvPDoorCapability,
		control.QuizCapability, control.NPCDefinitionCapability, control.PremiumCatalogCapability,
		control.DonateCreditCapability,
	}}
	ops := &testStaffOps{}
	h.cfg.Sanctions, h.cfg.Notices, h.cfg.Shutdown = ops, ops, ops
	h.cfg.Notes = &testNotes{}
	h.cfg.Bosses = &testBosses{}
	h.cfg.Colosseum = &testColosseum{}
	h.cfg.GlobalDrop = &testGlobalDrop{}
	h.cfg.OXEvent = &testOXEvent{}
	h.cfg.PersistenceRecovery = &testPersistenceRecovery{}
	h.cfg.PvPDoor = &testPvPDoor{}
	h.cfg.Quiz = &testQuiz{}
	h.cfg.NPCDefinitions = &npcHTTPTestSource{}
	h.cfg.Premium = &testPremium{}

	cookie, _, _ := loginTest(t, h)
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	for _, path := range []string{
		"/api/v1/staff/accounts",
		"/api/v1/staff/accounts/fixture/sanctions",
		"/api/v1/staff/accounts/fixture/notes",
		"/api/v1/staff/accounts/fixture/donate",
		"/api/v1/staff/notices",
		"/api/v1/staff/server/shutdown",
		"/api/v1/staff/bosses",
		"/api/v1/staff/events/colosseum",
		"/api/v1/staff/events/global-drop",
		"/api/v1/staff/events/ox",
		"/api/v1/staff/persistence/quarantine",
		"/api/v1/staff/world/pvp-door",
		"/api/v1/staff/events/quiz",
		"/api/v1/staff/npcs",
		"/api/v1/staff/premium-shop",
	} {
		t.Run(path, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodHead, server.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = h.host
			req.AddCookie(cookie)
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK || len(body) != 0 || resp.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("HEAD status=%d content-type=%q body=%q", resp.StatusCode, resp.Header.Get("Content-Type"), body)
			}
		})
	}

	if got := request(h, http.MethodHead, "/api/v1/staff/notices", "", nil, ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated HEAD status=%d", got.Code)
	}
	if got := request(h, http.MethodPost, "/api/v1/staff/notices", "{}", cookie, ""); got.Code != http.StatusForbidden {
		t.Fatalf("POST without CSRF status=%d", got.Code)
	}
	if got := request(h, http.MethodHead, "/api/v1/staff/notices/1/cancel", "", cookie, ""); got.Code != http.StatusMethodNotAllowed {
		t.Fatalf("HEAD on a write-only route status=%d", got.Code)
	}
}
