package store

import (
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestJSONCreateAccountRejectsFileAsAccountDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "accounts")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := &JSONStore{dir: dir, itemOwners: make(map[string]itemUIDOwner)}
	account := &model.Account{Name: "ReadFailure", PasswordHash: "hash"}
	if err := st.CreateAccount(account); err == nil {
		t.Fatal("CreateAccount accepted a file as its account directory")
	}
	if got, err := os.ReadFile(dir); err != nil || string(got) != "not a directory" {
		t.Fatalf("account directory blocker changed: contents=%q err=%v", got, err)
	}
}

func TestJSONCreateAccountReturnsDirectoryCreationFailure(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(parent, []byte("file blocks account directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := &JSONStore{dir: filepath.Join(parent, "accounts"), itemOwners: make(map[string]itemUIDOwner)}
	account := &model.Account{Name: "MkdirFailure", PasswordHash: "hash"}
	if err := st.CreateAccount(account); err == nil {
		t.Fatal("CreateAccount ignored a directory creation failure")
	}
}

func TestJSONCreateAccountRejectsIndexedItemUIDConflict(t *testing.T) {
	const uid = "00112233445566778899aabbccddeeff"
	st := &JSONStore{
		dir:        t.TempDir(),
		itemOwners: map[string]itemUIDOwner{uid: {Account: "another", Location: "cargo[0]"}},
	}
	account := &model.Account{Name: "UIDConflict", PasswordHash: "hash"}
	account.Cargo[0] = model.Item{Index: 401, UID: uid}
	if err := st.CreateAccount(account); err == nil {
		t.Fatal("CreateAccount accepted an item UID already owned by another account")
	}
	if _, err := os.Stat(st.path(account.Name)); !os.IsNotExist(err) {
		t.Fatalf("rejected account was written: stat error=%v", err)
	}
}
