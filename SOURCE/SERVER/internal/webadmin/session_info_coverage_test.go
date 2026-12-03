package webadmin

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestStaffSessionUsesNormalizedPeerWithoutRefreshingOnMismatch(t *testing.T) {
	now := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	staff := Staff{Capabilities: []string{StatusCapability}}
	h := &Handler{
		cfg: Config{Staff: func() (map[string]Staff, error) { return map[string]Staff{"operator": staff}, nil }},
		now: func() time.Time { return now }, cookie: "session",
		trustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("198.51.100.6/32")},
		sessions:       make(map[[32]byte]session),
	}
	initial := &http.Request{RemoteAddr: "192.0.2.2:1024"}
	signedIn := httptest.NewRecorder()
	if !h.issue(signedIn, initial, [32]byte{}, session{Actor: "operator", StaffFingerprint: staff.fingerprint()}) {
		t.Fatal("staff session was not issued")
	}
	cookie := signedIn.Result().Cookies()[0]
	key := sha256.Sum256([]byte(cookie.Value))
	check := func(remote, forwarded string) (bool, int) {
		req := httptest.NewRequest(http.MethodGet, "https://admin.test", nil)
		req.RemoteAddr = remote
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		_, ok := h.authorized(w, req)
		return ok, w.Code
	}
	if ok, status := check("[::ffff:192.0.2.2]:2048", ""); !ok {
		t.Fatalf("reconnect from the same address failed: %d", status)
	}
	if ok, status := check("127.0.0.1:1234", "192.0.2.2, 198.51.100.6"); !ok {
		t.Fatalf("normalized address through trusted proxies failed: %d", status)
	}
	lastSeen := h.sessions[key].LastSeen
	now = now.Add(time.Minute)
	if ok, status := check("192.0.2.3:2048", ""); ok || status != http.StatusForbidden {
		t.Errorf("a different peer must be refused: authorized=%v status=%d", ok, status)
	}
	if h.sessions[key].LastSeen != lastSeen {
		t.Error("a different peer refreshed the original session")
	}
	if ok, status := check("192.0.2.2:2049", ""); !ok {
		t.Fatalf("the original peer could not reconnect: %d", status)
	}

	admitted := h.sessions[key]
	queued := h.recheck(key, admitted, "192.0.2.2", StatusCapability)
	if !queued() || h.recheck(key, admitted, "192.0.2.3", StatusCapability)() {
		t.Fatal("execution did not enforce the admitted peer")
	}
	staff = Staff{Capabilities: []string{PlayersCapability}}
	if queued() {
		t.Fatal("execution accepted a changed permission")
	}
	staff = Staff{Capabilities: []string{StatusCapability}}
	now = admitted.LastSeen.Add(15 * time.Minute)
	if queued() {
		t.Fatal("execution accepted an idle session at expiry")
	}
}

func TestSessionInfoReturnsAndRevokesStaffSession(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	cookie, _, _ := loginTest(t, h)

	w := request(h, "GET", "/api/v1/auth/session", "", cookie, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"authenticated":true`) || !strings.Contains(w.Body.String(), `"account":"operator"`) {
		t.Fatalf("authenticated session info: %d %s", w.Code, w.Body.String())
	}

	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	w = request(h, "GET", "/api/v1/auth/session", "", cookie, "")
	if w.Code != 403 || !strings.Contains(w.Body.String(), "staff_revoked") {
		t.Fatalf("revoked session info: %d %s", w.Code, w.Body.String())
	}
	key := sha256.Sum256([]byte(cookie.Value))
	h.mu.Lock()
	_, retained := h.sessions[key]
	h.mu.Unlock()
	if retained {
		t.Fatal("revoked staff session remained active")
	}
}

func TestSessionInfoEnforcesRateLimitAndPreservesAuthenticatedCapacity(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	for i := 0; i < 60; i++ {
		w := request(h, "GET", "/api/v1/auth/session", "", nil, "")
		if w.Code != 200 {
			t.Fatalf("session request %d: %d %s", i+1, w.Code, w.Body.String())
		}
	}
	w := request(h, "GET", "/api/v1/auth/session", "", nil, "")
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" || !strings.Contains(w.Body.String(), "rate_limited") {
		t.Fatalf("session rate limit: %d %s retry=%q", w.Code, w.Body.String(), w.Header().Get("Retry-After"))
	}

	h, _, _, _ = newTestHandler(t)
	now := time.Now().UTC()
	h.mu.Lock()
	for i := 0; i < maxSessions; i++ {
		var key [32]byte
		key[0], key[1] = byte(i+1), byte((i+1)>>8)
		h.sessions[key] = session{Actor: "operator", LastSeen: now, Expires: now.Add(time.Hour)}
	}
	if len(h.sessions) != maxSessions {
		h.mu.Unlock()
		t.Fatalf("failed to fill session capacity: %d", len(h.sessions))
	}
	h.mu.Unlock()
	w = request(h, "GET", "/api/v1/auth/session", "", nil, "")
	if w.Code != 503 || !strings.Contains(w.Body.String(), "session_capacity") {
		t.Fatalf("full authenticated capacity: %d %s", w.Code, w.Body.String())
	}
	h.mu.Lock()
	count := len(h.sessions)
	h.mu.Unlock()
	if count != maxSessions {
		t.Fatalf("session admission evicted an authenticated session: count=%d", count)
	}
}

func TestRemoteIPParsesAddressAndAddressPortForms(t *testing.T) {
	for _, tc := range []struct {
		remote string
		want   string
		ok     bool
	}{
		{remote: "127.0.0.1:1234", want: "127.0.0.1", ok: true},
		{remote: "::1", want: "::1", ok: true},
		{remote: "[::ffff:192.0.2.7]:80", want: "192.0.2.7", ok: true},
		{remote: "invalid", ok: false},
	} {
		got, ok := remoteIP(&http.Request{RemoteAddr: tc.remote})
		if ok != tc.ok || (ok && got != netip.MustParseAddr(tc.want)) {
			t.Errorf("remoteIP(%q)=(%v,%v), want (%q,%v)", tc.remote, got, ok, tc.want, tc.ok)
		}
	}
}
