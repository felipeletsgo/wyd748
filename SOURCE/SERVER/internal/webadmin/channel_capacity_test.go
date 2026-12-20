package webadmin

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChannelCapacityPublicRoute(t *testing.T) {
	cfg := minimalHandlerConfig()
	cfg.ChannelStatus = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("capacity")) })
	h, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", cfg.Origin+"/api/v1/channel-status", nil))
	if w.Code != 200 || w.Body.String() != "capacity" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("route %d %q", w.Code, w.Body.String())
	}
}
