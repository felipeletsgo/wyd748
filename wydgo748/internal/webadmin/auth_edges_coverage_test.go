package webadmin

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

type failedAuthStore struct{ err error }

func (s failedAuthStore) LoadAccount(string) (*model.Account, error) { return nil, s.err }

type failedRegistrationStore struct{ err error }

func (s failedRegistrationStore) AccountNameExists(string) (bool, error) { return false, nil }
func (s failedRegistrationStore) CreateAccount(*model.Account) error     { return s.err }

func requestContentType(h http.Handler, method, path, body, contentType string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://admin.test"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "https://admin.test")
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	r.Header.Set("X-CSRF-Token", csrf)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLoginRejectsInvalidCSRFContentTypeAndRateLimit(t *testing.T) {
	t.Run("missing csrf", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		w := request(h, "POST", "/api/v1/auth/login", `{"username":"operator","password":"TestPass10","adminPin":"001234"}`, nil, "")
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "invalid_csrf") {
			t.Fatalf("login without session: %d %s", w.Code, w.Body.String())
		}
	})

	t.Run("wrong content type", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		cookie, session := anonymousSession(t, h)
		w := requestContentType(h, "POST", "/api/v1/auth/login", `{}`, "text/plain", cookie, session.CSRF)
		if w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), "json_required") {
			t.Fatalf("login with wrong content type: %d %s", w.Code, w.Body.String())
		}
	})

	t.Run("rate limited", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		cookie, session := anonymousSession(t, h)
		h.mu.Lock()
		h.rates["login:ip:127.0.0.1"] = rate{count: 10, until: h.now().Add(time.Minute)}
		h.mu.Unlock()
		body := `{"username":"operator","password":"TestPass10","adminPin":"001234","turnstileToken":"test-token"}`
		w := request(h, "POST", "/api/v1/auth/login", body, cookie, session.CSRF)
		if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "60" || !strings.Contains(w.Body.String(), "rate_limited") {
			t.Fatalf("limited login: %d %s", w.Code, w.Body.String())
		}
	})
}

func TestLoginReportsHashStaffStoreAndSessionCapacityFailures(t *testing.T) {
	loginBody := `{"username":"operator","password":"TestPass10","adminPin":"001234","turnstileToken":"test-token"}`
	tests := []struct {
		name  string
		setup func(*testing.T, *Handler, *http.Cookie, testSession)
		want  int
		code  string
	}{
		{
			name: "hash slots full",
			setup: func(t *testing.T, h *Handler, _ *http.Cookie, _ testSession) {
				for i := 0; i < cap(h.hashSlots); i++ {
					h.hashSlots <- struct{}{}
				}
			},
			want: http.StatusServiceUnavailable, code: "auth_busy",
		},
		{
			name: "staff source unavailable",
			setup: func(t *testing.T, h *Handler, _ *http.Cookie, _ testSession) {
				h.cfg.Staff = func() (map[string]Staff, error) { return nil, errors.New("staff store unavailable") }
			},
			want: http.StatusServiceUnavailable, code: "staff_unavailable",
		},
		{
			name: "account store unavailable",
			setup: func(t *testing.T, h *Handler, _ *http.Cookie, _ testSession) {
				h.cfg.Accounts = failedAuthStore{err: errors.New("account store unavailable")}
			},
			want: http.StatusServiceUnavailable, code: "authentication_unavailable",
		},
		{
			name: "authenticated capacity full",
			setup: func(t *testing.T, h *Handler, _ *http.Cookie, _ testSession) {
				now := h.now()
				h.mu.Lock()
				for i := 0; i < maxSessions; i++ {
					key := sha256.Sum256([]byte(fmt.Sprintf("capacity-%03d", i)))
					h.sessions[key] = session{Actor: fmt.Sprintf("staff%03d", i), Peer: "192.0.2.10", LastSeen: now, Expires: now.Add(time.Hour)}
				}
				h.mu.Unlock()
			},
			want: http.StatusServiceUnavailable, code: "session_capacity",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h, _, _, _ := newTestHandler(t)
			cookie, session := anonymousSession(t, h)
			test.setup(t, h, cookie, session)
			w := request(h, "POST", "/api/v1/auth/login", loginBody, cookie, session.CSRF)
			if w.Code != test.want || !strings.Contains(w.Body.String(), test.code) {
				t.Fatalf("login failure response: %d %s, want %d %s", w.Code, w.Body.String(), test.want, test.code)
			}
		})
	}
}

func TestCreateAccountRejectsContentTypeAndLongUsername(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	cookie, session, _ := loginTest(t, h)
	validBody := `{"username":"NewPlayer","password":"SafePass9!","passwordConfirmation":"SafePass9!","adminPin":"001234"}`
	w := requestContentType(h, "POST", "/api/v1/accounts", validBody, "text/plain", cookie, session.CSRF)
	if w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), "json_required") {
		t.Fatalf("registration content type: %d %s", w.Code, w.Body.String())
	}
	longName := `{"username":"thirteenchars","password":"SafePass9!","passwordConfirmation":"SafePass9!","adminPin":"001234"}`
	w = request(h, "POST", "/api/v1/accounts", longName, cookie, session.CSRF)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_request") {
		t.Fatalf("registration username length: %d %s", w.Code, w.Body.String())
	}
}

