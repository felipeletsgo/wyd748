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

type moderationFixture struct {
	h       *Handler
	entries map[string]Staff
	cookie  *http.Cookie
	session testSession
	path    string
	body    string
	fail    func(error)
}

func newModerationFixture(t *testing.T, teleport bool) moderationFixture {
	t.Helper()
	h, entries, _, _ := newTestHandler(t)
	if teleport {
		entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.TeleportCapability}}
		backend := &testTeleport{}
		h.cfg.Teleport = backend
		cookie, session, _ := loginTest(t, h)
		return moderationFixture{
			h: h, entries: entries, cookie: cookie, session: session,
			path: "/api/v1/staff/players/char-1/teleport", body: teleportHTTPBody(),
			fail: func(err error) { backend.err = err },
		}
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.KickCapability}}
	backend := &testKick{}
	h.cfg.Kick = backend
	cookie, session, _ := loginTest(t, h)
	return moderationFixture{
		h: h, entries: entries, cookie: cookie, session: session,
		path: "/api/v1/staff/players/char-1/kick", body: kickHTTPBody(),
		fail: func(err error) { backend.err = err },
	}
}

func TestKickAndTeleportOperationalFailureEdges(t *testing.T) {
	for _, kind := range []struct {
		name     string
		teleport bool
	}{
		{name: "kick"},
		{name: "teleport", teleport: true},
	} {
		t.Run(kind.name, func(t *testing.T) {
			f := newModerationFixture(t, kind.teleport)

			calls := 0
			f.h.cfg.Staff = func() (map[string]Staff, error) {
				calls++
				if calls == 2 {
					return nil, errors.New("staff reload failed")
				}
				return f.entries, nil
			}
			w := request(f.h, "POST", f.path, f.body, f.cookie, f.session.CSRF)
			if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "staff_unavailable") {
				t.Fatalf("staff reload failure: %d %s", w.Code, w.Body.String())
			}
			f.h.cfg.Staff = func() (map[string]Staff, error) { return f.entries, nil }

			key := "kick:operator"
			if kind.teleport {
				key = "teleport:operator"
			}
			f.h.mu.Lock()
			f.h.rates[key] = rate{count: 30, until: f.h.now().Add(time.Minute)}
			f.h.mu.Unlock()
			w = request(f.h, "POST", f.path, f.body, f.cookie, f.session.CSRF)
			if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "rate_limited") {
				t.Fatalf("command rate limit: %d %s", w.Code, w.Body.String())
			}
			f.h.mu.Lock()
			delete(f.h.rates, key)
			f.h.mu.Unlock()

			w = requestContentType(f.h, "POST", f.path, f.body, "invalid content type", f.cookie, f.session.CSRF)
			if w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), "invalid_content_type") {
				t.Fatalf("command content type: %d %s", w.Code, w.Body.String())
			}

			f.h.cfg.Staff = func() (map[string]Staff, error) { return f.entries, nil }
			calls = 0
			sessionKey := sha256.Sum256([]byte(f.cookie.Value))
			f.h.cfg.Staff = func() (map[string]Staff, error) {
				calls++
				if calls == 2 {
					f.h.mu.Lock()
					current := f.h.sessions[sessionKey]
					current.Actor = "other-operator"
					f.h.sessions[sessionKey] = current
					f.h.mu.Unlock()
				}
				return f.entries, nil
			}
			w = request(f.h, "POST", f.path, f.body, f.cookie, f.session.CSRF)
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "staff_revoked") {
				t.Fatalf("session changed before command: %d %s", w.Code, w.Body.String())
			}

			f.h.cfg.Staff = func() (map[string]Staff, error) { return f.entries, nil }
			f.cookie, f.session, _ = loginTest(t, f.h)
			f.fail(errors.New("command transport failed"))
			w = request(f.h, "POST", f.path, f.body, f.cookie, f.session.CSRF)
			if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "server_unavailable") {
				t.Fatalf("command transport failure: %d %s", w.Code, w.Body.String())
			}

			f.fail(nil)
			calls = 0
			f.h.cfg.Staff = func() (map[string]Staff, error) {
				calls++
				if calls == 3 {
					return nil, errors.New("staff unavailable during queued execution")
				}
				return f.entries, nil
			}
			w = request(f.h, "POST", f.path, f.body, f.cookie, f.session.CSRF)
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "capability_required") {
				t.Fatalf("execution permission recheck: %d %s", w.Code, w.Body.String())
			}
		})
	}
}
