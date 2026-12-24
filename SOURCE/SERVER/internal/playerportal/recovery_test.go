package playerportal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

const (
	recoveryPath = "/api/player/v1/password-reset"
	resetPath    = "/api/player/v1/password-reset/complete"
)

type sentMessage struct{ to, subject, body string }

type memoryMailer struct {
	mu       sync.Mutex
	messages []sentMessage
	failures int
	attempts int
	refused  bool
	hold     chan struct{}
}

func (m *memoryMailer) Send(_ context.Context, to, subject, body string) error {
	if m.hold != nil {
		<-m.hold
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts++
	if m.failures > 0 {
		m.failures--
		if m.refused {
			return fmt.Errorf("email recipient %w with code 550", errEmailRefused)
		}
		return errors.New("email connection failed")
	}
	m.messages = append(m.messages, sentMessage{to, subject, body})
	return nil
}

// recoveryBackend follows the database contract for one address per account.
type recoveryBackend struct {
	*passwordBackend
	emails map[string]string // account key to address
	order  []string
	links  map[string]string // hash to account key
	broken error
}

func (b *recoveryBackend) CreateAccountWithEmail(a *model.Account, email string) error {
	if err := b.CreateAccount(a); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	key := strings.ToLower(a.Name)
	b.emails[key], b.order = email, append(b.order, key)
	return nil
}

func (b *recoveryBackend) StartPasswordReset(_ context.Context, email string, hashes [][]byte) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken != nil {
		return nil, b.broken
	}
	var names []string
	for _, key := range b.order {
		if b.emails[key] == email && len(names) < len(hashes) {
			b.links[string(hashes[len(names)])] = key
			names = append(names, b.accounts[key].Name)
		}
	}
	return names, nil
}

func (b *recoveryBackend) PasswordResetAccount(_ context.Context, hash []byte) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if stored := b.accounts[b.links[string(hash)]]; stored != nil {
		return stored.Name, b.broken
	}
	return "", b.broken
}

func (b *recoveryBackend) CompletePasswordReset(_ context.Context, hash []byte, newHash string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return "", b.fail
	}
	key := b.links[string(hash)]
	delete(b.links, string(hash))
	stored := b.accounts[key]
	if stored == nil {
		return "", nil
	}
	changed := *stored
	changed.PasswordHash = newHash
	b.accounts[key] = &changed
	return changed.Name, nil
}

func recoveryHandler(t *testing.T) (*Handler, *recoveryBackend, *memoryMailer, func() string) {
	t.Helper()
	h, passwords, records := passwordHandler(t)
	b := &recoveryBackend{passwordBackend: passwords, emails: map[string]string{"player1": "one@example.com"}, order: []string{"player1"}, links: map[string]string{}}
	mailer := &memoryMailer{}
	h.cfg.Backend, h.cfg.Mailer, h.cfg.RecoveryVerifier = b, mailer, h.cfg.LoginVerifier
	h.recoveryRetries = []time.Duration{time.Millisecond, time.Millisecond}
	return h, b, mailer, func() string { h.recoveries.Wait(); return records.String() }
}

func askReset(t *testing.T, h *Handler, email, locale string) *httptest.ResponseRecorder {
	t.Helper()
	h.rates = map[string]rate{} // the short limits have their own tests
	cookie, csrf := bootstrap(t, h)
	defer request(h, "POST", "/api/player/v1/logout", `{}`, cookie, csrf)
	return request(h, "POST", recoveryPath, fmt.Sprintf(`{"email":%q,"locale":%q,"turnstileToken":"token"}`, email, locale), cookie, csrf)
}

func useReset(t *testing.T, h *Handler, secret, password, confirmation string) *httptest.ResponseRecorder {
	t.Helper()
	h.rates = map[string]rate{} // the short limits have their own tests
	cookie, csrf := bootstrap(t, h)
	defer request(h, "POST", "/api/player/v1/logout", `{}`, cookie, csrf)
	return request(h, "POST", resetPath, fmt.Sprintf(`{"token":%q,"newPassword":%q,"newPasswordConfirmation":%q}`, secret, password, confirmation), cookie, csrf)
}