func TestCreateAccountReportsProtectedLimiterHashAndStoreFailures(t *testing.T) {
	body := `{"username":"NewPlayer","password":"SafePass9!","passwordConfirmation":"SafePass9!","adminPin":"001234"}`
	t.Run("limiter storage failure", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		cookie, session, _ := loginTest(t, h)
		h.cfg.RequireLoginProtection = true
		h.cfg.AuthenticationLimiter = securityLimiter(func(context.Context, []authlimit.Limit) (time.Duration, error) {
			return 0, errors.New("limiter storage unavailable")
		})
		w := request(h, "POST", "/api/v1/accounts", body, cookie, session.CSRF)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "authentication_unavailable") {
			t.Fatalf("registration limiter failure: %d %s", w.Code, w.Body.String())
		}
	})
}

func TestCreateAccountRejectsHashSaturationAndReportsWriterFailure(t *testing.T) {
	body := `{"username":"NewPlayer","password":"SafePass9!","passwordConfirmation":"SafePass9!","adminPin":"001234"}`
	t.Run("hash slots full", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		cookie, session, _ := loginTest(t, h)
		for i := 0; i < cap(h.hashSlots); i++ {
			h.hashSlots <- struct{}{}
		}
		w := request(h, "POST", "/api/v1/accounts", body, cookie, session.CSRF)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "registration_busy") {
			t.Fatalf("registration hash saturation: %d %s", w.Code, w.Body.String())
		}
	})

	t.Run("writer failure", func(t *testing.T) {
		h, _, _, _ := newTestHandler(t)
		cookie, session, _ := loginTest(t, h)
		h.cfg.Registration = failedRegistrationStore{err: errors.New("registration store unavailable")}
		w := request(h, "POST", "/api/v1/accounts", body, cookie, session.CSRF)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "registration_failed") {
			t.Fatalf("registration store failure: %d %s", w.Code, w.Body.String())
		}
	})
}

func TestAccountDirectoryRequiresPlayersCapabilityAfterLogin(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, _, _ := loginTest(t, h)
	w := request(h, "GET", "/api/v1/staff/accounts", "", cookie, "")
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "capability_required") {
		t.Fatalf("directory without players capability: %d %s", w.Code, w.Body.String())
	}
}

func TestAccountDirectoryReportsStaffReloadFailure(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	cookie, _, _ := loginTest(t, h)
	calls := 0
	h.cfg.Staff = func() (map[string]Staff, error) {
		calls++
		if calls == 1 {
			return entries, nil
		}
		return nil, errors.New("staff store unavailable")
	}
	w := request(h, "GET", "/api/v1/staff/accounts", "", cookie, "")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "staff_unavailable") {
		t.Fatalf("directory staff reload: %d %s", w.Code, w.Body.String())
	}
}

func TestIssueEvictsExpiredAndIdleSessions(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	expiredKey := sha256.Sum256([]byte("expired"))
	idleKey := sha256.Sum256([]byte("idle"))
	h.sessions[expiredKey] = session{Peer: "192.0.2.1", LastSeen: now.Add(-time.Minute), Expires: now.Add(-time.Second)}
	h.sessions[idleKey] = session{Actor: "old-staff", Peer: "192.0.2.2", LastSeen: now.Add(-16 * time.Minute), Expires: now.Add(time.Hour)}
	r := httptest.NewRequest("GET", "https://admin.test/api/v1/auth/session", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	if !h.issue(httptest.NewRecorder(), r, [32]byte{}, session{}) {
		t.Fatal("new anonymous session was rejected")
	}
	if len(h.sessions) != 1 {
		t.Fatalf("stale sessions remain after issue: %d", len(h.sessions))
	}
	if _, ok := h.sessions[expiredKey]; ok {
		t.Fatal("expired session remains")
	}
	if _, ok := h.sessions[idleKey]; ok {
		t.Fatal("idle session remains")
	}
}

func TestIssueEnforcesPerPeerAndGlobalAnonymousCaps(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	r := httptest.NewRequest("GET", "https://admin.test/api/v1/auth/session", nil)
	r.RemoteAddr = "127.0.0.1:1234"

	t.Run("per peer", func(t *testing.T) {
		h.sessions = make(map[[32]byte]session)
		for i := 0; i < maxAnonymousPerPeer; i++ {
			key := sha256.Sum256([]byte(fmt.Sprintf("peer-anon-%d", i)))
			h.sessions[key] = session{Peer: "127.0.0.1", LastSeen: now.Add(time.Duration(i) * time.Second), Expires: now.Add(time.Minute)}
		}
		if !h.issue(httptest.NewRecorder(), r, [32]byte{}, session{Peer: "127.0.0.1"}) {
			t.Fatal("new per-peer anonymous session was rejected")
		}
		count := 0
		for _, current := range h.sessions {
			if current.Actor == "" && current.Peer == "127.0.0.1" {
				count++
			}
		}
		if count != maxAnonymousPerPeer {
			t.Fatalf("per-peer anonymous count = %d, want %d", count, maxAnonymousPerPeer)
		}
	})

	t.Run("global cap", func(t *testing.T) {
		h.sessions = make(map[[32]byte]session)
		for i := 0; i < maxAnonymousSessions; i++ {
			key := sha256.Sum256([]byte(fmt.Sprintf("global-anon-%d", i)))
			h.sessions[key] = session{Peer: fmt.Sprintf("192.0.2.%d", i+1), LastSeen: now.Add(time.Duration(i) * time.Second), Expires: now.Add(time.Minute)}
		}
		if !h.issue(httptest.NewRecorder(), r, [32]byte{}, session{Peer: "198.51.100.1"}) {
			t.Fatal("new global anonymous session was rejected")
		}
		anonymous := 0
		for _, current := range h.sessions {
			if current.Actor == "" {
				anonymous++
			}
		}
		if anonymous != maxAnonymousSessions {
			t.Fatalf("global anonymous count = %d, want %d", anonymous, maxAnonymousSessions)
		}
	})
}
