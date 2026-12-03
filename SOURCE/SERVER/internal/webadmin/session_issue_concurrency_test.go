package webadmin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type stalledSessionResponse struct {
	*httptest.ResponseRecorder
	started chan struct{}
	release chan struct{}
}

func (w stalledSessionResponse) Write(p []byte) (int, error) {
	close(w.started)
	<-w.release
	return w.ResponseRecorder.Write(p)
}

func TestSessionIssuanceLetsStaffRecheckProgress(t *testing.T) {
	for _, login := range []bool{false, true} {
		name := "anonymous"
		if login {
			name = "login"
		}
		t.Run(name, func(t *testing.T) {
			h, entries, _, _ := newTestHandler(t)
			entries["monitor"] = entries["operator"]
			monitor := httptest.NewRequest(http.MethodGet, "https://admin.test/api/v1/auth/session", nil)
			monitor.RemoteAddr = "127.0.0.1:1234"
			stored := httptest.NewRecorder()
			if !h.issue(stored, monitor, [32]byte{}, session{Actor: "monitor", StaffFingerprint: entries["monitor"].fingerprint()}) {
				t.Fatal("monitor session was not issued")
			}
			monitor.AddCookie(stored.Result().Cookies()[0])
			key, current, err := h.readSession(monitor)
			if err != nil {
				t.Fatal(err)
			}
			recheck := h.recheck(key, current, current.Peer, StatusCapability)

			r := httptest.NewRequest(http.MethodGet, "https://admin.test/api/v1/auth/session", nil)
			expectedReads := int32(0)
			if login {
				anon := request(h, http.MethodGet, "/api/v1/auth/session", "", nil, "")
				r = httptest.NewRequest(http.MethodPost, "https://admin.test/api/v1/auth/login", strings.NewReader(
					`{"username":"operator","password":"TestPass10","adminPin":"`+testAdminPIN+`","turnstileToken":"test-token"}`))
				r.AddCookie(anon.Result().Cookies()[0])
				r.Header.Set("X-CSRF-Token", readTestSession(t, anon).CSRF)
				r.Header.Set("Content-Type", "application/json")
				expectedReads = 1
			}
			r.RemoteAddr = "127.0.0.1:1234"
			r.Header.Set("Origin", "https://admin.test")
			var staffReads atomic.Int32
			h.cfg.Staff = func() (map[string]Staff, error) {
				staffReads.Add(1)
				return entries, nil
			}
			w := stalledSessionResponse{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
			served := make(chan struct{})
			go func() {
				defer close(served)
				h.ServeHTTP(w, r)
			}()
			defer func() {
				close(w.release)
				<-served
				if login {
					var dto struct {
						Capabilities []string `json:"capabilities"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &dto); err != nil || !slices.Equal(dto.Capabilities, entries["operator"].Capabilities) {
						t.Errorf("login did not return the validated capabilities: %v, %v", dto.Capabilities, err)
					}
				}
			}()
			select {
			case <-w.started:
			case <-time.After(5 * time.Second):
				t.Fatal("session response did not reach the writer")
			}
			if reads := staffReads.Load(); reads != expectedReads {
				t.Errorf("staff reads before response: got %d, want %d", reads, expectedReads)
			}
			checked := make(chan bool, 1)
			start := time.Now()
			go func() { checked <- recheck() }()
			const window = 250 * time.Millisecond
			select {
			case allowed := <-checked:
				if !allowed {
					t.Error("unrelated staff session lost authorization")
				}
				t.Logf("staff recheck completed in %v while response was stalled", time.Since(start))
			case <-time.After(window):
				t.Errorf("staff recheck still waiting after %v with the response stalled", window)
			}
		})
	}
}
