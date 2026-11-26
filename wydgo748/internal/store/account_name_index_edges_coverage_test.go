package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestCharacterNamesIndexesAccountsAndHandlesMissingDirectory(t *testing.T) {
	missing := &JSONStore{dir: filepath.Join(t.TempDir(), "not-created")}
	names, err := missing.CharacterNames()
	if err != nil || len(names) != 0 {
		t.Fatalf("missing account directory names=%v err=%v", names, err)
	}

	dir := t.TempDir()
	st := &JSONStore{dir: dir}
	account := &model.Account{Name: "Index", Chars: []model.Char{validStoredChar("CaseSensitive", 0), model.Char{}}}
	contents, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.json"), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "nested.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not an account"), 0o600); err != nil {
		t.Fatal(err)
	}

	names, err = st.CharacterNames()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatalf("indexed names=%v, want one non-empty character", names)
	}
	if _, ok := names["casesensitive"]; !ok {
		t.Fatalf("character name was not normalized: %v", names)
	}
}

func TestCharacterNameReadersRejectDirectoryAndMalformedAccountFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "accounts")
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := &JSONStore{dir: dir}
	if _, err := st.CharacterNameExists("name"); err == nil {
		t.Fatal("CharacterNameExists accepted a file as its directory")
	}
	if exists, err := st.AccountNameExists("account"); err != nil || exists {
		t.Fatalf("account lookup on a non-directory path exists=%v err=%v", exists, err)
	}

	badDir := filepath.Join(root, "broken-accounts")
	if err := os.Mkdir(badDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	badStore := &JSONStore{dir: badDir}
	if _, err := badStore.CharacterNames(); err == nil {
		t.Fatal("CharacterNames ignored malformed JSON")
	}
	if _, err := badStore.CharacterNameExists("name"); err == nil {
		t.Fatal("CharacterNameExists ignored malformed JSON")
	}
}

func TestCharacterNameExistsRejectsInvalidAccountModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "invalid.json"), []byte(`{"name":"invalid","chars":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&JSONStore{dir: dir}).CharacterNameExists("name"); err == nil {
		t.Fatal("CharacterNameExists indexed an account without a password hash")
	}
}
