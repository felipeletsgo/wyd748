package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func loadtestTerrainArgs(t *testing.T) []string {
	t.Helper()
	mapDir, err := filepath.Abs(filepath.Join("..", "..", "data", "world", "maps"))
	if err != nil {
		t.Fatal(err)
	}
	return []string{
		"-heightmap=" + filepath.Join(mapDir, "HeightMap.dat"),
		"-attributemap=" + filepath.Join(mapDir, "AttributeMap.dat"),
	}
}

func TestRunLoadtestValidationAndDatabaseErrors(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{name: "bot count below minimum", args: []string{"-bots=0"}, want: "bots must be between 1 and 990"},
		{name: "zero ramp", args: []string{"-ramp=0s"}, want: "ramp and duration must be positive"},
		{name: "zero duration", args: []string{"-duration=0s"}, want: "ramp and duration must be positive"},
		{name: "missing terrain", args: []string{"-heightmap=missing-map.dat"}, want: "load terrain maps for load test movement"},
		{name: "missing password", args: []string{"-bot-password-env=WYD_TEST_LOAD_PASSWORD"}, want: "environment variable WYD_TEST_LOAD_PASSWORD is empty"},
		{name: "invalid password", args: []string{"-bot-password-env=WYD_TEST_LOAD_PASSWORD"}, env: map[string]string{"WYD_TEST_LOAD_PASSWORD": "abc"}, want: "must contain 4 to 10 visible ASCII characters"},
		{name: "missing target database", args: []string{"-bot-password-env=WYD_TEST_LOAD_PASSWORD", "-database-url-env=WYD_TEST_LOAD_TARGET"}, env: map[string]string{"WYD_TEST_LOAD_PASSWORD": "abcd"}, want: "environment variable WYD_TEST_LOAD_TARGET is empty"},
		{name: "bot count above maximum", args: []string{"-bots=991"}, want: "bots must be between 1 and 990"},
		{name: "invalid player cohort", args: []string{"-bots=4", "-windows-per-player=0"}, want: "windows-per-player must be between 1 and bots"},
		{name: "empty channel address", args: []string{"-servers=127.0.0.1:8281,"}, want: "servers must not contain an empty address"},
		{name: "invalid channel address", args: []string{"-servers=127.0.0.1"}, want: "invalid TMSrv address"},
		{name: "invalid local source IP", args: []string{"-source-ip-base=not-an-ip"}, want: "source-ip-base must be an IPv4 address"},
		{name: "unknown flag", args: []string{"-unknown"}, want: "flag provided but not defined"},
		{name: "source slot below sentinel", args: []string{"-source-slot=-2"}, want: "source-slot must be -1 or a nonnegative slot"},
		{name: "missing source database URL", args: []string{"-source-database-url-env=WYD_TEST_LOAD_SOURCE", "-provision-only"}, env: map[string]string{"WYD_LOADTEST_DATABASE_URL": "placeholder"}, want: "environment variable WYD_TEST_LOAD_SOURCE is empty"},
		{name: "operational target database", args: []string{"-bot-password-env=WYD_TEST_LOAD_PASSWORD"}, env: map[string]string{"WYD_LOADTEST_DATABASE_URL": "postgres://u:p@127.0.0.1:1/wydgo", "WYD_TEST_LOAD_PASSWORD": "abcd"}, want: "is not disposable"},
		{name: "invalid target database URL", args: []string{"-bot-password-env=WYD_TEST_LOAD_PASSWORD"}, env: map[string]string{"WYD_LOADTEST_DATABASE_URL": "invalid://target", "WYD_TEST_LOAD_PASSWORD": "abcd"}, want: "open load-test PostgreSQL database"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for key, value := range test.env {
				t.Setenv(key, value)
			}
			args := append(loadtestTerrainArgs(t), test.args...)
			err := runLoadtest(args)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("runLoadtest error=%v, want containing %q", err, test.want)
			}
		})
	}
}

func TestParseLoadtestServerAddresses(t *testing.T) {
	got, err := parseLoadtestServerAddresses(" 127.0.0.1:8281, 127.0.0.1:8282 ", "ignored:1")
	if err != nil || len(got) != 2 || got[0] != "127.0.0.1:8281" || got[1] != "127.0.0.1:8282" {
		t.Fatalf("server addresses=%v err=%v", got, err)
	}
	got, err = parseLoadtestServerAddresses("", "127.0.0.1:8281")
	if err != nil || len(got) != 1 || got[0] != "127.0.0.1:8281" {
		t.Fatalf("fallback address=%v err=%v", got, err)
	}
}

func TestRunLoadtestRejectsSourceDatabaseBeforeOpeningTarget(t *testing.T) {
	t.Setenv("WYD_TEST_LOAD_TARGET", "placeholder")
	t.Setenv("WYD_TEST_LOAD_SOURCE", "")
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-source-database-url-env=WYD_TEST_LOAD_SOURCE", "-provision-only")
	err := runLoadtest(args)
	if err == nil || !strings.Contains(err.Error(), "environment variable WYD_TEST_LOAD_SOURCE is empty") {
		t.Fatalf("source database validation error=%v", err)
	}
}

func TestRunLoadtestOpensThenRejectsInvalidReadOnlySource(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	t.Setenv("WYD_TEST_LOAD_SOURCE", "not-a-postgres-url")
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-source-database-url-env=WYD_TEST_LOAD_SOURCE", "-provision-only")
	err := runLoadtest(args)
	if err == nil || !strings.Contains(err.Error(), "open source PostgreSQL database") {
		t.Fatalf("read-only source error=%v", err)
	}
}

