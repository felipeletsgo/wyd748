package webadmin

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

func TestOverviewReportsStaffReloadAndCapabilityFailures(t *testing.T) {
	t.Run("staff reload", func(t *testing.T) {
		h, entries, _, _ := newTestHandler(t)
		cookie, _, _ := loginTest(t, h)
		calls := 0
		h.cfg.Staff = func() (map[string]Staff, error) {
			calls++
			if calls == 2 {
				return nil, errors.New("staff reload failed")
			}
			return entries, nil
		}
		response := request(h, "GET", "/api/v1/staff/overview", "", cookie, "")
		if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "staff_unavailable") {
			t.Fatalf("overview staff reload: %d %s", response.Code, response.Body.String())
		}
	})

	t.Run("missing players capability", func(t *testing.T) {
		h, entries, _, _ := newTestHandler(t)
		entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
		cookie, _, _ := loginTest(t, h)
		response := request(h, "GET", "/api/v1/staff/overview", "", cookie, "")
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "capability_required") {
			t.Fatalf("overview permission: %d %s", response.Code, response.Body.String())
		}
	})
}

func TestPeerHandlesMalformedAndFullyTrustedForwardingChains(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	r := http.Request{}
	r.RemoteAddr = "invalid remote"
	if got := h.peer(&r); got != "unknown" {
		t.Fatalf("invalid remote peer = %q", got)
	}
	r.RemoteAddr = "127.0.0.1:1234"
	h.trustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("203.0.113.0/24")}
	if got := h.peer(&r); got != "127.0.0.1" {
		t.Fatalf("trusted proxy without forwarding header = %q", got)
	}
	r.Header = make(http.Header)
	r.Header.Set("X-Forwarded-For", "malformed")
	if got := h.peer(&r); got != "127.0.0.1" {
		t.Fatalf("malformed forwarding header = %q", got)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.8, 203.0.113.9")
	if got := h.peer(&r); got != "203.0.113.8" {
		t.Fatalf("fully trusted forwarding chain = %q", got)
	}
}
