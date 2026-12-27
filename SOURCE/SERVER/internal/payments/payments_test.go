package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const testSecret = "whsec_test_secret_for_unit_tests"

func sign(body, secret string, at time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", at.Unix(), body)
	return fmt.Sprintf("t=%d,v1=%s", at.Unix(), hex.EncodeToString(mac.Sum(nil)))
}

func TestWebhookSignature(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := `{"id":"evt_1","type":"charge.refunded","livemode":true,"data":{"object":{"object":"charge","payment_intent":"pi_1"}}}`
	good := sign(body, testSecret, now)
	_, signature, _ := strings.Cut(good, "v1=")
	event, err := ParseEvent([]byte(body), good, testSecret, now)
	if err != nil || event != (Event{ID: "evt_1", Kind: "charge.refunded", PaymentIntent: "pi_1", Live: true}) {
		t.Fatalf("event=%+v err=%v", event, err)
	}
	// During a rotation, each secret has one signature.
	if _, err := ParseEvent([]byte(body), "v0=aa,"+strings.Replace(good, "v1=", "v1=00,v1=", 1), testSecret, now); err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{
		"empty": "", "no signature": fmt.Sprintf("t=%d", now.Unix()), "no time": "v1=" + signature,
		"other secret": sign(body, "whsec_other", now), "other body": sign(body+" ", testSecret, now),
		"old": sign(body, testSecret, now.Add(-6*time.Minute)), "future": sign(body, testSecret, now.Add(6*time.Minute)),
		"test scheme": strings.Replace(good, "v1=", "v0=", 1), "two times": good + ",t=1", "not hex": fmt.Sprintf("t=%d,v1=zz", now.Unix()),
	} {
		if _, err := ParseEvent([]byte(body), header, testSecret, now); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := ParseEvent([]byte(body), sign(body, "", now), "", now); err == nil {
		t.Error("empty secret accepted")
	}
	// Another product of the same account can send an expanded payment intent.
	other := `{"id":"evt_2","type":"charge.refunded","data":{"object":{"object":"charge","payment_intent":{"id":"pi_1"}}}}`
	if event, err := ParseEvent([]byte(other), sign(other, testSecret, now), testSecret, now); err != nil || event.PaymentIntent != "" {
		t.Fatalf("event=%+v err=%v", event, err)
	}
}

func TestReversedDonateRoundsUp(t *testing.T) {
	for _, c := range []struct {
		donate           int32
		amount, reversed int64
		want             int32
	}{{1000, 1000, 0, 0}, {1000, 1000, 1, 1}, {1000, 3000, 1, 1}, {1000, 3000, 2999, 1000}, {1000, 1000, 1000, 1000},
		{1000, 1000, 5000, 1000}, {2_000_000_000, maximumAmount, maximumAmount - 1, 1_999_999_980}, {7, 990, 495, 4}} {
		if got := reversedDonate(c.donate, c.amount, c.reversed); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

func TestConfigRefusesUnsafeValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "packages.json")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const catalog = `{"version":1,"currency":"brl","packages":[{"id":"d1000","donate":1000,"amount":1000}]}`
	write(catalog)
	valid := map[string]string{"WYD_PAYMENT_DATABASE_URL": "postgres://x", "WYD_STRIPE_KEY": "rk_test_0123456789abc",
		"WYD_STRIPE_WEBHOOK_SECRET": testSecret, "WYD_PAYMENT_MODE": "test", "WYD_PAYMENT_TEST_ACCOUNTS": " Owner , tester"}
	load := func(origin string, changes ...string) error {
		values := map[string]string{}
		for key, value := range valid {
			values[key] = value
		}
		for i := 0; i < len(changes); i += 2 {
			values[changes[i]] = changes[i+1]
		}
		_, err := LoadConfig(func(key string) string { return values[key] }, origin, path)
		if err != nil {
			for _, secret := range []string{values["WYD_STRIPE_KEY"], values["WYD_STRIPE_WEBHOOK_SECRET"]} {
				if len(secret) > 8 && strings.Contains(err.Error(), secret) {
					t.Fatalf("the error shows a secret: %v", err)
				}
			}
		}
		return err
	}
	const origin = "https://example.test"
	if err := load(origin); err != nil {
		t.Fatal(err)
	}
	if err := load(origin, "WYD_PAYMENT_MODE", "live", "WYD_STRIPE_KEY", "rk_live_0123456789abc", "WYD_PAYMENT_TEST_ACCOUNTS", ""); err != nil {
		t.Fatal(err)
	}
	if err := load(origin, "WYD_STRIPE_KEY", "sk_test_0123456789abc", "WYD_STRIPE_WEBHOOK_SECRET", ""); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"live key in test mode":  load(origin, "WYD_STRIPE_KEY", "rk_live_0123456789abc"),
		"test key in live mode":  load(origin, "WYD_PAYMENT_MODE", "live"),
		"public key":             load(origin, "WYD_STRIPE_KEY", "pk_test_0123456789abc"),
		"no mode":                load(origin, "WYD_PAYMENT_MODE", ""),
		"test without accounts":  load(origin, "WYD_PAYMENT_TEST_ACCOUNTS", " , "),
		"invalid account":        load(origin, "WYD_PAYMENT_TEST_ACCOUNTS", "a b"),
		"invalid webhook secret": load(origin, "WYD_STRIPE_WEBHOOK_SECRET", "secret"),
		"no database":            load(origin, "WYD_PAYMENT_DATABASE_URL", ""),
		"HTTP origin":            load("http://example.test"),
		"origin with a path":     load(origin + "/"),
	} {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for name, text := range map[string]string{
		"empty": `{"version":1,"currency":"brl","packages":[]}`, "extra": catalog + "{}", "not Pix": strings.Replace(catalog, "brl", "usd", 1), "currency": strings.Replace(catalog, "brl", "BRL", 1),
		"unknown field": strings.Replace(catalog, `"id"`, `"price":1,"id"`, 1), "free": strings.Replace(catalog, `"amount":1000`, `"amount":0`, 1),
		"negative": strings.Replace(catalog, `"donate":1000`, `"donate":-1`, 1), "name": strings.Replace(catalog, "d1000", "D 1", 1),
		"repeated": strings.Replace(catalog, "}]", `},{"id":"d1000","donate":1,"amount":1}]`, 1), "version": strings.Replace(catalog, ":1,", ":2,", 1),
	} {
		write(text)
		if load(origin) == nil {
			t.Errorf("package file %q accepted", name)
		}
	}
}

func TestStripeErrorsAndRedirect(t *testing.T) {
	var status int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stolen" {
			t.Error("the client followed a redirect with the key")
		}
		w.Header().Set("Location", "/stolen")
		w.WriteHeader(status)
		fmt.Fprint(w, `{"error":{"type":"api_error","code":"x","message":"rk_test_secret"}}`)
	}))
	defer server.Close()
	client := NewStripe("rk_test_secret", "https://example.test")
	client.base = server.URL
	for code, want := range map[int]error{302: ErrProviderUnavailable, 400: ErrProviderRefused, 401: ErrProviderUnavailable,
		403: ErrProviderUnavailable, 404: ErrProviderRefused, 409: ErrProviderUnavailable, 429: ErrProviderUnavailable, 500: ErrProviderFailed} {
		status = code
		_, _, err := client.CreateCheckout(context.Background(), Checkout{Key: "k", OrderID: "o"})
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
	server.Close()
	if _, err := client.Payment(context.Background(), "cs_test_1"); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("no server: %v", err)
	}
	if _, err := client.Payment(context.Background(), "../refunds"); !errors.Is(err, ErrProviderRefused) {
		t.Errorf("path in a session ID: %v", err)
	}
}

