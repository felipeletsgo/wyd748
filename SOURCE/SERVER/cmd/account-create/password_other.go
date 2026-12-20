//go:build !windows

package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

func readPasswords(reader *bufio.Reader) (string, string, error) {
	info, err := os.Stdin.Stat()
	if err != nil {
		return "", "", err
	}
	if info.Mode()&os.ModeCharDevice == 0 || isNullInput(info) {
		return readPair(func(prompt string) (string, error) { return readLine(reader, prompt) })
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fd := int(os.Stdin.Fd())
	stream := struct {
		io.Reader
		io.Writer
	}{reader, os.Stdout}
	password, confirm, err := hiddenPair(ctx, stream, func() (func() error, error) {
		state, err := term.MakeRaw(fd)
		if err != nil {
			return nil, err
		}
		return func() error { return term.Restore(fd, state) }, nil
	})
	if err != nil {
		// Do not prompt for ENTER after cancellation or a terminal mode failure.
		return "", "", errors.Join(context.Canceled, err)
	}
	return password, confirm, nil
}

func isNullInput(info os.FileInfo) bool {
	null, err := os.Stat(os.DevNull)
	return err == nil && os.SameFile(info, null)
}
