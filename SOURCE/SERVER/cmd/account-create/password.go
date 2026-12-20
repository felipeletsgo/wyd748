package main

import (
	"context"
	"errors"
	"io"

	"golang.org/x/term"
)

func readPair(read func(string) (string, error)) (string, string, error) {
	password, err := read("Password: ")
	if err != nil {
		return "", "", err
	}
	confirmation, err := read("Confirm password: ")
	if err != nil {
		return "", "", err
	}
	return password, confirmation, nil
}

// Hide input before the first prompt and restore it before returning either value.
func hiddenPair(ctx context.Context, stream io.ReadWriter, enter func() (func() error, error)) (password, confirm string, err error) {
	restore, err := enter()
	if err != nil {
		return "", "", err
	}
	defer func() {
		if restoreErr := restore(); restoreErr != nil {
			password, confirm, err = "", "", errors.Join(err, restoreErr)
		}
	}()
	type result struct {
		first, second string
		err           error
	}
	done := make(chan result, 1)
	go func() {
		terminal := term.NewTerminal(stream, "")
		first, second, err := readPair(terminal.ReadPassword)
		done <- result{first, second, err}
	}()
	select {
	case <-ctx.Done():
		// The command exits without another read after an interrupted prompt.
		return "", "", ctx.Err()
	case pair := <-done:
		if errors.Is(pair.err, io.EOF) {
			return "", "", context.Canceled
		}
		return pair.first, pair.second, pair.err
	}
}
