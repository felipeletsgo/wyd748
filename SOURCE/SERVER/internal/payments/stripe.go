package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	stripeAPI            = "https://api.stripe.com"
	stripeVersion        = "2026-12-16.endive" // the account default can change
	stripeApplication    = "wyd"               // other projects use the same account
	stripeCheckoutHost   = "checkout.stripe.com"
	stripeResponseLimit  = 1 << 20
	stripeSignatureLimit = 5 * time.Minute
)

var (
	// ErrProviderRefused means that the provider will never accept this request.
	ErrProviderRefused = errors.New("payments: the provider refused the request")
	// ErrProviderFailed means that the provider saved a failure under the
	// idempotency key. Only a new key can succeed.
	ErrProviderFailed = errors.New("payments: the provider failed")
	// ErrProviderUnavailable means that the same request can succeed later.
	ErrProviderUnavailable = errors.New("payments: the provider is unavailable")
)

// Checkout is a request for a hosted payment page. The same Key must always
// have the same content.
type Checkout struct {
	Key, OrderID, Account, Locale, Currency string
	Donate                                  int32
	Amount                                  int64
	Expires                                 time.Time
}

// Payment is the present state of one checkout at the provider.
type Payment struct {
	SessionID, OrderID, PaymentIntent, Currency string
	Status                                      string // open, complete or expired
	Paid, Live                                  bool
	Amount                                      int64
	// Reversed is the amount of refunds and disputes.
	Reversed int64
	// Problem explains a state that needs a person.
	Problem string
}

type Provider interface {
	CreateCheckout(context.Context, Checkout) (session, pageURL string, err error)
	Payment(ctx context.Context, session string) (Payment, error)
}

// Stripe is a minimal client of the four calls that this server needs.
type Stripe struct {
	key, origin, base string
	client            *http.Client
}

func NewStripe(key, origin string) *Stripe {
	return &Stripe{key: key, origin: origin, base: stripeAPI, client: &http.Client{
		Timeout: 20 * time.Second,
		// A redirect could send the key to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (s *Stripe) call(ctx context.Context, method, path string, values url.Values, key string, out any) error {
	target, body := s.base+path, io.Reader(nil)
	if method == http.MethodPost {
		body = strings.NewReader(values.Encode())
	} else if len(values) != 0 {
		target += "?" + values.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return ErrProviderUnavailable
	}
	request.Header.Set("Authorization", "Bearer "+s.key)
	request.Header.Set("Stripe-Version", stripeVersion)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: no answer", ErrProviderUnavailable)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, stripeResponseLimit+1))
	if err != nil || len(raw) > stripeResponseLimit {
		return fmt.Errorf("%w: incomplete answer", ErrProviderUnavailable)
	}
	if response.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%w: unreadable answer", ErrProviderUnavailable)
		}
		return nil
	}
	// Keep only the codes. A message can repeat a part of the request.
	var failure struct {
		Error struct{ Type, Code, Param string }
	}
	_ = json.Unmarshal(raw, &failure)
	kind := ErrProviderUnavailable
	switch {
	case response.StatusCode >= 500:
		kind = ErrProviderFailed
	case response.StatusCode == http.StatusBadRequest, response.StatusCode == http.StatusPaymentRequired,
		response.StatusCode == http.StatusNotFound:
		kind = ErrProviderRefused
	}
	return fmt.Errorf("%w: HTTP %d type=%.40q code=%.60q param=%.60q", kind, response.StatusCode,
		failure.Error.Type, failure.Error.Code, failure.Error.Param)
}