var linkPattern = regexp.MustCompile(`https://wyd\.example\.com(/pt)?/new-password/#token=([0-9a-f]{64})`)

func secretsOf(t *testing.T, message sentMessage) (secrets []string) {
	t.Helper()
	for _, match := range linkPattern.FindAllStringSubmatch(message.body, -1) {
		secrets = append(secrets, match[2])
	}
	return secrets
}

func TestRecoveryLinkReplacesThePasswordOnce(t *testing.T) {
	h, b, mailer, records := recoveryHandler(t)
	open, neighbour := mustSignIn(t, h, "Player1", "secret123"), mustSignIn(t, h, "Player2", "secret123")
	mailer.failures = 2
	if w := askReset(t, h, "  One@Example.COM ", "pt"); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	records()
	if len(mailer.messages) != 1 || mailer.attempts != 3 {
		t.Fatalf("messages=%d attempts=%d", len(mailer.messages), mailer.attempts)
	}
	message := mailer.messages[0]
	secrets := secretsOf(t, message)
	if message.to != "one@example.com" || len(secrets) != 1 || !strings.Contains(message.body, "Conta Player1:\nhttps://wyd.example.com/pt/new-password/#token=") {
		t.Fatalf("message %+v", message)
	}
	for hash := range b.links {
		if strings.Contains(hash, secrets[0]) || fmt.Sprintf("%x", hash) == secrets[0] {
			t.Fatal("the backend received the secret of the link")
		}
	}
	before := *b.accounts["player1"]
	for _, refused := range [][2]string{{"short12", "short12"}, {"Changed99", "Changed98"}, {"with space", "with space"}} {
		if w := useReset(t, h, secrets[0], refused[0], refused[1]); w.Code != 422 {
			t.Errorf("%q: %d", refused, w.Code)
		}
	}
	for _, wrong := range []string{"", "x", strings.Repeat("0", 64), strings.ToUpper(secrets[0]), secrets[0] + "00"} {
		if w := useReset(t, h, wrong, "Changed99", "Changed99"); w.Code != 410 {
			t.Errorf("link %q: %d", wrong, w.Code)
		}
	}
	if b.accounts["player1"].PasswordHash != before.PasswordHash || !open.active(h) {
		t.Fatal("a refused request changed state")
	}
	w := useReset(t, h, secrets[0], "Changed99", "Changed99")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"username":"Player1"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if open.active(h) || !neighbour.active(h) {
		t.Fatal("the reset must end the sessions of this account only")
	}
	after := *b.accounts["player1"]
	after.PasswordHash = before.PasswordHash
	if fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatal("another account field changed")
	}
	if w := useReset(t, h, secrets[0], "Another99", "Another99"); w.Code != 410 {
		t.Fatalf("second use: %d", w.Code)
	}
	if _, code := signIn(t, h, "Player1", "secret123"); code != 401 {
		t.Fatalf("previous password: %d", code)
	}
	h.rates = map[string]rate{}
	mustSignIn(t, h, "Player1", "Changed99")
	text := records()
	for _, private := range []string{"example.com", secrets[0], "Changed99", "pbkdf2", "192.0.2.1"} {
		if strings.Contains(text, private) {
			t.Errorf("the log contains %q: %s", private, text)
		}
	}
	if !strings.Contains(text, "outcome=changed") || !strings.Contains(text, "192.0.2.0/24") {
		t.Errorf("security record: %s", text)
	}
}

