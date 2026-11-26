package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

type registrationStoreFixture struct {
	exists    bool
	existsErr error
	createErr error
	created   *model.Account
}

func (s *registrationStoreFixture) AccountNameExists(string) (bool, error) {
	return s.exists, s.existsErr
}

func (s *registrationStoreFixture) CreateAccount(account *model.Account) error {
	if s.createErr != nil {
		return s.createErr
	}
	copy := *account
	s.created = &copy
	return nil
}

func TestAccountCreateRunCoversRegistrationOutcomes(t *testing.T) {
	t.Run("success with prompted username", func(t *testing.T) {
		backend := &registrationStoreFixture{}
		input := bufio.NewReader(bytes.NewBufferString("NewUser\nPass123!\nPass123!\n"))
		if code := run(input, backend, ""); code != 0 {
			t.Fatalf("exit code=%d", code)
		}
		if backend.created == nil || backend.created.Name != "NewUser" || backend.created.PasswordHash == "" || len(backend.created.Chars) != 0 {
			t.Fatalf("created account=%+v", backend.created)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		backend := &registrationStoreFixture{}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\nOther123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("duplicate account", func(t *testing.T) {
		backend := &registrationStoreFixture{exists: true}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\nPass123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("store error", func(t *testing.T) {
		backend := &registrationStoreFixture{existsErr: errors.New("database unavailable")}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\nPass123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("account name read failure", func(t *testing.T) {
		backend := &registrationStoreFixture{}
		if code := run(bufio.NewReader(bytes.NewReader(nil)), backend, ""); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("password read failure", func(t *testing.T) {
		backend := &registrationStoreFixture{}
		if code := run(bufio.NewReader(bytes.NewReader(nil)), backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("confirmation read failure", func(t *testing.T) {
		backend := &registrationStoreFixture{}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("create collision", func(t *testing.T) {
		backend := &registrationStoreFixture{createErr: store.ErrAccountExists}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\nPass123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})

	t.Run("unexpected create error", func(t *testing.T) {
		backend := &registrationStoreFixture{createErr: io.ErrClosedPipe}
		input := bufio.NewReader(bytes.NewBufferString("Pass123!\nPass123!\n"))
		if code := run(input, backend, "NewUser"); code != 1 || backend.created != nil {
			t.Fatalf("exit code=%d account=%+v", code, backend.created)
		}
	})
}

func TestAccountCreateMainRejectsMissingDatabaseURL(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestAccountCreateMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_ACCOUNT_CREATE_MAIN_HELPER=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "environment variable WYD_ACCOUNT_CREATE_TEST_DB is empty") {
		t.Fatalf("account-create accepted a missing database URL: err=%v output=%s", err, output)
	}
}

func TestAccountCreateMainRejectsMalformedDatabaseURL(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestAccountCreateMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_ACCOUNT_CREATE_MAIN_HELPER=1",
		"WYD_ACCOUNT_CREATE_TEST_DB_VALUE=invalid://database")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "Could not connect to PostgreSQL") {
		t.Fatalf("account-create accepted a malformed database URL: err=%v output=%s", err, output)
	}
}

func TestAccountCreateMainCreatesAccountAndHandlesPauseModes(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		t.Fatal("isolated PostgreSQL URL is not valid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	pool, err := pgxpool.New(ctx, databaseURL)
	cancel()
	if err != nil {
		t.Fatal("open isolated account-create test database")
	}
	defer pool.Close()

	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	if len(suffix) > 10 {
		suffix = suffix[len(suffix)-10:]
	}
	names := []string{"t" + suffix, "p" + suffix}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM accounts WHERE name_key = ANY($1)`,
			[]string{strings.ToLower(names[0]), strings.ToLower(names[1])})
	})

	for i, name := range names {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAccountCreateMainHelperProcess$")
		cmd.Stdin = strings.NewReader("Pass123!\nPass123!\n\n")
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "WYD_ACCOUNT_CREATE_MAIN_HELPER=") &&
				!strings.HasPrefix(entry, "WYD_ACCOUNT_CREATE_TEST_DB_VALUE=") &&
				!strings.HasPrefix(entry, "WYD_ACCOUNT_CREATE_TEST_USERNAME=") &&
				!strings.HasPrefix(entry, "WYD_ACCOUNT_CREATE_TEST_NO_PAUSE=") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env,
			"WYD_ACCOUNT_CREATE_MAIN_HELPER=1",
			"WYD_ACCOUNT_CREATE_TEST_DB_VALUE="+databaseURL,
			"WYD_ACCOUNT_CREATE_TEST_USERNAME="+name,
		)
		if i == 1 {
			cmd.Env = append(cmd.Env, "WYD_ACCOUNT_CREATE_TEST_NO_PAUSE=1")
		}
		output, err := cmd.CombinedOutput()
		safeOutput := strings.ReplaceAll(string(output), databaseURL, "<isolated test database>")
		if err != nil || !strings.Contains(safeOutput, "Account \""+name+"\" created successfully.") {
			t.Fatalf("account-create main failed for interactive=%t: err=%v output=%s", i == 0, err, safeOutput)
		}
		if i == 0 && !strings.Contains(safeOutput, "Press ENTER to close") {
			t.Fatal("interactive mode did not wait for ENTER after account creation")
		}
	}
}

func TestAccountCreateMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_ACCOUNT_CREATE_MAIN_HELPER") != "1" {
		return
	}
	if value, ok := os.LookupEnv("WYD_ACCOUNT_CREATE_TEST_DB_VALUE"); ok {
		_ = os.Setenv("WYD_ACCOUNT_CREATE_TEST_DB", value)
	} else {
		_ = os.Unsetenv("WYD_ACCOUNT_CREATE_TEST_DB")
	}
	args := []string{"account-create", "-database-url-env=WYD_ACCOUNT_CREATE_TEST_DB"}
	if username := os.Getenv("WYD_ACCOUNT_CREATE_TEST_USERNAME"); username != "" {
		args = append(args, "-username", username)
	}
	if os.Getenv("WYD_ACCOUNT_CREATE_TEST_NO_PAUSE") == "1" {
		args = append(args, "-no-pause")
	}
	os.Args = args
	flag.CommandLine = flag.NewFlagSet("account-create", flag.ExitOnError)
	main()
}
