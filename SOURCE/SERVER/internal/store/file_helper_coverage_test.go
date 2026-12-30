package store

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func TestDurableFileHelpersReportInvalidParents(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file-not-directory")
	if err := os.WriteFile(blocker, []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(blocker, "state.json")
	if err := writeFileAtomic(target, []byte("{}")); err == nil {
		t.Fatal("atomic write through a file parent succeeded")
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
}
