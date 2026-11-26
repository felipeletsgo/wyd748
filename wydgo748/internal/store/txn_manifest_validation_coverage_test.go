package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestReadTxnManifestRejectsMalformedAndUnsupportedVersions(t *testing.T) {
	future, err := json.Marshal(txnManifest{Version: txnManifestVer + 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{name: "malformed JSON", data: []byte(`{"version":`), want: "manifesto invalido"},
		{name: "future version", data: future, want: "manifesto versao"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, txnManifestName), tc.data, 0o600); err != nil {
				t.Fatal(err)
			}

			manifest, typed, err := readTxnManifest(dir)

			if err == nil || typed || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("manifest=%+v typed=%v err=%v, want a %s rejection", manifest, typed, err, tc.name)
			}
		})
	}
}

func TestApplyTypedTransactionReadsEveryPayloadBeforeWriting(t *testing.T) {
	accounts := filepath.Join(t.TempDir(), "accounts")
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewJSONStore(accounts)
	if store.initErr != nil {
		t.Fatal(store.initErr)
	}
	journal := writeJournal(t, accounts, &txnManifest{
		Version: txnManifestVer,
		Entries: []txnEntry{
			{File: "first.snapshot", Kind: txnKindAccount, Name: "first"},
			{File: "missing.snapshot", Kind: txnKindAccount, Name: "second"},
		},
	}, map[string][]byte{"first.snapshot": []byte(`{"Name":"first"}`)}, true)

	err := store.applyTransaction(journal)
	if err == nil {
		t.Fatal("typed journal with a missing payload was accepted")
	}
	if _, err := os.Stat(filepath.Join(accounts, "first.json")); !os.IsNotExist(err) {
		t.Fatalf("first payload was written before reading all journal files: %v", err)
	}
	if info, err := os.Stat(journal); err != nil || !info.IsDir() {
		t.Fatalf("failed transaction journal must remain recoverable: info=%v err=%v", info, err)
	}
}

func TestApplyTypedTransactionKeepsJournalWhenTargetWriteFails(t *testing.T) {
	accounts := filepath.Join(t.TempDir(), "accounts")
	if err := os.MkdirAll(accounts, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewJSONStore(accounts)
	if store.initErr != nil {
		t.Fatal(store.initErr)
	}
	blockedTarget := filepath.Join(accounts, "blocked.json")
	if err := os.Mkdir(blockedTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	journal := writeJournal(t, accounts, &txnManifest{
		Version: txnManifestVer,
		Entries: []txnEntry{{File: "blocked.snapshot", Kind: txnKindAccount, Name: "blocked"}},
	}, map[string][]byte{"blocked.snapshot": []byte(`{"Name":"blocked"}`)}, true)

	if err := store.applyTransaction(journal); err == nil {
		t.Fatal("typed journal wrote through a directory at the account target")
	}
	if info, err := os.Stat(blockedTarget); err != nil || !info.IsDir() {
		t.Fatalf("failed target was altered: info=%v err=%v", info, err)
	}
	if info, err := os.Stat(journal); err != nil || !info.IsDir() {
		t.Fatalf("failed transaction journal must remain recoverable: info=%v err=%v", info, err)
	}
}

func TestJSONStoreCreateAccountRejectsInvalidModelBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	store := &JSONStore{dir: dir}
	for name, account := range map[string]*model.Account{
		"nil account":           nil,
		"missing name":          {PasswordHash: "hash"},
		"missing password hash": {Name: "player"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := store.CreateAccount(account); err == nil {
				t.Fatal("invalid account was created")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("invalid account created files: entries=%v err=%v", entries, err)
			}
		})
	}
}