func TestRecoveryAnswersDoNotRevealAnAddress(t *testing.T) {
	h, _, mailer, records := recoveryHandler(t)
	mailer.hold = make(chan struct{})
	known := askReset(t, h, "one@example.com", "en") // the answer does not wait for the message
	unknown := askReset(t, h, "nobody@example.com", "en")
	if known.Code != 202 || unknown.Code != 202 || known.Body.String() != unknown.Body.String() {
		t.Fatalf("known %d %s unknown %d %s", known.Code, known.Body, unknown.Code, unknown.Body)
	}
	close(mailer.hold)
	if text := records(); len(mailer.messages) != 1 || !strings.Contains(text, `outcome="unknown address"`) || strings.Contains(text, "example.com") {
		t.Fatalf("messages=%d log=%s", len(mailer.messages), text)
	}
	if body := mailer.messages[0].body; !strings.Contains(body, "Account Player1:") || !strings.Contains(body, "https://wyd.example.com/new-password/#token=") {
		t.Fatal(body)
	}
}

func TestRecoveryRefusals(t *testing.T) {
	h, b, mailer, records := recoveryHandler(t)
	for _, email := range []string{"", "one", "one@", "@example.com", "one@example", "one@example.com\r\nBcc: x@example.com", "one two@example.com", "õne@example.com", strings.Repeat("a", 65) + "@example.com"} {
		if w := askReset(t, h, email, "en"); w.Code != 422 {
			t.Errorf("%q: %d", email, w.Code)
		}
	}
	cookie, _ := bootstrap(t, h)
	if w := request(h, "POST", recoveryPath, `{"email":"one@example.com","locale":"en","turnstileToken":"token"}`, cookie, ""); w.Code != 403 {
		t.Errorf("no CSRF token: %d", w.Code)
	}
	verifier := h.cfg.RecoveryVerifier
	h.cfg.RecoveryVerifier = verifierFunc(func(context.Context, string, string) error { return errVerificationRejected })
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 403 {
		t.Errorf("human verification: %d", w.Code)
	}
	h.cfg.RecoveryVerifier = verifier
	h.cfg.AuthenticationLimiter = limiterFunc(func(_ context.Context, limits []authlimit.Limit) (time.Duration, error) {
		if keys := fmt.Sprint(limits); !strings.Contains(keys, "password_reset:1network:") || !strings.Contains(keys, "password_reset:2account:") || strings.Contains(keys, "example") {
			t.Errorf("quota keys: %s", keys)
		}
		return time.Hour, nil
	})
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Errorf("quota: %d", w.Code)
	}
	h.cfg.Mailer = nil
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 503 {
		t.Errorf("no email service: %d", w.Code)
	}
	if text := records(); len(mailer.messages) != 0 || len(b.links) != 0 {
		t.Fatalf("a refused request had an effect: %s", text)
	}
}

func TestRecoveryDailyMessageQuota(t *testing.T) {
	h, _, mailer, records := recoveryHandler(t)
	used := 0
	h.cfg.AuthenticationLimiter = limiterFunc(func(_ context.Context, limits []authlimit.Limit) (time.Duration, error) {
		if limits[0].Key != authlimit.MessagePolicy()[0].Key {
			return 0, nil
		}
		if used++; used > 1 {
			return time.Hour, nil
		}
		return 0, nil
	})
	// An unknown address does not use the quota. The answer is always equal.
	for _, email := range []string{"unknown@example.com", "one@example.com", "one@example.com"} {
		if w := askReset(t, h, email, "en"); w.Code != 202 {
			t.Fatalf("%s: %d", email, w.Code)
		}
		h.recoveries.Wait()
	}
	if text := records(); used != 2 || len(mailer.messages) != 1 || !strings.Contains(text, `reason="daily message quota"`) || strings.Contains(text, "example.com") {
		t.Fatalf("used=%d messages=%d log=%s", used, len(mailer.messages), text)
	}
}