func (s *Stripe) CreateCheckout(ctx context.Context, c Checkout) (string, string, error) {
	back, locale := s.origin+"/donate/?order="+c.OrderID, "en"
	if c.Locale == "pt" {
		back, locale = s.origin+"/pt/donate/?order="+c.OrderID, "pt-BR"
	}
	values := url.Values{
		"mode":                  {"payment"},
		"client_reference_id":   {c.OrderID},
		"metadata[application]": {stripeApplication},
		"payment_intent_data[metadata][application]":    {stripeApplication},
		"allowed_payment_method_types[]":                {"card", "pix"},
		"metadata[wyd_order]":                           {c.OrderID},
		"payment_intent_data[metadata][wyd_order]":      {c.OrderID},
		"payment_intent_data[description]":              {fmt.Sprintf("WYD %d Donate, account %s", c.Donate, c.Account)},
		"line_items[0][quantity]":                       {"1"},
		"line_items[0][price_data][currency]":           {c.Currency},
		"line_items[0][price_data][unit_amount]":        {strconv.FormatInt(c.Amount, 10)},
		"line_items[0][price_data][product_data][name]": {fmt.Sprintf("WYD %d Donate", c.Donate)},
		"adaptive_pricing[enabled]":                     {"false"}, // the amount must stay the amount of the order
		"locale":                                        {locale},
		"success_url":                                   {back},
		"cancel_url":                                    {back},
		"expires_at":                                    {strconv.FormatInt(c.Expires.Unix(), 10)},
	}
	var session struct {
		ID, URL string
	}
	if err := s.call(ctx, http.MethodPost, "/v1/checkout/sessions", values, c.Key, &session); err != nil {
		return "", "", err
	}
	page, err := url.Parse(session.URL)
	if err != nil || page.Scheme != "https" || page.Host != stripeCheckoutHost || !validProviderID(session.ID, "cs_") {
		return "", "", fmt.Errorf("%w: unexpected checkout address", ErrProviderRefused)
	}
	return session.ID, session.URL, nil
}

func validProviderID(id, prefix string) bool {
	return strings.HasPrefix(id, prefix) && len(id) <= 255 && strings.IndexFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
	}) < 0
}

func (s *Stripe) Payment(ctx context.Context, session string) (Payment, error) {
	if !validProviderID(session, "cs_") {
		return Payment{}, ErrProviderRefused
	}
	var answer struct {
		ID                string
		ClientReferenceID string `json:"client_reference_id"`
		Metadata          struct{ Application string }
		Status            string
		PaymentStatus     string `json:"payment_status"`
		AmountTotal       int64  `json:"amount_total"`
		Currency          string
		Livemode          bool
		PaymentIntent     *struct {
			ID           string
			LatestCharge *struct {
				Currency       string
				AmountCaptured int64 `json:"amount_captured"`
				AmountRefunded int64 `json:"amount_refunded"`
				Refunded       bool
				Disputed       bool
			} `json:"latest_charge"`
		} `json:"payment_intent"`
	}
	if err := s.call(ctx, http.MethodGet, "/v1/checkout/sessions/"+session,
		url.Values{"expand[]": {"payment_intent.latest_charge"}}, "", &answer); err != nil {
		return Payment{}, err
	}
	payment := Payment{SessionID: answer.ID, OrderID: answer.ClientReferenceID, Currency: answer.Currency,
		Status: answer.Status, Paid: answer.PaymentStatus == "paid", Live: answer.Livemode, Amount: answer.AmountTotal}
	if answer.Metadata.Application != stripeApplication {
		payment.Problem = "the checkout belongs to another application"
		return payment, nil
	}
	if answer.PaymentIntent != nil {
		payment.PaymentIntent = answer.PaymentIntent.ID
	}
	if !payment.Paid {
		return payment, nil
	}
	if answer.PaymentIntent == nil || answer.PaymentIntent.LatestCharge == nil || !validProviderID(payment.PaymentIntent, "pi_") {
		payment.Problem = "paid without a charge"
		return payment, nil
	}
	charge := answer.PaymentIntent.LatestCharge
	if charge.AmountCaptured != payment.Amount || charge.Currency != payment.Currency {
		payment.Problem = "the charge has another amount or currency"
		return payment, nil
	}
	if charge.Refunded || charge.AmountRefunded != 0 {
		if err := s.reversals(ctx, "/v1/refunds", &payment, map[string]bool{
			"succeeded": true, "pending": true, "requires_action": true, "failed": false, "canceled": false}); err != nil {
			return Payment{}, err
		}
	}
	if charge.Disputed {
		// The provider withdraws the money when a dispute starts. An inquiry
		// (warning) withdraws nothing. A prevented dispute ends with a refund.
		if err := s.reversals(ctx, "/v1/disputes", &payment, map[string]bool{
			"needs_response": true, "under_review": true, "lost": true, "appeal_needs_response": true, "appeal_under_review": true,
			"won": false, "prevented": false, "warning_needs_response": false, "warning_under_review": false, "warning_closed": false}); err != nil {
			return Payment{}, err
		}
	}
	return payment, nil
}

