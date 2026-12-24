package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"expvar"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Alert delivery (DOCS/server/operations.md, "Economy audit and alerts").
// One HTTPS webhook receives a short JSON object. The text never names an
// account, an address or a secret, because the receiver is another company.

const (
	alertQueueSize = 32
	alertTimeout   = 10 * time.Second
	alertRepeat    = 24 * time.Hour
)

var metricAlerts = expvar.NewMap("alerts_total")

type alertMessage struct {
	Text    string    `json:"text"`
	Alert   string    `json:"alert"`
	Channel byte      `json:"channel"`
	New     int       `json:"new"`
	Total   int       `json:"total"`
	Time    time.Time `json:"time"`

	keys []string
}

// alerter sends alerts in the background. A nil alerter only drops them.
type alerter struct {
	url     string
	topic   string // not empty for ntfy.sh
	channel byte
	client  *http.Client
	now     func() time.Time
	retries []time.Duration // wait before each new attempt
	queue   chan alertMessage

	mu     sync.Mutex
	sent   map[string]time.Time
	failed map[string]bool // alerts that no attempt delivered

	portuguese bool
}

// newAlerter returns nil for an empty address, which disables alerts. The
// error never contains the address: its path can hold a token.
func newAlerter(address string, channel byte) (*alerter, error) {
	if address == "" {
		return nil, nil
	}
	target, err := url.Parse(address)
	if err != nil || target.Scheme != "https" || target.Host == "" {
		return nil, errors.New("the alert webhook must be an https URL")
	}
	if strings.EqualFold(target.Hostname(), ntfyHost) && (target.User != nil || target.RawQuery != "") {
		return nil, errors.New("an ntfy.sh address must have no user, password or parameters")
	}
	topic := ""
	if root, name, ok := ntfyTopic(target); ok {
		address, topic = root, name
	} else if strings.EqualFold(target.Hostname(), ntfyHost) {
		return nil, errors.New("an ntfy.sh address must have the form https://ntfy.sh/topic")
	}
	return &alerter{url: address, topic: topic, channel: channel, now: time.Now, queue: make(chan alertMessage, alertQueueSize),
		sent: make(map[string]time.Time), failed: make(map[string]bool), retries: []time.Duration{5 * time.Second, 30 * time.Second}, client: &http.Client{Timeout: alertTimeout,
			// A redirect could send the alert to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// notify queues one alert for the keys that it did not send in the last day.
// keys identify each finding, and total counts all of them. It never blocks. It
// reports whether an alert is in the queue.
func (a *alerter) notify(kind string, keys []string, total int) bool {
	if a == nil || len(keys) == 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for key, at := range a.sent {
		if now.Sub(at) >= alertRepeat {
			delete(a.sent, key)
		}
	}
	message := alertMessage{Alert: kind, Channel: a.channel, Total: total, Time: now.UTC()}
	for _, key := range keys {
		key = kind + "\x00" + key
		if _, repeated := a.sent[key]; !repeated {
			a.sent[key] = now
			message.keys = append(message.keys, key)
		}
	}
	if message.New = len(message.keys); message.New == 0 {
		metricAlerts.Add("suppressed", 1)
		return false
	}
	message.Text = fmt.Sprintf("WYD-Go channel %d: %s, %d new, %d total. Read the server log and the alert table in operations.md.",
		a.channel, kind, message.New, total)
	select {
	case a.queue <- message:
		delete(a.failed, kind)
		return true
	default:
		metricAlerts.Add("dropped", 1)
		log.Printf("ERROR: alert %s dropped: the queue is full", kind)
		a.forget(message.keys)
		return false
	}
}

// undelivered reports that the last alert of this kind did not arrive.
func (a *alerter) undelivered(kind string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.failed[kind]
}

// forget permits the next notify to repeat keys that did not arrive. The
// caller holds mu.
func (a *alerter) forget(keys []string) {
	for _, key := range keys {
		delete(a.sent, key)
	}
}

func (a *alerter) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case message := <-a.queue:
			a.deliver(ctx, message)
		}
	}
}

func (a *alerter) deliver(ctx context.Context, message alertMessage) {
	body, _ := json.Marshal(message)
	if a.topic != "" {
		body = ntfyBody(a.topic, message, a.portuguese)
	}
	var failure string
	for attempt := 0; ; attempt++ {
		if failure = a.post(ctx, body); failure == "" {
			metricAlerts.Add("sent", 1)
			a.mu.Lock()
			delete(a.failed, message.Alert) // This total includes the events of a lost alert.
			a.mu.Unlock()
			return
		}
		if attempt == len(a.retries) {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.retries[attempt]):
		}
	}
	metricAlerts.Add("failed", 1)
	log.Printf("ERROR: alert %s not delivered: %s", message.Alert, failure)
	a.mu.Lock()
	a.forget(message.keys)
	a.failed[message.Alert] = true
	a.mu.Unlock()
}

// post returns the failure in words. An http.Client error contains the URL and
// the address of the receiver, so the log never shows it.
func (a *alerter) post(ctx context.Context, body []byte) string {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(body))
	if err != nil {
		return "invalid request"
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := a.client.Do(request)
	var timeout interface{ Timeout() bool }
	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case err != nil:
		return "connection failed"
	}
	response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Sprintf("HTTP status %d", response.StatusCode)
	}
	return ""
}
