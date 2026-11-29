package main

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runPlayerAPITest(t *testing.T, origin string, secret string, extra ...string) error {
	return runPlayerAPITestWithDatabase(t, origin, secret, "", extra...)
}

func runPlayerAPITestWithDatabase(t *testing.T, origin string, secret, databaseURL string, extra ...string) error {
	t.Helper()
	oldFlags, oldArgs := flag.CommandLine, os.Args
	flags := flag.NewFlagSet("player-api-run-test", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flag.CommandLine = flags
	os.Args = append([]string{"player-api", "-addr", "127.0.0.1:8083", "-origin", origin}, extra...)
	t.Setenv("WYD_TURNSTILE_SECRET", secret)
	t.Setenv("WYD_PLAYER_DATABASE_URL", databaseURL)
	t.Cleanup(func() { flag.CommandLine, os.Args = oldFlags, oldArgs })
	return run()
}

func TestRunRejectsTurnstileAndDatabaseConfiguration(t *testing.T) {
	t.Run("public listener is rejected before other inputs", func(t *testing.T) {
		err := runPlayerAPITest(t, "https://player.example.test", strings.Repeat("s", 32),
			"-addr", "0.0.0.0:8083")
		if err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Fatalf("public listener error=%v", err)
		}
	})
	t.Run("origin is required", func(t *testing.T) {
		err := runPlayerAPITest(t, "", "")
		if err == nil || !strings.Contains(err.Error(), "exact HTTPS") {
			t.Fatalf("invalid Turnstile origin error=%v", err)
		}
	})
	t.Run("secret is required", func(t *testing.T) {
		err := runPlayerAPITest(t, "https://player.example.test", "")
		if err == nil || !strings.Contains(err.Error(), "WYD_TURNSTILE_SECRET is required") {
			t.Fatalf("missing Turnstile secret error=%v", err)
		}
	})
	t.Run("registration-only database is required", func(t *testing.T) {
		err := runPlayerAPITest(t, "https://player.example.test", strings.Repeat("s", 32))
		if err == nil || !strings.Contains(err.Error(), "WYD_PLAYER_DATABASE_URL is required") {
			t.Fatalf("missing player database error=%v", err)
		}
	})
	t.Run("invalid database configuration is reported", func(t *testing.T) {
		err := runPlayerAPITestWithDatabase(t, "https://player.example.test", strings.Repeat("s", 32), "invalid://database")
		if err == nil || !strings.Contains(err.Error(), "invalid database configuration") {
			t.Fatalf("invalid player database error=%v", err)
		}
	})
}

func TestRunRejectsUnavailableDatabaseAndPortalInputs(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}
	secret := strings.Repeat("s", 32)

	t.Run("database connection failure is returned", func(t *testing.T) {
		err := runPlayerAPITestWithDatabase(t, "https://player.example.test", secret,
			"postgres://127.0.0.1:1/closed?connect_timeout=1")
		if err == nil || err.Error() != "portal: database unavailable" {
			t.Fatalf("unavailable database error=%v", err)
		}
	})

	t.Run("unavailable game catalog is sanitized", func(t *testing.T) {
		err := runPlayerAPITestWithDatabase(t, "https://player.example.test", secret, databaseURL,
			"-data-dir", filepath.Join(t.TempDir(), "missing-game-data"))
		if err == nil || err.Error() != "portal: game catalog unavailable" {
			t.Fatalf("missing catalog error=%v", err)
		}
	})

	t.Run("development mode requires a loopback HTTP origin", func(t *testing.T) {
		_, sourceFile, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("cannot locate player-api source")
		}
		dataDir := filepath.Join(filepath.Dir(sourceFile), "..", "..", "data")
		err := runPlayerAPITestWithDatabase(t, "https://player.example.test", secret, databaseURL,
			"-dev-http", "-data-dir", dataDir)
		if err == nil || !strings.Contains(err.Error(), "development HTTP requires literal loopback") {
			t.Fatalf("invalid development origin error=%v", err)
		}
	})

	t.Run("custom catalog filters blank and placeholder item names before listener check", func(t *testing.T) {
		_, sourceFile, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("cannot locate player-api source")
		}
		repoDataCatalog := filepath.Join(filepath.Dir(sourceFile), "..", "..", "data", "catalog")
		customData := t.TempDir()
		customCatalog := filepath.Join(customData, "catalog")
		if err := os.MkdirAll(customCatalog, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"ItemEffect.h", "SkillData.csv"} {
			raw, readErr := os.ReadFile(filepath.Join(repoDataCatalog, name))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if writeErr := os.WriteFile(filepath.Join(customCatalog, name), raw, 0o600); writeErr != nil {
				t.Fatal(writeErr)
			}
		}
		itemList := "1,Valid_Sword,0.0,0.0.0.0.0,0,100,1,0,0\n2,NULL,0.0,0.0.0.0.0,0,100,1,0,0\n3,   ,0.0,0.0.0.0.0,0,100,1,0,0\n"
		itemNames := "1,Valid Sword\n2,NULL\n3,   \n"
		if err := os.WriteFile(filepath.Join(customCatalog, "itemlist.csv"), []byte(itemList), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(customCatalog, "Itemname.csv"), []byte(itemNames), 0o600); err != nil {
			t.Fatal(err)
		}
		err := runPlayerAPITestWithDatabase(t, "https://player.example.test", secret, databaseURL,
			"-dev-http", "-trust-loopback-proxy", "-guildmark-dir", t.TempDir(), "-data-dir", customData)
		if err == nil || !strings.Contains(err.Error(), "development HTTP requires literal loopback") {
			t.Fatalf("expected portal config validation after catalog filter, got %v", err)
		}
	})
}
