package store

import (
	"os"
	"path/filepath"
	"testing"
)

func legacyTransactionFixture(t *testing.T) (*JSONStore, string, string) {
	t.Helper()
	root := t.TempDir()
	accounts := filepath.Join(root, "accounts")
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewJSONStore(accounts)
	if store.initErr != nil {
		t.Fatal(store.initErr)
	}
	journal := filepath.Join(root, "legacy-journal")
	if err := os.MkdirAll(journal, 0o700); err != nil {
		t.Fatal(err)
	}
	return store, accounts, journal
}

func TestLegacyAccountTransactionCopiesJSONAndSkipsOtherEntries(t *testing.T) {
	store, accounts, journal := legacyTransactionFixture(t)
	want := []byte(`{"Name":"legacy","PasswordHash":"hash"}`)
	for name, contents := range map[string][]byte{
		"account.JSON": want,
		"notes.txt":    []byte("ignored"),
	} {
		if err := os.WriteFile(filepath.Join(journal, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(journal, "nested.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := store.applyLegacyAccountTransaction(journal); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(accounts, "account.JSON")); err != nil || string(got) != string(want) {
		t.Fatalf("copied legacy account=%q err=%v, want %q", got, err, want)
	}
	for _, name := range []string{"notes.txt", "nested.json"} {
		if _, err := os.Stat(filepath.Join(accounts, name)); !os.IsNotExist(err) {
			t.Fatalf("non-account entry %q was copied: %v", name, err)
		}
	}
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Fatalf("successfully applied journal remains: %v", err)
	}
}

func TestLegacyAccountTransactionReturnsJournalReadError(t *testing.T) {
	store, _, journal := legacyTransactionFixture(t)
	if err := os.Remove(journal); err != nil {
		t.Fatal(err)
	}
	if err := store.applyLegacyAccountTransaction(journal); err == nil {
		t.Fatal("missing legacy journal did not return its read error")
	}
}

func TestLegacyAccountTransactionReturnsAccountsDirectorySyncError(t *testing.T) {
	root := t.TempDir()
	store := &JSONStore{dir: filepath.Join(root, "missing-accounts")}
	journal := filepath.Join(root, "journal")
	if err := os.Mkdir(journal, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := store.applyLegacyAccountTransaction(journal); err == nil {
		t.Fatal("legacy transaction succeeded without an account directory to sync")
	}
	if info, err := os.Stat(journal); err != nil || !info.IsDir() {
		t.Fatalf("journal must remain after account-directory sync failure: info=%v err=%v", info, err)
	}
}

func TestLegacyAccountTransactionKeepsJournalWhenAccountWriteFails(t *testing.T) {
	store, accounts, journal := legacyTransactionFixture(t)
	if err := os.WriteFile(filepath.Join(journal, "blocked.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	blockedTarget := filepath.Join(accounts, "blocked.json")
	if err := os.Mkdir(blockedTarget, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := store.applyLegacyAccountTransaction(journal); err == nil {
		t.Fatal("legacy journal applied despite a destination write failure")
	}
	if info, err := os.Stat(journal); err != nil || !info.IsDir() {
		t.Fatalf("failed journal must remain recoverable: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(blockedTarget); err != nil || !info.IsDir() {
		t.Fatalf("existing destination was altered: info=%v err=%v", info, err)
	}
}
