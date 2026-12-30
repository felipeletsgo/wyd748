package authlimit

import (
	"net/http"
	"net/netip"
	"strings"
)

// PeerAddress returns the address of the visitor. It reads X-Forwarded-For only
// when a trusted proxy sent the request, and it returns the address closest to
// the server that is not a trusted proxy.
func PeerAddress(r *http.Request, trusted func(netip.Addr) bool) string {
	remote, ok := remoteAddress(r.RemoteAddr)
	if !ok {
		return "unknown"
	}
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if forwarded == "" || !trusted(remote) {
		return remote.String()
	}
	parts := strings.Split(forwarded, ",")
	current := remote
	for i := len(parts) - 1; i >= 0; i-- {
		candidate, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			return remote.String()
		}
		current = candidate.Unmap()
		if !trusted(current) {
			break
		}
	}
	return current.String()
}

func remoteAddress(address string) (netip.Addr, bool) {
	if withPort, err := netip.ParseAddrPort(address); err == nil {
		return withPort.Addr().Unmap(), true
	}
	addr, err := netip.ParseAddr(address)
	return addr.Unmap(), err == nil
}

// Network groups the visitors of one network for a quota: one IPv4 address or
// one IPv6 /64.
func Network(peer string) string {
	ip, err := netip.ParseAddr(peer)
	if err != nil {
		return "unknown"
	}
	ip = ip.WithZone("").Unmap()
	if ip.Is4() {
		return ip.String()
	}
	return netip.PrefixFrom(ip, 64).Masked().String()
}
