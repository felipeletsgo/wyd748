package main

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
)

func TestSystemdListenerFromSkipsInactiveActivation(t *testing.T) {
	openFile := func() *os.File { t.Fatal("inactive activation opened a descriptor"); return nil }
	for _, tc := range []struct {
		name, listenPID, listenFDs string
	}{
		{name: "different process", listenPID: "other", listenFDs: "1"},
		{name: "wrong descriptor count", listenPID: "42", listenFDs: "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := systemdListenerFrom(tc.listenPID, tc.listenFDs, "42", openFile)
			if listener != nil || err != nil {
				t.Fatalf("inactive activation returned listener=%v err=%v", listener, err)
			}
		})
	}
}

func TestSystemdListenerFromReportsInvalidDescriptor(t *testing.T) {
	if listener, err := systemdListenerFrom("42", "1", "42", func() *os.File { return nil }); listener != nil || err == nil {
		t.Fatalf("invalid descriptor returned listener=%v err=%v", listener, err)
	}

	file, err := os.CreateTemp(t.TempDir(), "not-a-socket-")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("regular file"); err != nil {
		t.Fatal(err)
	}
	if listener, err := systemdListenerFrom("42", "1", "42", func() *os.File { return file }); listener != nil || err == nil {
		t.Fatalf("regular file returned listener=%v err=%v", listener, err)
	}
	if _, err := file.Stat(); err == nil {
		t.Fatal("descriptor was not closed after adoption failed")
	}
}

func TestSystemdListenerFromAdoptsSocketAndClosesDescriptor(t *testing.T) {
	original, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = original.Close() })
	file, err := original.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}

	adopted, err := systemdListenerFrom("42", "1", "42", func() *os.File { return file })
	if err != nil {
		t.Fatal(err)
	}
	if adopted == nil || adopted.Addr().String() != original.Addr().String() {
		t.Fatalf("adopted listener=%v, want address %s", adopted, original.Addr())
	}
	if err := adopted.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Stat(); err == nil {
		t.Fatal("adopted descriptor remained open")
	}
}

func TestSystemdListenerOpensInheritedDescriptorInSubprocess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSystemdListenerOpenDescriptorHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_SYSTEMD_LISTENER_OPEN_HELPER=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("systemdListener helper failed: err=%v output=%s", err, output)
	}
}

func TestSystemdListenerOpenDescriptorHelperProcess(t *testing.T) {
	if os.Getenv("WYD_SYSTEMD_LISTENER_OPEN_HELPER") != "1" {
		return
	}
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()))
	t.Setenv("LISTEN_FDS", "1")
	listener, err := systemdListener()
	if listener != nil {
		_ = listener.Close()
	}
	if listener == nil && err == nil {
		t.Fatal("active systemd environment did not attempt descriptor adoption")
	}
}
