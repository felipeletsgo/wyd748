package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type closingRegistrationFixture struct {
	registrationStoreFixture
	closed int
}

func (db *closingRegistrationFixture) Close() { db.closed++ }

func TestRegistrationCommandLifetime(t *testing.T) {
	t.Setenv("WYD_FIXTURE_URL", "fixture")
	for _, noPause := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			db := new(closingRegistrationFixture)
			want := 0
			if fail {
				db.createErr = errors.New("fixture rejected")
				want = 1
			}
			openings := 0
			reader := bufio.NewReader(strings.NewReader("Demo123!\r\nDemo123!\r\npause\nend\n"))
			got := command(reader, "WYD_FIXTURE_URL", "TestHero", noPause, func(url string) (registrationDB, error) {
				if url != "fixture" {
					t.Fatal("URL not passed to opener")
				}
				openings++
				return db, nil
			})
			next, _ := reader.ReadString('\n')
			if got != want || db.closed != 1 || openings != 1 || noPause != (next == "pause\n") || !noPause && next != "end\n" {
				t.Fatalf("exit=%d closed=%d opens=%d pause=%t remaining=%q", got, db.closed, openings, !noPause, next)
			}
		}
	}
}

type promptStream struct {
	io.Reader
	io.Writer
}

func TestHiddenPairLifecycle(t *testing.T) {
	for _, mode := range []string{"success", "eof", "interrupt", "setup", "restore"} {
		t.Run(mode, func(t *testing.T) {
			input := "dummy-one\rdummy-two\r"
			if mode == "eof" {
				input = "dummy-one\r"
			}
			if mode == "interrupt" {
				input = "dummy-one\rdummy-two\x03"
			}
			var output bytes.Buffer
			restores := 0
			entry := func() (func() error, error) {
				if mode == "setup" {
					return nil, errors.New("mode change refused")
				}
				return func() error {
					restores++
					if mode == "restore" {
						return errors.New("restore refused")
					}
					return nil
				}, nil
			}
			a, b, err := hiddenPair(context.Background(), promptStream{strings.NewReader(input), &output}, entry)
			if mode == "success" {
				if err != nil || a != "dummy-one" || b != "dummy-two" {
					t.Fatal("pair lost")
				}
			} else if err == nil || a != "" || b != "" {
				t.Fatal("failed prompt returned input")
			}
			if mode == "setup" {
				if restores != 0 || output.Len() != 0 {
					t.Fatal("prompt before hidden mode")
				}
			} else if restores != 1 || strings.Contains(output.String(), "dummy") || !strings.Contains(output.String(), "Confirm password:") {
				t.Fatalf("unsafe prompt or restore count=%d", restores)
			}
		})
	}
}

func TestHiddenPairCancelWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	read, write := io.Pipe()
	defer read.Close()
	defer write.Close()
	restored := false
	_, _, err := hiddenPair(ctx, promptStream{read, io.Discard}, func() (func() error, error) {
		cancel()
		return func() error { restored = true; return nil }, nil
	})
	if !errors.Is(err, context.Canceled) || !restored {
		t.Fatalf("cancel: %v restored=%t", err, restored)
	}
}