// reversals adds the amount of each entry whose status counts.
func (s *Stripe) reversals(ctx context.Context, path string, payment *Payment, counts map[string]bool) error {
	var list struct {
		HasMore bool `json:"has_more"`
		Data    []struct {
			Amount           int64
			Currency, Status string
		}
	}
	if err := s.call(ctx, http.MethodGet, path, url.Values{"payment_intent": {payment.PaymentIntent}, "limit": {"100"}}, "", &list); err != nil {
		return err
	}
	if list.HasMore {
		payment.Problem = "too many refunds or disputes"
	}
	for _, entry := range list.Data {
		counted, known := counts[entry.Status]
		if !known || entry.Currency != payment.Currency || entry.Amount < 0 || entry.Amount > maximumAmount {
			payment.Problem = "unknown refund or dispute"
			continue
		}
		if counted {
			payment.Reversed += entry.Amount
		}
	}
	return nil
}

// Event is the part of a webhook that this server uses.
type Event struct {
	ID, Kind, OrderID, SessionID, PaymentIntent string
	Live                                        bool
}

// ParseEvent verifies the signature of the unchanged body before it reads it.
func ParseEvent(body []byte, header, secret string, now time.Time) (Event, error) {
	if !validSignature(body, header, secret, now) {
		return Event{}, errors.New("payments: invalid webhook signature")
	}
	var raw struct {
		ID, Type string
		Livemode bool
		Data     struct {
			Object struct {
				Object, ID        string
				ClientReferenceID string `json:"client_reference_id"`
				Metadata          struct{ Application string }
				PaymentIntent     json.RawMessage `json:"payment_intent"`
			}
		}
	}
	if err := json.Unmarshal(body, &raw); err != nil || raw.ID == "" || len(raw.ID) > 255 || raw.Type == "" || len(raw.Type) > 100 {
		return Event{}, errors.New("payments: unreadable webhook event")
	}
	event := Event{ID: raw.ID, Kind: raw.Type, Live: raw.Livemode}
	switch raw.Data.Object.Object {
	case "checkout.session":
		if raw.Data.Object.Metadata.Application != stripeApplication {
			break // another project of the same provider account
		}
		event.OrderID = raw.Data.Object.ClientReferenceID
		if validProviderID(raw.Data.Object.ID, "cs_") {
			event.SessionID = raw.Data.Object.ID
		}
	case "charge", "refund", "dispute":
		_ = json.Unmarshal(raw.Data.Object.PaymentIntent, &event.PaymentIntent)
	}
	return event, nil
}

func validSignature(body []byte, header, secret string, now time.Time) bool {
	var stamp string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch name {
		case "t":
			if stamp != "" {
				return false
			}
			stamp = value
		case "v1": // several during the rotation of the secret
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || len(signatures) > 10 || secret == "" {
		return false
	}
	if age := now.Sub(time.Unix(seconds, 0)); age > stripeSignatureLimit || age < -stripeSignatureLimit {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	for _, signature := range signatures {
		if got, err := hex.DecodeString(signature); err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}