func TestRecoveryAbuseFromManyNetworksDoesNotBlockPlayers(t *testing.T) {
	h, b, mailer, records := recoveryHandler(t)
	b.links[string(resetTokenHash(strings.Repeat("ab", 32)))] = "player1"
	type visitor struct {
		cookie *http.Cookie
		csrf   string
	}
	visitors := map[string]visitor{} // a session belongs to one network
	from := func(address, path, body string) int {
		who, known := visitors[address]
		if !known {
			r := httptest.NewRequest("GET", "https://wyd.example.com/api/player/v1/session", nil)
			r.RemoteAddr = address + ":1234"
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var data struct{ CSRF string }
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 {
				t.Fatalf("session for %s: %d %v", address, w.Code, err)
			}
			who = visitor{w.Result().Cookies()[0], data.CSRF}
			visitors[address] = who
		}
		r := httptest.NewRequest("POST", "https://wyd.example.com"+path, strings.NewReader(body))
		r.RemoteAddr = address + ":1234"
		r.AddCookie(who.cookie)
		r.Header.Set("Origin", "https://wyd.example.com")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", who.csrf)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	const ask = `{"email":"one@example.com","locale":"en","turnstileToken":"token"}`
	verifier, rejected := h.cfg.RecoveryVerifier, 0
	h.cfg.RecoveryVerifier = verifierFunc(func(context.Context, string, string) error { rejected++; return errVerificationRejected })
	h.cfg.AuthenticationLimiter = limiterFunc(func(context.Context, []authlimit.Limit) (time.Duration, error) {
		t.Error("an invalid request used a durable quota")
		return 0, nil
	})
	for i := range 300 {
		address := fmt.Sprintf("198.18.%d.1", i%100)
		if code := from(address, recoveryPath, ask); code != 403 {
			t.Fatalf("request %d without verification: %d", i, code)
		}
		if code := from(address, resetPath, fmt.Sprintf(`{"token":"%064x","newPassword":"Changed99","newPasswordConfirmation":"Changed99"}`, i)); code != 410 {
			t.Fatalf("invalid link %d: %d", i, code)
		}
	}
	if rejected != 300 {
		t.Fatalf("verifications: %d", rejected)
	}
	h.cfg.RecoveryVerifier = verifier
	h.cfg.AuthenticationLimiter = limiterFunc(func(context.Context, []authlimit.Limit) (time.Duration, error) { return 0, nil })
	if code := from("192.0.2.9", recoveryPath, ask); code != 202 {
		t.Fatalf("player request: %d", code)
	}
	if code := from("192.0.2.9", resetPath, `{"token":"`+strings.Repeat("ab", 32)+`","newPassword":"Changed99","newPasswordConfirmation":"Changed99"}`); code != 200 {
		t.Fatalf("player link: %d", code)
	}
	if records(); len(mailer.messages) != 1 {
		t.Fatalf("messages: %d", len(mailer.messages))
	}
	// One network still has its own limit.
	refused := 0
	for range 20 {
		if from("192.0.2.77", resetPath, `{"token":"`+strings.Repeat("0", 64)+`","newPassword":"Changed99","newPasswordConfirmation":"Changed99"}`) == 429 {
			refused++
		}
	}
	if refused != 12 {
		t.Fatalf("refused links for one network: %d", refused)
	}
}

func TestRecoveryStopWaitsForMessages(t *testing.T) {
	h, _, mailer, _ := recoveryHandler(t)
	mailer.hold = make(chan struct{})
	askReset(t, h, "one@example.com", "en")
	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	h.WaitRecoveries(short) // a stuck provider cannot block the stop
	cancel()
	go func() { time.Sleep(20 * time.Millisecond); close(mailer.hold) }()
	long, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if h.WaitRecoveries(long); len(mailer.messages) != 1 {
		t.Fatal("the stop did not wait for the message")
	}
}

func TestRecoveryFailures(t *testing.T) {
	h, b, mailer, records := recoveryHandler(t)
	mailer.failures = 99
	b.links[string(resetTokenHash(strings.Repeat("ab", 32)))] = "player1"
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 202 {
		t.Fatal(w.Code)
	}
	if text := records(); mailer.attempts != 3 || !strings.Contains(text, "email connection failed") {
		t.Fatalf("attempts=%d log=%s", mailer.attempts, text)
	}
	b.fail = ErrPasswordUnconfirmed
	h.mu.Lock()
	h.sessions[[32]byte{9}] = session{Account: "Player1", ID: "old", Expires: h.now().Add(time.Hour), Idle: h.now().Add(time.Hour)}
	h.mu.Unlock()
	changes := h.passwordChanges.Load()
	if w := useReset(t, h, strings.Repeat("ab", 32), "Changed99", "Changed99"); w.Code != 503 || !strings.Contains(w.Body.String(), "not confirmed") {
		t.Fatal(w.Code, w.Body.String())
	}
	// The password can be new. An open session and a concurrent sign-in must end.
	h.mu.Lock()
	_, open := h.sessions[[32]byte{9}]
	h.mu.Unlock()
	if text := records(); open || h.passwordChanges.Load() == changes || !strings.Contains(text, "account=Player1 outcome=unconfirmed") {
		t.Fatalf("open=%v log: %s", open, text)
	}
	b.broken = errors.New("private-db-secret")
	if w := useReset(t, h, strings.Repeat("ab", 32), "Changed99", "Changed99"); w.Code != 503 || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Code, w.Body.String())
	}
	askReset(t, h, "one@example.com", "en")
	if text := records(); strings.Contains(text, "private-db-secret") || !strings.Contains(text, "reason=database") {
		t.Fatalf("log: %s", text)
	}
}

