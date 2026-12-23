package playerportal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

// passwordBackend follows the database contract: compare, then replace the hash only.
type passwordBackend struct {
	*memoryBackend
	writes int
	fail   error // returned instead of the write
	lost   bool  // the write commits, but its answer is lost
	before func()
}

func (b *passwordBackend) ChangePassword(_ context.Context, username, currentHash, newHash string) error {
	if b.before != nil {
		b.before()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.writes++
	if b.fail != nil {
		return b.fail
	}
	key := strings.ToLower(username)
	stored := b.accounts[key]
	if stored == nil || stored.PasswordHash != currentHash {
		return ErrPasswordConflict
	}
	changed := *stored
	changed.PasswordHash = newHash
	b.accounts[key] = &changed
	if b.lost {
		return ErrPasswordUnconfirmed
	}
	return nil
}

type webLogin struct {
	cookie *http.Cookie
	csrf   string
}

const passwordPath = "/api/player/v1/password"

func passwordHandler(t *testing.T) (*Handler, *passwordBackend, *bytes.Buffer) {
	t.Helper()
	h, memory := testHandler(t)
	b := &passwordBackend{memoryBackend: memory}
	h.cfg.Backend = b
	for _, name := range []string{"Player1", "Player2"} {
		hash, err := account.HashPassword("secret123")
		if err != nil {
			t.Fatal(err)
		}
		memory.accounts[strings.ToLower(name)] = &model.Account{Name: name, PasswordHash: hash, Chars: []model.Char{}, CargoGold: 77}
	}
	records := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(records, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return h, b, records
}

func signIn(t *testing.T, h *Handler, name, password string) (webLogin, int) {
	t.Helper()
	cookie, csrf := bootstrap(t, h)
	w := request(h, "POST", "/api/player/v1/login", fmt.Sprintf(`{"username":%q,"password":%q,"turnstileToken":"token"}`, name, password), cookie, csrf)
	if w.Code != 200 {
		request(h, "POST", "/api/player/v1/logout", `{}`, cookie, csrf)
		return webLogin{}, w.Code
	}
	var data struct{ CSRF string }
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return webLogin{w.Result().Cookies()[0], data.CSRF}, w.Code
}

func mustSignIn(t *testing.T, h *Handler, name, password string) webLogin {
	t.Helper()
	login, code := signIn(t, h, name, password)
	if code != 200 {
		t.Fatalf("sign in %s: %d", name, code)
	}
	return login
}

func passwordBody(current, replacement, confirmation string) string {
	return fmt.Sprintf(`{"currentPassword":%q,"newPassword":%q,"newPasswordConfirmation":%q}`, current, replacement, confirmation)
}

func (l webLogin) active(h *Handler) bool {
	return request(h, "GET", "/api/player/v1/profile", "", l.cookie, "").Code == 200
}

func TestPasswordChangeReplacesHashAndRevokesOtherSessions(t *testing.T) {
	h, b, records := passwordHandler(t)
	caller, other := mustSignIn(t, h, "Player1", "secret123"), mustSignIn(t, h, "player1", "secret123")
	neighbour := mustSignIn(t, h, "Player2", "secret123")
	before := *b.accounts["player1"]

	w := request(h, "POST", passwordPath, passwordBody("secret123", "Changed99", "Changed99"), caller.cookie, caller.csrf)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"revokedSessions":1`) {
		t.Fatal(w.Code, w.Body.String())
	}
	after := *b.accounts["player1"]
	if after.PasswordHash == before.PasswordHash {
		t.Fatal("hash did not change")
	}
	after.PasswordHash = before.PasswordHash
	if fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatal("another account field changed")
	}
	if !caller.active(h) || other.active(h) || !neighbour.active(h) {
		t.Fatal("only the other sessions of this account must end")
	}
	if _, code := signIn(t, h, "Player1", "secret123"); code != 401 {
		t.Fatalf("previous password: %d", code)
	}
	mustSignIn(t, h, "Player1", "Changed99")

	line := records.String()
	if !strings.Contains(line, "account=Player1") || !strings.Contains(line, "outcome=changed") || !strings.Contains(line, "192.0.2.0/24") {
		t.Fatalf("security record: %s", line)
	}
	for _, private := range []string{"192.0.2.1", "secret123", "Changed99", "pbkdf2", caller.csrf, caller.cookie.Value} {
		if strings.Contains(line, private) || strings.Contains(w.Body.String(), private) {
			t.Fatalf("private value %q was exposed", private)
		}
	}
}

func TestPasswordChangeRejections(t *testing.T) {
	h, b, records := passwordHandler(t)
	login := mustSignIn(t, h, "Player1", "secret123")
	other := mustSignIn(t, h, "Player1", "secret123")
	anonymous, anonymousCSRF := bootstrap(t, h)
	hash := b.accounts["player1"].PasswordHash
	valid := passwordBody("secret123", "Changed99", "Changed99")
	for _, tc := range []struct {
		name, body string
		cookie     *http.Cookie
		csrf       string
		status     int
	}{
		{"wrong current password", passwordBody("secret124", "Changed99", "Changed99"), login.cookie, login.csrf, 403},
		{"missing CSRF token", valid, login.cookie, "", 403},
		{"CSRF token of another session", valid, login.cookie, other.csrf, 403},
		{"no session", valid, nil, login.csrf, 403},
		{"anonymous session", valid, anonymous, anonymousCSRF, 401},
		{"short", passwordBody("secret123", "short12", "short12"), login.cookie, login.csrf, 422},
		{"long", passwordBody("secret123", "12345678901", "12345678901"), login.cookie, login.csrf, 422},
		{"space", passwordBody("secret123", "with space", "with space"), login.cookie, login.csrf, 422},
		{"not ASCII", passwordBody("secret123", "sénha123", "sénha123"), login.cookie, login.csrf, 422},
		{"confirmation", passwordBody("secret123", "Changed99", "Changed98"), login.cookie, login.csrf, 422},
		{"same password", passwordBody("secret123", "secret123", "secret123"), login.cookie, login.csrf, 422},
		{"account selector", `{"username":"Player2","currentPassword":"secret123","newPassword":"Changed99","newPasswordConfirmation":"Changed99"}`, login.cookie, login.csrf, 400},
	} {
		if w := request(h, "POST", passwordPath, tc.body, tc.cookie, tc.csrf); w.Code != tc.status {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	if b.writes != 0 || b.accounts["player1"].PasswordHash != hash || !other.active(h) {
		t.Fatal("a refused request changed state")
	}
	if !strings.Contains(records.String(), `outcome="wrong current password"`) {
		t.Fatalf("missing security record: %s", records)
	}
}

func TestPasswordChangeAttemptLimits(t *testing.T) {
	h, b, _ := passwordHandler(t)
	login := mustSignIn(t, h, "Player1", "secret123")
	wrong := passwordBody("secret124", "Changed99", "Changed99")
	for i := range 8 {
		if w := request(h, "POST", passwordPath, wrong, login.cookie, login.csrf); w.Code != 403 {
			t.Fatalf("attempt %d: %d", i, w.Code)
		}
	}
	reads := b.authenticationReads
	w := request(h, "POST", passwordPath, passwordBody("secret123", "Changed99", "Changed99"), login.cookie, login.csrf)
	if w.Code != 429 || w.Header().Get("Retry-After") == "" || b.authenticationReads != reads || b.writes != 0 {
		t.Fatalf("attempt after the limit: %d", w.Code)
	}

	// The durable quota separates this action from login and names both the
	// account and the network. It fails closed before any password work.
	h, b, _ = passwordHandler(t)
	login = mustSignIn(t, h, "Player1", "secret123")
	reads = b.authenticationReads
	for _, tc := range []struct {
		wait   time.Duration
		err    error
		status int
	}{{20 * time.Minute, nil, 429}, {0, errors.New("private-db-secret"), 503}} {
		h.cfg.AuthenticationLimiter = limiterFunc(func(_ context.Context, limits []authlimit.Limit) (time.Duration, error) {
			keys := fmt.Sprint(limits)
			if !strings.Contains(keys, "password_change:1network:") || !strings.Contains(keys, "password_change:2account:") {
				t.Errorf("quota keys: %s", keys)
			}
			return tc.wait, tc.err
		})
		w := request(h, "POST", passwordPath, passwordBody("secret123", "Changed99", "Changed99"), login.cookie, login.csrf)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || b.authenticationReads != reads || b.writes != 0 {
			t.Fatalf("quota: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestConcurrentPasswordChangesHaveOneWinner(t *testing.T) {
	h, b, _ := passwordHandler(t)
	logins := []webLogin{mustSignIn(t, h, "Player1", "secret123"), mustSignIn(t, h, "Player1", "secret123")}
	// Both requests verify the same hash before either write starts.
	var ready sync.WaitGroup
	ready.Add(2)
	b.before = func() { ready.Done(); ready.Wait() }
	passwords, codes := []string{"FirstPw11", "SecondPw2"}, [2]int{}
	var wg sync.WaitGroup
	for i, login := range logins {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = request(h, "POST", passwordPath, passwordBody("secret123", passwords[i], passwords[i]), login.cookie, login.csrf).Code
		}()
	}
	wg.Wait()
	winner := 0
	if codes[1] == 200 {
		winner = 1
	}
	if codes[winner] != 200 || codes[1-winner] != 409 {
		t.Fatalf("codes=%v", codes)
	}
	if ok, err := account.VerifyPassword(b.accounts["player1"].PasswordHash, passwords[winner]); err != nil || !ok {
		t.Fatal("the confirmed password is not the stored password")
	}
	if !logins[winner].active(h) || logins[1-winner].active(h) {
		t.Fatal("only the confirmed session must stay open")
	}
}

func TestPasswordChangeStorageFailures(t *testing.T) {
	h, b, records := passwordHandler(t)
	login, other := mustSignIn(t, h, "Player1", "secret123"), mustSignIn(t, h, "Player1", "secret123")
	b.fail = errors.New("private database details")
	w := request(h, "POST", passwordPath, passwordBody("secret123", "Changed99", "Changed99"), login.cookie, login.csrf)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "did not change") || strings.Contains(w.Body.String(), "private") || !other.active(h) {
		t.Fatalf("refused write: %d %s", w.Code, w.Body.String())
	}
	b.fail, b.lost = nil, true
	w = request(h, "POST", passwordPath, passwordBody("secret123", "Changed99", "Changed99"), login.cookie, login.csrf)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "not confirmed") || other.active(h) || !login.active(h) {
		t.Fatalf("lost answer: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(records.String(), "outcome=unconfirmed") {
		t.Fatal("missing security record")
	}
	// A backend without the write leaves the feature closed.
	h.cfg.Backend = b.memoryBackend
	if w := request(h, "POST", passwordPath, passwordBody("Changed99", "Changed98", "Changed98"), login.cookie, login.csrf); w.Code != 503 {
		t.Fatalf("missing password authority: %d", w.Code)
	}
}

// slowReadBackend finishes a password change after the sign-in read its account.
type slowReadBackend struct {
	*passwordBackend
	afterRead func()
}

func (b *slowReadBackend) LoadAccount(name string) (*model.Account, error) {
	a, err := b.passwordBackend.LoadAccount(name)
	if run := b.afterRead; run != nil {
		b.afterRead = nil
		run()
	}
	return a, err
}

func TestSignInWithReplacedPasswordLeavesNoSession(t *testing.T) {
	for _, changed := range []string{"player1", "player2"} {
		h, b, _ := passwordHandler(t)
		h.cfg.Backend = &slowReadBackend{passwordBackend: b, afterRead: func() {
			hash, err := account.HashPassword("Changed99")
			if err != nil {
				t.Error(err)
			}
			if err := b.ChangePassword(context.Background(), changed, b.accounts[changed].PasswordHash, hash); err != nil {
				t.Error(err)
			}
			h.revokeOtherSessions(b.accounts[changed].Name, [32]byte{})
		}}
		want := 200
		if changed == "player1" {
			want = 401
		}
		if _, code := signIn(t, h, "Player1", "secret123"); code != want {
			t.Fatalf("change of %s during sign-in: %d, want %d", changed, code, want)
		}
		for _, s := range h.sessions {
			if want == 401 && s.Account != "" {
				t.Fatal("the previous password left an open session")
			}
		}
	}
}
