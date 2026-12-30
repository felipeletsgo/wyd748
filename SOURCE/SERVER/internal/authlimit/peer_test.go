package authlimit_test

import (
	"net/http"
	"net/netip"
	"testing"

	"wydgo/internal/authlimit"
)

func TestPeerAddressTrustsOnlyTheProxyChain(t *testing.T) {
	loopback := func(addr netip.Addr) bool { return addr.IsLoopback() }
	none := func(netip.Addr) bool { return false }
	for _, tc := range []struct {
		name, remote, want string
		forwarded          []string
		trusted            func(netip.Addr) bool
	}{
		{name: "address and port", remote: "192.0.2.7:80", want: "192.0.2.7", trusted: none},
		{name: "address only", remote: "::1", want: "::1", trusted: none},
		{name: "mapped IPv4", remote: "[::ffff:192.0.2.7]:80", want: "192.0.2.7", trusted: none},
		{name: "invalid", remote: "invalid", want: "unknown", trusted: loopback},
		{name: "header without proxy", remote: "192.0.2.7:80", forwarded: []string{"203.0.113.9"}, want: "192.0.2.7", trusted: loopback},
		{name: "proxy disabled", remote: "127.0.0.1:80", forwarded: []string{"203.0.113.9"}, want: "127.0.0.1", trusted: none},
		{name: "proxy without header", remote: "127.0.0.1:80", want: "127.0.0.1", trusted: loopback},
		{name: "forged first entry", remote: "127.0.0.1:80", forwarded: []string{"198.51.100.1, 203.0.113.9"}, want: "203.0.113.9", trusted: loopback},
		{name: "repeated header", remote: "127.0.0.1:80", forwarded: []string{"198.51.100.1", "203.0.113.9, 127.0.0.1"}, want: "203.0.113.9", trusted: loopback},
		{name: "malformed entry", remote: "127.0.0.1:80", forwarded: []string{"203.0.113.9, x"}, want: "127.0.0.1", trusted: loopback},
		{name: "only proxies", remote: "127.0.0.1:80", forwarded: []string{"127.0.0.2, 127.0.0.3"}, want: "127.0.0.2", trusted: loopback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: tc.remote, Header: http.Header{"X-Forwarded-For": tc.forwarded}}
			if got := authlimit.PeerAddress(r, tc.trusted); got != tc.want {
				t.Fatalf("address=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestNetworkGroupsAddresses(t *testing.T) {
	for peer, want := range map[string]string{
		"192.0.2.7": "192.0.2.7", "::ffff:192.0.2.7": "192.0.2.7", "2001:db8::1": "2001:db8::/64",
		"fe80::1%eth0": "fe80::/64", "unknown": "unknown", "": "unknown",
	} {
		if got := authlimit.Network(peer); got != want {
			t.Errorf("network(%q)=%q, want %q", peer, got, want)
		}
	}
}
