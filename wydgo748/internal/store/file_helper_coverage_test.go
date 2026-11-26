package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestDecodeAccountJSONRejectsMalformedAndTrailingContent(t *testing.T) {
	valid, err := json.Marshal(model.Account{Name: "Player", PasswordHash: "hash"})
	if err != nil {
		t.Fatal(err)
	}
	var account model.Account
	if err := decodeAccountJSON(valid, &account); err != nil || account.Name != "Player" {
		t.Fatalf("valid account JSON: account=%+v err=%v", account, err)
	}
	for name, input := range map[string][]byte{
		"malformed":        []byte("{"),
		"unknown field":    []byte(`{"name":"Player","unknown":true}`),
		"second JSON row":  append(append([]byte(nil), valid...), []byte(` {"name":"Other"}`)...),
		"trailing garbage": append(append([]byte(nil), valid...), []byte(" trailing")...),
	} {
		t.Run(name, func(t *testing.T) {
			var got model.Account
			if err := decodeAccountJSON(input, &got); err == nil {
				t.Fatal("invalid or trailing JSON was accepted")
			}
		})
	}
}

func TestJSONStoreAccountNameExistsAndDurableFileFailures(t *testing.T) {
	missing := &JSONStore{dir: filepath.Join(t.TempDir(), "missing")}
	if exists, err := missing.AccountNameExists("player"); err != nil || exists {
		t.Fatalf("missing account directory exists=%t err=%v", exists, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Player.JSON"), []byte("unused"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("unused"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Directory.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	store := &JSONStore{dir: dir}
	for name, want := range map[string]bool{"player": true, "missing": false, "directory": false} {
		exists, err := store.AccountNameExists(name)
		if err != nil || exists != want {
			t.Errorf("AccountNameExists(%q)=%t err=%v, want %t", name, exists, err, want)
		}
	}

	root := t.TempDir()
	blocker := filepath.Join(root, "file-not-directory")
	if err := os.WriteFile(blocker, []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(blocker, "state.json")
	if err := writeFileAtomic(target, []byte("{}")); err == nil {
		t.Fatal("atomic write through a file parent succeeded")
	}
	if err := (&JSONStore{dir: blocker}).writeAccountFile(target, []byte("{}")); err == nil {
		t.Fatal("account write through a file directory succeeded")
	}
	if err := writeSyncedFile(target, []byte("{}"), 0o600); err == nil {
		t.Fatal("synced write through a file parent succeeded")
	}
	if err := syncDirectory(target); err == nil {
		t.Fatal("directory sync accepted a nonexistent path")
	}
}

func TestDurableFileHelpersWriteAndReplaceContents(t *testing.T) {
	root := t.TempDir()
	atomicPath := filepath.Join(root, "nested", "guilds.json")
	if err := writeFileAtomic(atomicPath, []byte("first")); err != nil {
		t.Fatalf("write initial atomic file: %v", err)
	}
	if err := writeFileAtomic(atomicPath, []byte("replacement")); err != nil {
		t.Fatalf("replace atomic file: %v", err)
	}
	if got, err := os.ReadFile(atomicPath); err != nil || string(got) != "replacement" {
		t.Fatalf("atomic contents=%q err=%v", got, err)
	}

	accountDir := filepath.Join(root, "accounts")
	if err := os.Mkdir(accountDir, 0o700); err != nil {
		t.Fatal(err)
	}
	accountPath := filepath.Join(accountDir, "player.json")
	st := &JSONStore{dir: accountDir}
	if err := st.writeAccountFile(accountPath, []byte("old account")); err != nil {
		t.Fatalf("write initial account file: %v", err)
	}
	if err := st.writeAccountFile(accountPath, []byte("new account")); err != nil {
		t.Fatalf("replace account file: %v", err)
	}
	if got, err := os.ReadFile(accountPath); err != nil || string(got) != "new account" {
		t.Fatalf("account contents=%q err=%v", got, err)
	}

	syncedPath := filepath.Join(root, "synced.json")
	if err := os.WriteFile(syncedPath, []byte("long stale contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeSyncedFile(syncedPath, []byte("fresh"), 0o600); err != nil {
		t.Fatalf("write synced file: %v", err)
	}
	if got, err := os.ReadFile(syncedPath); err != nil || string(got) != "fresh" {
		t.Fatalf("synced contents=%q err=%v", got, err)
	}
}

func TestDurableFileHelpersRejectDirectoryTargetsAndRemoveTemporaries(t *testing.T) {
	root := t.TempDir()
	atomicTarget := filepath.Join(root, "atomic-target")
	if err := os.Mkdir(atomicTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(atomicTarget, []byte("replacement")); err == nil {
		t.Fatal("atomic file replaced a directory")
	}
	atomicEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(atomicEntries) != 1 || atomicEntries[0].Name() != "atomic-target" {
		t.Fatalf("atomic write left temporary entries: %v", atomicEntries)
	}

	accountDir := filepath.Join(root, "accounts")
	if err := os.Mkdir(accountDir, 0o700); err != nil {
		t.Fatal(err)
	}
	accountTarget := filepath.Join(accountDir, "account-target")
	if err := os.Mkdir(accountTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (&JSONStore{dir: accountDir}).writeAccountFile(accountTarget, []byte("replacement")); err == nil {
		t.Fatal("account file replaced a directory")
	}
	accountEntries, err := os.ReadDir(accountDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(accountEntries) != 1 || accountEntries[0].Name() != "account-target" {
		t.Fatalf("account write left temporary entries: %v", accountEntries)
	}

	if err := writeSyncedFile(atomicTarget, []byte("replacement"), 0o600); err == nil {
		t.Fatal("synced file writer accepted a directory target")
	}
}

func TestAccountPathResolvesCaseInsensitiveNamesAndMissingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other.json"), []byte("unused"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "PlAyEr.JSON")
	if err := os.WriteFile(want, []byte("unused"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := &JSONStore{dir: dir}
	if got, err := st.accountPath("player"); err != nil || !strings.EqualFold(filepath.Base(got), filepath.Base(want)) {
		t.Fatalf("case-insensitive account path=%q err=%v, want filename %q", got, err, filepath.Base(want))
	}
	if _, err := st.accountPath("missing"); !os.IsNotExist(err) {
		t.Fatalf("missing account path error=%v, want not-exist", err)
	}
}