func TestRecoveryStopsAfterAPermanentRefusal(t *testing.T) {
	h, _, mailer, records := recoveryHandler(t)
	mailer.failures, mailer.refused = 99, true
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 202 {
		t.Fatal(w.Code)
	}
	if text := records(); mailer.attempts != 1 || !strings.Contains(text, "refused with code 550") {
		t.Fatalf("attempts=%d log=%s", mailer.attempts, text)
	}
}

func TestRecoveryLimitsSimultaneousVerifications(t *testing.T) {
	h, _, mailer, records := recoveryHandler(t)
	for range cap(h.recoveryVerifySlots) {
		h.recoveryVerifySlots <- struct{}{}
	}
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 503 || !strings.Contains(w.Body.String(), "busy") {
		t.Fatal(w.Code, w.Body.String())
	}
	<-h.recoveryVerifySlots
	if w := askReset(t, h, "one@example.com", "en"); w.Code != 202 {
		t.Fatal(w.Code)
	}
	if records(); mailer.attempts != 1 || len(h.recoveryVerifySlots) != cap(h.recoveryVerifySlots)-1 {
		t.Fatal("the slot did not return", mailer.attempts)
	}
}

func TestRegistrationEmailIsOptional(t *testing.T) {
	h, b, mailer, records := recoveryHandler(t)
	register := func(name, email string) *httptest.ResponseRecorder {
		cookie, csrf := bootstrap(t, h)
		defer request(h, "POST", "/api/player/v1/logout", `{}`, cookie, csrf)
		body, _ := json.Marshal(map[string]string{"username": name, "password": "Safe1234", "passwordConfirmation": "Safe1234", "email": email, "turnstileToken": "token"})
		return request(h, "POST", "/api/player/v1/accounts", string(body), cookie, csrf)
	}
	h.registrationLimit = registrationLimiter{}
	if w := register("NoEmail", ""); w.Code != 201 || b.emails["noemail"] != "" {
		t.Fatal(w.Code, w.Body.String())
	}
	h.registrationLimit = registrationLimiter{}
	if w := register("BadEmail", "not an address"); w.Code != 422 || b.accounts["bademail"] != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	h.registrationLimit = registrationLimiter{}
	if w := register("Second", " One@example.com"); w.Code != 201 || b.emails["second"] != "one@example.com" || strings.Contains(w.Body.String(), "example.com") {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := account.Authenticate(b, "second", "Safe1234"); err != nil {
		t.Fatal(err)
	}
	askReset(t, h, "one@example.com", "en")
	if records(); len(mailer.messages) != 1 || len(secretsOf(t, mailer.messages[0])) != 2 {
		t.Fatalf("one message needs a link for each account: %+v", mailer.messages)
	}
}