// The owner approved these prices on 2026-12-24.
func TestDeployedPackages(t *testing.T) {
	raw, err := os.ReadFile("../../../../tools/deployment/vps/payment-packages.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []Package{{"d100", 100, 1000}, {"d275", 275, 2500}, {"d600", 600, 5000}}
	if catalog.Currency != "brl" || !slices.Equal(catalog.Packages, want) {
		t.Fatalf("packages = %+v", catalog)
	}
}

func TestCheckoutNamesADonation(t *testing.T) {
	for locale, want := range map[string]string{"en": "Donation to WYD (reward: 275 Donate)", "pt": "Doação ao WYD (recompensa: 275 Donate)"} {
		var name string
		var methods []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name = r.FormValue("line_items[0][price_data][product_data][name]")
			methods = r.Form["allowed_payment_method_types[]"]
			w.WriteHeader(http.StatusBadRequest)
		}))
		client := NewStripe("rk_test_1", "https://wyd.example")
		client.base = server.URL
		_, _, _ = client.CreateCheckout(context.Background(), Checkout{Key: "k", OrderID: "o", Locale: locale, Donate: 275, Amount: 2500, Currency: "brl"})
		server.Close()
		if name != want {
			t.Errorf("%s: %q", locale, name)
		}
		if !slices.Equal(methods, []string{"pix"}) {
			t.Errorf("%s: payment methods %q", locale, methods)
		}
	}
}

type countingRecorder struct{ events int }

func (r *countingRecorder) Record(context.Context, Event) (bool, error) { r.events++; return true, nil }
func (*countingRecorder) Ping(context.Context) error                    { return nil }

type slowBody struct{ entered, release chan struct{} }

func (b slowBody) Read([]byte) (int, error) {
	b.entered <- struct{}{}
	<-b.release
	return 0, io.EOF
}

// Slow strangers must not stop the events of the provider.
func TestWebhookSlowStrangersDoNotBlockValidEvents(t *testing.T) {
	recorder := &countingRecorder{}
	h, err := NewHandler(Config{Origin: "https://example.test", WebhookSecret: testSecret}, recorder)
	if err != nil {
		t.Fatal(err)
	}
	send := func(body io.Reader, signature string) int {
		r := httptest.NewRequest(http.MethodPost, "https://example.test/api/payment/v1/stripe", body)
		r.Header.Set("Stripe-Signature", signature)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	slow := slowBody{make(chan struct{}), make(chan struct{})}
	if code := send(slow, ""); code != 400 {
		t.Fatalf("unsigned body: %d", code)
	}
	done := make(chan int, 8)
	for range 8 {
		go func() { done <- send(slow, "t=1,v1=00") }()
		<-slow.entered
	}
	body := `{"id":"evt_1","type":"charge.refunded","data":{"object":{"object":"charge","payment_intent":"pi_1"}}}`
	if code := send(strings.NewReader(body), sign(body, testSecret, time.Now())); code != 200 || recorder.events != 1 {
		t.Fatalf("valid event: code=%d recorded=%d", code, recorder.events)
	}
	close(slow.release)
	for range 8 {
		if code := <-done; code != 400 {
			t.Fatalf("invalid signature: %d", code)
		}
	}
}
