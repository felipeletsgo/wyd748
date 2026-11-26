package main

import (
	"errors"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"testing"

	"wydgo/internal/logreader"
)

func logReaderTestDependencies() logReaderDependencies {
	return logReaderDependencies{
		lookupUser: func(name string) (*user.User, error) {
			return &user.User{Username: name, Uid: "123"}, nil
		},
		systemdListener: func() (net.Listener, error) { return nil, nil },
		listen:          net.Listen,
		peerUID:         func(net.Conn) (uint32, error) { return 123, nil },
		serve:           func(*logreader.Server, net.Listener) error { return nil },
	}
}

func TestLogReaderRunReturnsStartupErrors(t *testing.T) {
	if err := run([]string{"-help"}, logReaderTestDependencies()); err != nil {
		t.Fatalf("help returned error: %v", err)
	}
	if err := run([]string{"-unknown"}, logReaderTestDependencies()); err == nil {
		t.Fatal("unknown flag was accepted")
	}

	tests := []struct {
		name string
		deps logReaderDependencies
		args []string
		want string
	}{
		{
			name: "user lookup",
			deps: func() logReaderDependencies {
				deps := logReaderTestDependencies()
				deps.lookupUser = func(string) (*user.User, error) { return nil, errors.New("missing user") }
				return deps
			}(),
			want: "allowed user: missing user",
		},
		{
			name: "nonnumeric UID",
			deps: func() logReaderDependencies {
				deps := logReaderTestDependencies()
				deps.lookupUser = func(name string) (*user.User, error) { return &user.User{Username: name, Uid: "staff"}, nil }
				return deps
			}(),
			want: "allowed user ID:",
		},
		{
			name: "missing socket configuration",
			deps: logReaderTestDependencies(),
			want: "no systemd socket and no -socket path",
		},
		{
			name: "socket listen failure",
			deps: func() logReaderDependencies {
				deps := logReaderTestDependencies()
				deps.listen = func(network, _ string) (net.Listener, error) {
					if network != "unix" {
						t.Fatalf("listen network=%q, want unix", network)
					}
					return nil, errors.New("socket unavailable")
				}
				return deps
			}(),
			args: []string{"-socket", "reader.sock"},
			want: "listen: socket unavailable",
		},
		{
			name: "systemd listener failure",
			deps: func() logReaderDependencies {
				deps := logReaderTestDependencies()
				deps.systemdListener = func() (net.Listener, error) { return nil, errors.New("bad activated descriptor") }
				return deps
			}(),
			args: []string{"-socket", "reader.sock"},
			want: "listen: bad activated descriptor",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args, tc.deps)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("run error=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestLogReaderRunConfiguresSocketAndPeerAuthorization(t *testing.T) {
	deps := logReaderTestDependencies()
	deps.systemdListener = func() (net.Listener, error) { return nil, nil }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	serveErr := errors.New("serve stopped")
	listenCalls := 0
	peerUID := func(net.Conn) (uint32, error) { return 123, nil }
	deps.listen = func(network, path string) (net.Listener, error) {
		listenCalls++
		if network != "unix" || path != "reader.sock" {
			t.Fatalf("listen target=%q %q", network, path)
		}
		return listener, nil
	}
	deps.peerUID = func(conn net.Conn) (uint32, error) {
		if conn == nil {
			t.Fatal("authorization received a nil connection")
		}
		return peerUID(conn)
	}
	deps.serve = func(server *logreader.Server, got net.Listener) error {
		if got != listener || server.BackupStatus != "backup.json" ||
			server.RestoreStatus != "restore.json" || server.MaxConcurrent != 2 {
			t.Fatalf("server configuration: listener=%v server=%+v", got, server)
		}
		if _, ok := server.Journal.(logreader.Journalctl); !ok {
			t.Fatalf("journal source=%T", server.Journal)
		}
		client, peer := net.Pipe()
		defer client.Close()
		defer peer.Close()
		if err := server.Authorize(client); err != nil {
			t.Fatalf("allowed peer rejected: %v", err)
		}
		peerUID = func(net.Conn) (uint32, error) { return 124, nil }
		if err := server.Authorize(client); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("unauthorized peer error=%v", err)
		}
		peerErr := errors.New("peer credentials unavailable")
		peerUID = func(net.Conn) (uint32, error) { return 0, peerErr }
		if err := server.Authorize(client); !errors.Is(err, peerErr) {
			t.Fatalf("peer credential error=%v", err)
		}
		return serveErr
	}

	err = run([]string{
		"-allow-user", "staff", "-socket", "reader.sock",
		"-backup-status", "backup.json", "-restore-status", "restore.json",
	}, deps)
	if !errors.Is(err, serveErr) {
		t.Fatalf("server error=%v, want %v", err, serveErr)
	}
	if listenCalls != 1 {
		t.Fatalf("configured socket listened %d times", listenCalls)
	}
}

func TestLogReaderRunUsesSystemdListener(t *testing.T) {
	deps := logReaderTestDependencies()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	deps.systemdListener = func() (net.Listener, error) { return listener, nil }
	deps.listen = func(string, string) (net.Listener, error) {
		t.Fatal("fallback listener used with systemd socket")
		return nil, nil
	}
	deps.serve = func(_ *logreader.Server, got net.Listener) error {
		if got != listener {
			t.Fatalf("listener=%v, want systemd listener %v", got, listener)
		}
		return nil
	}
	if err := run(nil, deps); err != nil {
		t.Fatalf("run with systemd listener: %v", err)
	}
}

func TestSystemdListenerIgnoresInactiveSocketActivation(t *testing.T) {
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()+1))
	t.Setenv("LISTEN_FDS", "1")
	listener, err := systemdListener()
	if err != nil || listener != nil {
		t.Fatalf("listener=%v error=%v with mismatched PID", listener, err)
	}

	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()))
	t.Setenv("LISTEN_FDS", "0")
	listener, err = systemdListener()
	if err != nil || listener != nil {
		t.Fatalf("listener=%v error=%v with no inherited descriptors", listener, err)
	}
}
