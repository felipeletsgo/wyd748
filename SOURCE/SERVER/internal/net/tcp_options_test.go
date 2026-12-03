package net

import (
	"bytes"
	"errors"
	"log"
	stdnet "net"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestConfigureTCPLogsEachFailingOptionOnce(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)

	var warnings tcpOptionWarnings
	keepalive := ListenerConfig{KeepAliveIdle: time.Second, KeepAliveInterval: time.Second, KeepAliveCount: 4}
	userTimeout := ListenerConfig{TCPUserTimeout: time.Second}
	for range 2 {
		session, peer := tcpSession(t)
		warnings.configure(session.conn, keepalive)
		if session.IsClosed() {
			t.Fatal("configuration closed a healthy accepted socket")
		}
		peer.Close()
		session.Close()
		warnings.configure(session.conn, keepalive)
		warnings.configure(session.conn, userTimeout)
	}

	log.SetOutput(previous)
	for _, option := range []string{"keepalive", "user timeout"} {
		if count := strings.Count(output.String(), "TCP "+option+" option not applied:"); count != 1 {
			t.Errorf("%s produced %d warnings, want 1; log: %s", option, count, output.String())
		}
	}
}

// W4/D4: accepted sockets get bounded failure detection; an unsupported option
// is reported and never refuses the connection.
func TestTCPUserTimeoutAppliesOnLinuxAndReportsElsewhere(t *testing.T) {
	s, peer := tcpSession(t)
	defer peer.Close()
	defer s.Close()
	err := setTCPUserTimeout(s.conn.(*stdnet.TCPConn), 30*time.Second)
	if runtime.GOOS == "linux" {
		if err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, errTCPUserTimeoutUnsupported) {
		t.Fatalf("unsupported platform returned %v", err)
	}
	configureTCP(s.conn, ListenerConfig{KeepAliveIdle: 15 * time.Second, KeepAliveInterval: 5 * time.Second,
		KeepAliveCount: 4, TCPUserTimeout: 30 * time.Second})
	if s.IsClosed() {
		t.Fatal("TCP options closed the accepted socket")
	}
	if userTimeoutMillis(30*time.Second) != 30000 || userTimeoutMillis(time.Duration(1<<62)) != 1<<31-1 {
		t.Fatal("user timeout conversion overflowed")
	}
}
