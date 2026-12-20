package net

import (
	"errors"
	"log"
	stdnet "net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var connSeq atomic.Int64

const defaultOutputQueueSize = 256

// A moving player needs four scene packets. Keep one slot for control traffic.
const minOutputQueueSize = 5

// ListenerConfig holds only operational transport protections. Gameplay and
// authentication rules stay in the World.
type ListenerConfig struct {
	OnCapacityReady func(read func() (int, int))
	OutputQueueSize int
	// OutputQueueBytes bounds retained output bytes; zero uses the default.
	OutputQueueBytes     int
	OutputBatchWindow    time.Duration // Optional burst-only coalescing delay.
	MaxConnections       int
	MaxConnectionsPerIP  int
	HandshakeTimeout     time.Duration
	SessionIdleTimeout   time.Duration // Legacy name: absolute pre-auth limit only.
	FrameReadTimeout     time.Duration
	InboundPacketsPerSec int
	InboundBytesPerSec   int
	// TCP failure detection (tcp_options.go). Zero keeps the Go and OS
	// defaults for that option.
	KeepAliveIdle     time.Duration
	KeepAliveInterval time.Duration
	KeepAliveCount    int
	TCPUserTimeout    time.Duration
}

type connectionLimiter struct {
	mu        sync.Mutex
	total     int
	perOrigin map[string]int
	maxTotal  int
	maxPerIP  int
}

func newConnectionLimiter(maxTotal, maxPerIP int) *connectionLimiter {
	return &connectionLimiter{perOrigin: make(map[string]int), maxTotal: maxTotal, maxPerIP: maxPerIP}
}

func (l *connectionLimiter) capacity() (int, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total, l.maxTotal
}

func (l *connectionLimiter) acquire(origin string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.maxTotal > 0 && l.total >= l.maxTotal {
		metricConnectionsRefused.Add("total_limit", 1)
		return false
	}
	if l.maxPerIP > 0 && l.perOrigin[origin] >= l.maxPerIP {
		metricConnectionsRefused.Add("origin_limit", 1)
		return false
	}
	l.total++
	l.perOrigin[origin]++
	return true
}

func (l *connectionLimiter) release(origin string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total > 0 {
		l.total--
	}
	if l.perOrigin[origin] <= 1 {
		delete(l.perOrigin, origin)
	} else {
		l.perOrigin[origin]--
	}
}

// ParseOriginIP canonicalizes only the IP observed on the socket. Fields
// declared by the client never take part in this operational identity.
func ParseOriginIP(ip string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// OriginLimitKey groups IPv6 by /64 so temporary addresses from the same
// prefix cannot multiply the pre-auth limit. IPv4 stays individual.
func OriginLimitKey(ip string) (string, bool) {
	addr, ok := ParseOriginIP(ip)
	if !ok {
		return "", false
	}
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String(), true
	}
	return addr.String(), true
}

// ListenWithConfig limits sockets before the InitCode. The Session packet
// limit starts only after the handshake and, on its own, does not protect
// against Slowloris or descriptor exhaustion.
func ListenWithConfig(addr string, cfg ListenerConfig, onConn func(*Session)) error {
	ln, err := stdnet.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	return ServeListenerWithConfig(ln, cfg, onConn)
}

// ServeListenerWithConfig accepts an already bound socket. Startup can reserve
// every channel's address before admitting the first account.
func ServeListenerWithConfig(ln stdnet.Listener, cfg ListenerConfig, onConn func(*Session)) error {
	if cfg.OutputQueueSize < 1 {
		cfg.OutputQueueSize = defaultOutputQueueSize
	}
	cfg.OutputQueueSize = max(cfg.OutputQueueSize, minOutputQueueSize)
	log.Printf("WYD-Go TMSrv listening on %s", ln.Addr())
	limiter := newConnectionLimiter(cfg.MaxConnections, cfg.MaxConnectionsPerIP)
	if cfg.OnCapacityReady != nil {
		cfg.OnCapacityReady(limiter.capacity)
	}
	var acceptDelay time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, stdnet.ErrClosed) {
				return nil
			}
			if acceptDelay == 0 {
				acceptDelay = 5 * time.Millisecond
			} else {
				acceptDelay = min(acceptDelay*2, 100*time.Millisecond)
			}
			log.Printf("accept: %v (retrying in %s)", err, acceptDelay)
			time.Sleep(acceptDelay)
			continue
		}
		acceptDelay = 0
		ip := remoteIP(c.RemoteAddr())
		originKey, validOrigin := OriginLimitKey(ip)
		if !validOrigin {
			metricConnectionsRefused.Add("origin", 1)
		}
		if !validOrigin || !limiter.acquire(originKey) {
			_ = c.Close()
			continue
		}
		configureTCP(c, cfg)
		s := &Session{
			ID:                      connSeq.Add(1),
			conn:                    c,
			remoteIP:                ip,
			out:                     make(chan outboundPacket, cfg.OutputQueueSize),
			burstSlots:              min(cfg.OutputQueueSize, maxTransitionPackets),
			maxQueuedBytes:          int64(cfg.OutputQueueBytes),
			done:                    make(chan struct{}),
			handshakeTimeout:        cfg.HandshakeTimeout,
			idleTimeout:             cfg.SessionIdleTimeout,
			frameReadTimeout:        cfg.FrameReadTimeout,
			outputBatchWindow:       max(0, min(cfg.OutputBatchWindow, time.Millisecond)),
			maxInboundPacketsPerSec: cfg.InboundPacketsPerSec,
			maxInboundBytesPerSec:   cfg.InboundBytesPerSec,
		}
		go func() {
			defer limiter.release(originKey)
			onConn(s)
		}()
	}
}

func remoteIP(addr stdnet.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := stdnet.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}
