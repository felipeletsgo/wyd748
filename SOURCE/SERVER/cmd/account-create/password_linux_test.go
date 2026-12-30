//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A disposable terminal verifies the kernel echo flag and the bytes displayed.
func TestRegistrationPTY(t *testing.T) {
	if mode := os.Getenv("WYD_TEST_PROMPTS"); mode != "" {
		first, second, err := readPasswords(bufio.NewReader(os.Stdin))
		if mode == "success" {
			if err != nil || first != "dummy-one" || second != "dummy-two" {
				t.Fatal("input mismatch")
			}
		} else if !errors.Is(err, context.Canceled) || first != "" || second != "" {
			t.Fatal("interrupted input was not discarded")
		}
		return
	}
	for _, scenario := range []struct {
		name  string
		input string
	}{
		{"success", "dummy-two\r"},
		{"eof", "\x04"},
		{"interrupt", "\x03"},
		{"signal", ""},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			master, slave := registrationPTY(t)
			getMode := func() unix.Termios {
				t.Helper()
				mode, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
				if err != nil {
					t.Fatal(err)
				}
				return *mode
			}
			before := getMode()
			if before.Lflag&unix.ECHO == 0 {
				t.Fatal("the fixture must start with echo enabled")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRegistrationPTY$")
			cmd.Env = append(os.Environ(), "WYD_TEST_PROMPTS="+scenario.name)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			})
			var output bytes.Buffer
			read := func() error {
				var chunk [1024]byte
				n, err := master.Read(chunk[:])
				output.Write(chunk[:n])
				return err
			}
			waitFor := func(prompt string) {
				t.Helper()
				if err := master.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
					t.Fatal(err)
				}
				for !bytes.Contains(output.Bytes(), []byte(prompt)) {
					if err := read(); err != nil {
						t.Fatalf("waiting for %q: %v", prompt, err)
					}
				}
				if getMode().Lflag&unix.ECHO != 0 {
					t.Fatalf("echo active at %q", prompt)
				}
			}
			waitFor("Password: ")
			if _, err := master.WriteString("dummy-one\r"); err != nil {
				t.Fatal(err)
			}
			waitFor("Confirm password: ")
			var err error
			if scenario.name == "signal" {
				err = cmd.Process.Signal(syscall.SIGTERM)
			} else {
				_, err = master.WriteString(scenario.input)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
			if err := master.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			for {
				err := read()
				if errors.Is(err, os.ErrDeadlineExceeded) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if bytes.Contains(output.Bytes(), []byte("dummy-")) || getMode() != before {
				t.Fatal("password input was echoed or the terminal mode changed")
			}
		})
	}
	t.Run("redirected", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRegistrationPTY$")
		cmd.Env = append(os.Environ(), "WYD_TEST_PROMPTS=success")
		cmd.Stdin = strings.NewReader("dummy-one\ndummy-two\n")
		output, err := cmd.CombinedOutput()
		if err != nil || bytes.Contains(output, []byte("dummy-")) {
			t.Fatalf("redirected prompt failed: %v", err)
		}
	})
}

func registrationPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	master = os.NewFile(uintptr(fd), "/dev/ptmx")
	t.Cleanup(func() { _ = master.Close() })
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return master, slave
}
