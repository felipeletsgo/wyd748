package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"wydgo/internal/account"
	"wydgo/internal/store"
)

func main() {
	databaseURLEnv := flag.String("database-url-env", "WYD_DATABASE_URL",
		"environment variable containing the PostgreSQL URL")
	username := flag.String("username", "", "account name (never pass the password as an argument)")
	noPause := flag.Bool("no-pause", false, "do not wait for ENTER before closing")
	flag.Parse()

	os.Exit(command(bufio.NewReader(os.Stdin), *databaseURLEnv, *username, *noPause, openStore))
}

type registrationDB interface {
	account.RegistrationStore
	Close()
}

func openStore(databaseURL string) (registrationDB, error) {
	return store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: databaseURL, MaxConns: 2})
}

func command(reader *bufio.Reader, databaseURLEnv, username string, noPause bool, open func(string) (registrationDB, error)) int {
	databaseURL := os.Getenv(databaseURLEnv)
	if databaseURL == "" {
		fmt.Fprintf(os.Stderr, "Error: environment variable %s is empty.\n", databaseURLEnv)
		return 1
	}
	st, err := open(databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not connect to PostgreSQL: %v\n", err)
		return 1
	}
	defer st.Close()
	exitCode := run(reader, st, username)
	if exitCode == canceledInput {
		return 1
	}
	if !noPause {
		fmt.Print("\nPress ENTER to close...")
		_, _ = reader.ReadString('\n')
	}
	return exitCode
}

const canceledInput = -1

func run(reader *bufio.Reader, st account.RegistrationStore, presetUsername string) int {
	fmt.Println("WYD-Go - Account creation")
	fmt.Println("The password will be stored only as a secure hash.")
	fmt.Println()

	username := strings.TrimSpace(presetUsername)
	if username == "" {
		var err error
		username, err = readLine(reader, "Account name: ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Could not read the account name: %v\n", err)
			return 1
		}
		username = strings.TrimSpace(username)
	}

	password, confirmation, err := readPasswords(reader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read password input: %v\n", err)
		if errors.Is(err, context.Canceled) {
			return canceledInput
		}
		return 1
	}

	_, err = account.Create(st, username, password, confirmation)
	if err == nil {
		fmt.Printf("\nAccount %q created successfully.\n", username)
		fmt.Println("Account confirmed in PostgreSQL.")
		return 0
	}

	var validationErr *account.ValidationError
	switch {
	case errors.As(err, &validationErr):
		fmt.Fprintf(os.Stderr, "\nInvalid input: %s\n", validationErr.Message)
	case errors.Is(err, account.ErrUsernameUnavailable):
		fmt.Fprintln(os.Stderr, "\nThat account already exists.")
	default:
		fmt.Fprintf(os.Stderr, "\nCould not create the account: %v\n", err)
	}
	return 1
}

func readLine(reader *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
