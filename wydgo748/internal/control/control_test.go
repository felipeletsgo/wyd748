package control

import (
	"context"
	"encoding/json"
	"errors"
	"expvar"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type sourceFunc func(context.Context, Query) (Overview, error)

func (f sourceFunc) Overview(c context.Context, q Query) (Overview, error) { return f(c, q) }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

type failingReadCloser struct{}

func (failingReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingReadCloser) Close() error             { return nil }

func TestPrivateContract(t *testing.T) {
	key := strings.Repeat("k", 32)
	setExpvarInt("postgres_async_queue_depth", 7)
	setExpvarInt("postgres_async_failures_total", 8)
	setExpvarInt("world_panics_total", 9)
	calls := 0
	h, _ := NewHandler(sourceFunc(func(_ context.Context, q Query) (Overview, error) {
		calls++
		return Overview{Version: 1, AsOf: time.Now().UTC(), Players: []Player{{
			UID: "uid", Name: "Knight", Account: "account", Class: 2, Level: 320,
			HP: 1250, MaxHP: 1500, MP: 650, MaxMP: 800, GuildID: 19, GuildRank: 3,
			SessionID: 77, PartySize: 2, X: 2107, Y: 2089,
		}}, Offset: q.Offset}, nil
	}), key)
	s := httptest.NewServer(h)
	defer s.Close()
	r, _ := http.Get(s.URL + "/v1/overview")
	if r.StatusCode != 401 {
		t.Fatal(r.Status)
	}
	r.Body.Close()
	if calls != 0 {
		t.Fatal("unauthenticated query reached source")
	}
	c, err := NewClient(s.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Overview(context.Background(), "staff", Query{Offset: 50})
	if err != nil || got.Offset != 50 || len(got.Players) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Diagnostics.Version != 1 || got.Diagnostics.AsOf.IsZero() || got.Diagnostics.PostgresQueueDepth != 7 || got.Diagnostics.PersistenceFailures != 8 || got.Diagnostics.Panics != 9 {
		t.Fatalf("diagnostics contract: %+v", got.Diagnostics)
	}
	p := got.Players[0]
	if p.HP != 1250 || p.MaxHP != 1500 || p.MP != 650 || p.MaxMP != 800 || p.GuildID != 19 || p.GuildRank != 3 || p.SessionID != 77 || p.PartySize != 2 || p.X != 2107 || p.Y != 2089 {
		t.Fatalf("live player contract: %+v", p)
	}
	if _, err = c.Overview(context.Background(), "staff", Query{}); err != ErrBusy {
		t.Fatalf("rate limit: %v", err)
	}
}

func setExpvarInt(name string, value int64) {
	v := expvar.Get(name)
	metric, ok := v.(*expvar.Int)
	if !ok {
		metric = expvar.NewInt(name)
	}
	metric.Set(value)
}

func TestAddressAndQueryRejections(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "127.0.0.1:nope", "127.0.0.1:65536", "0.0.0.0:8081", "localhost:8081", "192.168.1.2:8081", "127.0.0.1:0"} {
		if LoopbackAddress(addr) == nil {
			t.Fatal(addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8081", "[::1]:8081"} {
		if err := LoopbackAddress(addr); err != nil {
			t.Fatalf("valid loopback %q rejected: %v", addr, err)
		}
	}
	for _, base := range []string{"%", "https://127.0.0.1:8081", "http://localhost:8081", "http://127.0.0.1:8081/path", "http://user@127.0.0.1:8081", "http://127.0.0.1:8081?foo", "http://127.0.0.1:8081#fragment"} {
		if _, err := NewClient(base, strings.Repeat("k", 32)); err == nil {
			t.Fatal(base)
		}
	}
	if _, err := NewClient("http://127.0.0.1:8081", strings.Repeat("k", 31)); err == nil {
		t.Fatal("short client token accepted")
	}
	for _, offset := range []string{"invalid", "-1", "10001"} {
		if _, err := ParseQuery(map[string][]string{"offset": {offset}}); err == nil {
			t.Fatalf("invalid offset %q accepted", offset)
		}
	}
	if got, err := ParseQuery(map[string][]string{"offset": {"10000"}}); err != nil || got.Offset != 10000 {
		t.Fatalf("maximum offset=%+v error=%v", got, err)
	}
	if _, err := ParseQuery(map[string][]string{"search": {strings.Repeat("á", 48)}}); err != nil {
		t.Fatalf("48 Unicode characters rejected: %v", err)
	}
	if _, err := ParseQuery(map[string][]string{"search": {strings.Repeat("á", 49)}}); err == nil {
		t.Fatal("49 Unicode characters accepted")
	}
}

func TestControlHandlerRejectsInvalidCredentials(t *testing.T) {
	calls := 0
	h, err := NewHandler(sourceFunc(func(context.Context, Query) (Overview, error) {
		calls++
		return Overview{}, nil
	}), strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h)
	defer s.Close()
	for _, tc := range []struct {
		name  string
		token string
		actor string
	}{
		{"wrong token", strings.Repeat("x", 32), "staff"},
		{"missing actor", strings.Repeat("k", 32), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, s.URL+"/v1/overview", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("X-WYD-Actor", tc.actor)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || calls != 0 {
				t.Fatalf("status=%d source calls=%d", resp.StatusCode, calls)
			}
		})
	}
}

func TestControlHandlerRejectsBadRequestsAndUnavailableSource(t *testing.T) {
	if _, err := NewHandler(nil, strings.Repeat("k", 32)); err == nil {
		t.Fatal("nil source accepted")
	}
	if _, err := NewHandler(sourceFunc(func(context.Context, Query) (Overview, error) { return Overview{}, nil }), strings.Repeat("k", 31)); err == nil {
		t.Fatal("short handler token accepted")
	}

	calls := 0
	h, err := NewHandler(sourceFunc(func(context.Context, Query) (Overview, error) {
		calls++
		return Overview{}, errors.New("world unavailable")
	}), strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h)
	defer s.Close()
	request := func(target string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, s.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+strings.Repeat("k", 32))
		req.Header.Set("X-WYD-Actor", "staff")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	badQuery := request("/v1/overview?minLevel=invalid")
	badQuery.Body.Close()
	if badQuery.StatusCode != http.StatusBadRequest || calls != 0 {
		t.Fatalf("invalid query status=%d calls=%d", badQuery.StatusCode, calls)
	}
	unavailable := request("/v1/overview")
	unavailable.Body.Close()
	if unavailable.StatusCode != http.StatusServiceUnavailable || calls != 1 {
		t.Fatalf("source failure status=%d calls=%d", unavailable.StatusCode, calls)
	}
}

func TestControlClientOverviewResponseBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	validBody, err := json.Marshal(Overview{Version: 1, AsOf: now, Diagnostics: Diagnostics{Version: 1, AsOf: now}})
	if err != nil {
		t.Fatal(err)
	}
	responseTransport := func(status int, body io.ReadCloser) http.RoundTripper {
		return roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: body}, nil
		})
	}
	for _, tc := range []struct {
		name        string
		base        string
		transport   http.RoundTripper
		wantBusy    bool
		wantSuccess bool
	}{
		{"invalid request URL", "%", nil, false, false},
		{"transport failure", "http://127.0.0.1:1", roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("dial failed") }), false, false},
		{"busy response", "http://127.0.0.1:1", responseTransport(http.StatusTooManyRequests, io.NopCloser(strings.NewReader("busy"))), true, false},
		{"server response", "http://127.0.0.1:1", responseTransport(http.StatusServiceUnavailable, io.NopCloser(strings.NewReader("offline"))), false, false},
		{"body read failure", "http://127.0.0.1:1", responseTransport(http.StatusOK, failingReadCloser{}), false, false},
		{"oversized body", "http://127.0.0.1:1", responseTransport(http.StatusOK, io.NopCloser(strings.NewReader(strings.Repeat("x", 128*1024+1)))), false, false},
		{"invalid JSON", "http://127.0.0.1:1", responseTransport(http.StatusOK, io.NopCloser(strings.NewReader("{"))), false, false},
		{"invalid contract", "http://127.0.0.1:1", responseTransport(http.StatusOK, io.NopCloser(strings.NewReader(`{"version":2}`))), false, false},
		{"valid contract", "http://127.0.0.1:1", responseTransport(http.StatusOK, io.NopCloser(strings.NewReader(string(validBody)))), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &Client{base: tc.base, token: strings.Repeat("k", 32)}
			if tc.transport != nil {
				client.http = &http.Client{Transport: tc.transport}
			}
			got, err := client.Overview(context.Background(), "staff", Query{})
			if tc.wantBusy {
				if err != ErrBusy {
					t.Fatalf("error=%v, want ErrBusy", err)
				}
				return
			}
			if tc.wantSuccess {
				if err != nil || got.Version != 1 {
					t.Fatalf("overview=%+v error=%v", got, err)
				}
				return
			}
			if err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect with secret") }))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer s.Close()
	c, _ := NewClient(s.URL, strings.Repeat("k", 32))
	if _, err := c.Overview(context.Background(), "staff", Query{}); err == nil {
		t.Fatal("redirect accepted")
	}
}
