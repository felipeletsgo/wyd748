package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestCharacterNameExistsHandlesMissingAndIgnoredEntries(t *testing.T) {
	missing := &JSONStore{dir: filepath.Join(t.TempDir(), "accounts")}
	if exists, err := missing.CharacterNameExists("Knight"); err == nil || exists {
		t.Fatalf("missing account directory result: exists=%t err=%v", exists, err)
	}
	if names, err := missing.CharacterNames(); err != nil || len(names) != 0 {
		t.Fatalf("missing character-name directory result: names=%v err=%v", names, err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	account := postgresTestAccount("knight-account", "Knight", model.Item{})
	account.Chars[0].UID = "11111111111111111111111111111111"
	raw, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "account.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	store := &JSONStore{dir: dir}
	if exists, err := store.CharacterNameExists("knight"); err != nil || !exists {
		t.Fatalf("case-insensitive character lookup: exists=%t err=%v", exists, err)
	}
	if exists, err := store.CharacterNameExists("Missing"); err != nil || exists {
		t.Fatalf("absent character lookup: exists=%t err=%v", exists, err)
	}
}

func TestCharacterNameExistsRejectsAccountThatFailsValidation(t *testing.T) {
	dir := t.TempDir()
	raw, err := json.Marshal(&model.Account{PasswordHash: "hash"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "invalid.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if exists, err := (&JSONStore{dir: dir}).CharacterNameExists("Knight"); err == nil || exists {
		t.Fatalf("invalid account was accepted during character lookup: exists=%t err=%v", exists, err)
	}
}
