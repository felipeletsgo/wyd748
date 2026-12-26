package playerportal

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"wydgo/internal/account"
	"wydgo/internal/authlimit"
)

type limiterFunc func(context.Context, []authlimit.Limit) (time.Duration, error)

func (f limiterFunc) Admit(ctx context.Context, limits []authlimit.Limit) (time.Duration, error) {
	return f(ctx, limits)
}

func TestLoginProtectionFailsBeforePasswordAccess(t *testing.T) {
	for _, scenario := range []string{"missing-token", "rejected", "provider-outage", "missing-verifier", "missing-limiter", "database-outage", "quota"} {
		t.Run(scenario, func(t *testing.T) {
			h, backend := testHandler(t)
			cookie, csrf := bootstrap(t, h)
			token, expected := "token", 503
			switch scenario {
			case "missing-token":
				token, expected = "", 403
			case "rejected":
				expected = 403
				h.cfg.LoginVerifier = verifierFunc(func(context.Context, string, string) error { return errVerificationRejected })
			case "provider-outage":
				h.cfg.LoginVerifier = verifierFunc(func(context.Context, string, string) error { return errors.New("private-secret") })
			case "missing-verifier":
				h.cfg.LoginVerifier = nil
			case "missing-limiter":
				h.cfg.AuthenticationLimiter = nil
			case "database-outage":
				h.cfg.AuthenticationLimiter = limiterFunc(func(context.Context, []authlimit.Limit) (time.Duration, error) {
					return 0, errors.New("private-db-secret")
				})
			case "quota":
				expected = 429
				h.cfg.AuthenticationLimiter = limiterFunc(func(context.Context, []authlimit.Limit) (time.Duration, error) { return 20 * time.Minute, nil })
			}
			w := request(h, "POST", "/api/player/v1/login", fmt.Sprintf(`{"username":"Player1","password":"secret123","turnstileToken":%q}`, token), cookie, csrf)
			if w.Code != expected || backend.authenticationReads != 0 {
				t.Fatalf("protection bypass: %d, reads %d: %s", w.Code, backend.authenticationReads, w.Body.String())
			}
			if scenario == "quota" && w.Header().Get("Retry-After") != "1200" {
				t.Fatal("retry delay missing")
			}
		})
	}
}

func TestNewPasswordPolicyPreservesExistingNativeCredentials(t *testing.T) {
	h, backend := testHandler(t)
	cookie, csrf := bootstrap(t, h)
	w := request(h, "POST", "/api/player/v1/accounts", `{"username":"NewPlayer","password":"short1","passwordConfirmation":"short1","turnstileToken":"token"}`, cookie, csrf)
	if w.Code != 422 || len(backend.accounts) != 0 || backend.registrationChecks != 0 {
		t.Fatalf("weak new password accepted: %d %s", w.Code, w.Body.String())
	}
	if _, err := account.Create(backend, "Existing", "old123", "old123"); err != nil {
		t.Fatal(err)
	}
	w = request(h, "POST", "/api/player/v1/login", `{"username":"Existing","password":"old123","turnstileToken":"token"}`, cookie, csrf)
	if w.Code != 200 {
		t.Fatalf("existing password broken: %d %s", w.Code, w.Body.String())
	}
}

// An unverified request must not use the quota of the account that it names.
func TestUnverifiedLoginKeepsAccountQuota(t *testing.T) {
	h, _ := testHandler(t)
	charged := 0
	h.cfg.AuthenticationLimiter = limiterFunc(func(context.Context, []authlimit.Limit) (time.Duration, error) {
		charged++
		return 0, nil
	})
	h.cfg.LoginVerifier = verifierFunc(func(context.Context, string, string) error { return errVerificationRejected })
	cookie, csrf := bootstrap(t, h)
	refused := 0
	for _, token := range []string{"", "forged"} {
		for range 10 {
			w := request(h, "POST", "/api/player/v1/login", fmt.Sprintf(`{"username":"Victim","password":"secret123","turnstileToken":%q}`, token), cookie, csrf)
			if w.Code == 429 {
				refused++
			} else if w.Code != 403 {
				t.Fatalf("unverified login status=%d", w.Code)
			}
		}
	}
	if charged != 0 || refused == 0 {
		t.Fatalf("durable quota charged %d times, network refusals %d", charged, refused)
	}
}

// Visitors of the opening must not wait for the sessions of earlier visitors.
func TestAnonymousSessionsNeverBlockNewVisitors(t *testing.T) {
	h, _ := testHandler(t)
	visit := func(i int, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://wyd.example.com/api/player/v1/session", nil)
		r.RemoteAddr = fmt.Sprintf("198.18.%d.%d:1234", i/250, i%250+1)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	now := time.Now()
	h.now = func() time.Time { return now }
	first := visit(0, nil).Result().Cookies()[0]
	for i := 1; i <= maxAnonymousSessions+50; i++ {
		now = now.Add(100 * time.Millisecond)
		if w := visit(i, nil); w.Code != 200 {
			t.Fatalf("visitor %d status=%d", i, w.Code)
		}
	}
	if len(h.sessions) != maxAnonymousSessions {
		t.Fatalf("sessions=%d, want %d", len(h.sessions), maxAnonymousSessions)
	}
	if _, kept := h.sessions[sha256.Sum256([]byte(first.Value))]; kept {
		t.Fatal("the oldest anonymous session stayed")
	}
}