func TestRunLoadtestResetRejectsUnsafePrefix(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-account-prefix=unsafe", "-reset", "-provision-only")
	err := runLoadtest(args)
	if err == nil || !strings.Contains(err.Error(), "prefixo de loadtest invalido") {
		t.Fatalf("unsafe reset prefix error=%v", err)
	}
}

func TestRunLoadtestResetsAndProvisionsIsolatedAccounts(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	targetPrefix := uniqueLoadtestTestPrefix()
	sourcePrefix := uniqueLoadtestTestPrefix()
	for sourcePrefix == targetPrefix {
		sourcePrefix = uniqueLoadtestTestPrefix()
	}
	ctx := context.Background()
	setup, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 4})
	if err != nil {
		t.Fatal("open isolated test database")
	}
	if _, err := setup.ResetLoadtestAccounts(ctx, targetPrefix); err != nil {
		setup.Close()
		t.Fatal("clear unique target prefix")
	}
	if _, err := setup.ResetLoadtestAccounts(ctx, sourcePrefix); err != nil {
		setup.Close()
		t.Fatal("clear unique source prefix")
	}
	sourceName := sourcePrefix + "9999"
	if err := setup.CreateAccount(&model.Account{Name: sourceName, PasswordHash: "hash", Chars: []model.Char{{
		Name: "LoadSource", Score: &model.Score{Version: model.ScoreVersion},
	}}}); err != nil {
		setup.Close()
		t.Fatal("create source account in isolated database")
	}
	setup.Close()
	t.Cleanup(func() {
		cleanup, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: databaseURL, MaxConns: 4})
		if err != nil {
			t.Errorf("open isolated test database for cleanup: %v", err)
			return
		}
		defer cleanup.Close()
		for _, prefix := range []string{targetPrefix, sourcePrefix} {
			if _, err := cleanup.ResetLoadtestAccounts(context.Background(), prefix); err != nil {
				t.Errorf("remove isolated test prefix %q: %v", prefix, err)
			}
		}
	})

	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("parse isolated PostgreSQL test URL")
	}
	query := parsed.Query()
	query.Set("application_name", "wyd-loadtest-provision-source-coverage")
	parsed.RawQuery = query.Encode()
	sourceDatabaseURL := parsed.String()
	t.Setenv("WYD_TEST_LOAD_SOURCE", sourceDatabaseURL)
	t.Setenv("WYD_TEST_LOAD_PASSWORD", "pass1234")
	args := append(loadtestTerrainArgs(t),
		"-database-url-env=WYD_TEST_LOAD_TARGET", "-bot-password-env=WYD_TEST_LOAD_PASSWORD",
		"-source-database-url-env=WYD_TEST_LOAD_SOURCE",
		"-account-prefix="+targetPrefix, "-source-account="+sourceName,
		"-source-slot=0", "-character-prefix=Cov", "-bots=1", "-reset", "-provision", "-provision-only")
	if err := runLoadtest(args); err != nil {
		t.Fatalf("reset and provision failed: %v", err)
	}

	check, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 2})
	if err != nil {
		t.Fatal("reopen isolated test database")
	}
	defer check.Close()
	bot, err := check.LoadAccount(targetPrefix + "0001")
	if err != nil || bot == nil || len(bot.Chars) != 1 || bot.Chars[0].Name == "LoadSource" {
		t.Fatalf("provisioned bot missing or not cloned: bot=%v err=%v", bot != nil, err)
	}
}

func TestRunLoadtestReportsProvisionFailure(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	t.Setenv("WYD_TEST_LOAD_PASSWORD", "pass1234")
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD", "-source-account=missing-coverage-source",
		"-source-slot=0", "-bots=1", "-provision", "-provision-only")
	err := runLoadtest(args)
	if err == nil || !strings.Contains(err.Error(), "provision bots: carregar conta fonte") {
		t.Fatalf("missing source account error=%v", err)
	}
}

func TestRunLoadtestFailsAfterWritingIncompleteReport(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	t.Setenv("WYD_TEST_LOAD_PASSWORD", "pass1234")
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD", "-server=127.0.0.1:1",
		"-account-prefix=bot", "-bots=1", "-ramp=1ms", "-duration=100ms")
	if err := runLoadtest(args); err == nil || !strings.Contains(err.Error(), "load test incomplete") {
		t.Fatalf("incomplete run result: %v", err)
	}
}

func TestRunLoadtestReturnsReportEncodingFailure(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	t.Setenv("WYD_TEST_LOAD_PASSWORD", "pass1234")
	originalMarshal := marshalLoadtestReport
	t.Cleanup(func() { marshalLoadtestReport = originalMarshal })
	want := errors.New("injected report encoding failure")
	marshalLoadtestReport = func(any, string, string) ([]byte, error) { return nil, want }
	args := append(loadtestTerrainArgs(t), "-database-url-env=WYD_TEST_LOAD_TARGET",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD", "-server=127.0.0.1:1",
		"-bots=1", "-ramp=1ms", "-duration=1ms")
	if err := runLoadtest(args); !errors.Is(err, want) || !strings.Contains(err.Error(), "encode load-test report") {
		t.Fatalf("report encoding error=%v, want %v", err, want)
	}
}

func uniqueLoadtestTestPrefix() string {
	value := uint64(time.Now().UnixNano())
	var suffix [5]byte
	for index := len(suffix) - 1; index >= 0; index-- {
		suffix[index] = byte('a' + value%26)
		value /= 26
	}
	return "bot" + string(suffix[:])
}
