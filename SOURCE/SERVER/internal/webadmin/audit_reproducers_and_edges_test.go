package webadmin

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"wydgo/internal/control"
)

type failingListAuditStore struct {
	testAuditStore
	listErr error
}

func (s *failingListAuditStore) ListStaffAudit(context.Context, control.AuditQuery) (control.AuditPage, error) {
	return control.AuditPage{}, s.listErr
}

func TestStaffOpsAndAccountActionsRemainingEdgeBranches(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	ops := &testStaffOps{}
	h.cfg.Sanctions = ops
	h.cfg.Notices = ops
	h.cfg.Shutdown = ops
	h.cfg.AccountHistory = &testHistory{}
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability,
		control.AuditReadCapability,
		control.BanCapability,
		control.MuteCapability,
		control.NoticeCapability,
		control.ShutdownCapability,
	}}
	cookie, sess, _ := loginTest(t, h)

	if w := request(h, http.MethodGet, "/api/v1/staff/accounts/bad!acct/actions", "", cookie, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("accountActions invalid account status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodGet, "/api/v1/staff/accounts/bad!acct/sanctions", "", cookie, ""); w.Code != http.StatusBadRequest {
		t.Fatalf("sanctions invalid account status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/accounts/bad!acct/sanctions/7/revoke", `{}`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("revokeSanction invalid account status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/accounts/fixture/sanctions/7/revoke", `{`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("revokeSanction malformed JSON status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodGet, "/api/v1/staff/notices", "", cookie, ""); w.Code != http.StatusOK {
		t.Fatalf("notices GET status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/notices", `{`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("notices malformed JSON status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/notices/7/cancel", `{`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("cancelNotice malformed JSON status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/players/0123456789abcdef0123456789abcdef/message", `{`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("messagePlayer malformed JSON status=%d body=%s", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodPost, "/api/v1/staff/server/shutdown", `{`, cookie, sess.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("shutdown malformed JSON status=%d body=%s", w.Code, w.Body.String())
	}

	h.cfg.Sanctions = nil
	if w := request(h, http.MethodPost, "/api/v1/staff/accounts/fixture/sanctions/7/revoke", `{}`, cookie, sess.CSRF); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("revokeSanction nil source status=%d body=%s", w.Code, w.Body.String())
	}
	h.cfg.Notices = nil
	if w := request(h, http.MethodPost, "/api/v1/staff/players/0123456789abcdef0123456789abcdef/message", `{}`, cookie, sess.CSRF); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("messagePlayer nil source status=%d body=%s", w.Code, w.Body.String())
	}

	h.cfg.AuditStore = &failingListAuditStore{listErr: errors.New("audit query unavailable")}
	if w := request(h, http.MethodGet, "/api/v1/staff/audit", "", cookie, ""); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "audit_unavailable") {
		t.Fatalf("auditLog store failure status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestStaffGateDetectsMidFlightSessionFingerprintShift(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	h.cfg.Notices = &testStaffOps{}
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability,
		control.NoticeCapability,
	}}
	cookie, sess, _ := loginTest(t, h)
	key := sha256.Sum256([]byte(cookie.Value))
	baseStaff := h.cfg.Staff
	calls := 0
	h.cfg.Staff = func() (map[string]Staff, error) {
		m, err := baseStaff()
		calls++
		if calls == 2 {
			h.mu.Lock()
			cur := h.sessions[key]
			cur.StaffFingerprint[0] ^= 0xff
			h.sessions[key] = cur
			h.mu.Unlock()
		}
		return m, err
	}
	w := request(h, http.MethodPost, "/api/v1/staff/notices", `{}`, cookie, sess.CSRF)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "staff_revoked") {
		t.Fatalf("mid-flight fingerprint shift status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestTruncateAuditPreservesValidUTF8Boundary(t *testing.T) {
	input := strings.Repeat("a", maxAuditDetailBytes-1) + "é" + "tail"
	got := truncateAudit(input)
	if len(got) != maxAuditDetailBytes-1 || !utf8.ValidString(got) {
		t.Fatalf("truncateAudit len=%d valid=%v", len(got), utf8.ValidString(got))
	}
}

func TestAuditReproducerRecheckIgnoresRequestPeerShift(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	ops := &testStaffOps{}
	h.cfg.Sanctions = ops
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability,
		control.BanCapability,
	}}
	cookie, sess, _ := loginTest(t, h)

	body := `{"version":1,"requestId":"req-peer-shift-01","account":"fixture","kind":"ban","durationMinutes":30,"reason":"audit peer shift"}`
	req := httptest.NewRequest(http.MethodPost, "https://admin.test/api/v1/staff/accounts/fixture/sanctions", strings.NewReader(body))
	req.RemoteAddr = "203.0.113.99:54321"
	req.Header.Set("Origin", "https://admin.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", sess.CSRF)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden || len(ops.sanctions) != 0 {
		t.Fatalf("peer shift mutation status=%d sanctions=%d, want 403 and 0 sanctions", rec.Code, len(ops.sanctions))
	}
}

func TestAuditReproducerRateLimitUsesUnmaskedIPv6HostKeys(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	for i := 1; i <= 12; i++ {
		req := httptest.NewRequest(http.MethodGet, "https://admin.test/api/v1/auth/session", nil)
		req.RemoteAddr = "[2001:db8:abcd:1::1" + string("0123456789abcdef"[i]) + "]:4000"
		req.Header.Set("Origin", "https://admin.test")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
	}
	h.mu.Lock()
	rateKeys := len(h.rates)
	h.mu.Unlock()
	if rateKeys != 1 {
		t.Fatalf("same /64 IPv6 network created %d independent rate keys; want 1 /64 prefix key", rateKeys)
	}
}

func TestAuditReproducerReadOnlyGETForbiddenPollWritesPersistentStaffAudit(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	store := &testAuditStore{}
	h.cfg.AuditStore = store
	h.cfg.OXEvent = &testOXEvent{}
	h.startAuditWriter(auditPruneFirst)
	t.Cleanup(h.Close)

	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability,
	}}
	cookie, _, _ := loginTest(t, h)
	w := request(h, http.MethodGet, "/api/v1/staff/events/ox", "", cookie, "")
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 forbidden, got %d", w.Code)
	}
	h.Close()

	store.mu.Lock()
	getPolls := 0
	for _, entry := range store.entries {
		if entry.Method == http.MethodGet {
			getPolls++
		}
	}
	store.mu.Unlock()
	if getPolls > 0 {
		t.Fatalf("read-only GET capability poll persisted %d staff_audit rows; want 0", getPolls)
	}
}
