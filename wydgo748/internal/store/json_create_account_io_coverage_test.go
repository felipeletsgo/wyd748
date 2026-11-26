package store

import (
	"errors"
	"io"
	"os"
	"testing"

	"wydgo/internal/model"
)

type injectedAccountCreateFile struct {
	path       string
	failAt     string
	failure    error
	closeCalls int
}

func (f *injectedAccountCreateFile) Name() string { return f.path }
func (f *injectedAccountCreateFile) Write(data []byte) (int, error) {
	switch f.failAt {
	case "write":
		return 0, f.failure
	case "short write":
		return len(data) - 1, nil
	default:
		return len(data), nil
	}
}
func (f *injectedAccountCreateFile) Sync() error {
	if f.failAt == "sync" {
		return f.failure
	}
	return nil
}
func (f *injectedAccountCreateFile) Close() error {
	f.closeCalls++
	if f.failAt == "close" {
		return f.failure
	}
	return nil
}

func TestJSONCreateAccountCoversInjectedFileFailures(t *testing.T) {
	for _, stage := range []string{"account lookup", "directory creation", "open", "existing file", "write", "short write", "sync", "close"} {
		t.Run(stage, func(t *testing.T) {
			failure := errors.New("injected " + stage + " failure")
			store := &JSONStore{
				dir: t.TempDir(),
				itemOwners: map[string]itemUIDOwner{
					"preserved": {Account: "existing", Location: "cargo[0]"},
				},
			}
			ops := systemAccountCreateFileOps(store)
			ops.accountNameExists = func(string) (bool, error) {
				if stage == "account lookup" {
					return false, failure
				}
				return false, nil
			}
			ops.mkdirAll = func(string, os.FileMode) error {
				if stage == "directory creation" {
					return failure
				}
				return os.MkdirAll(store.dir, 0o755)
			}

			var opened *injectedAccountCreateFile
			openCalls := 0
			ops.openFile = func(path string, flags int, mode os.FileMode) (accountCreateFile, error) {
				openCalls++
				if path != store.path("new-account") || flags != os.O_WRONLY|os.O_CREATE|os.O_EXCL || mode != 0o644 {
					t.Fatalf("open arguments: path=%q flags=%d mode=%o", path, flags, mode)
				}
				if stage == "open" {
					return nil, failure
				}
				if stage == "existing file" {
					return nil, os.ErrExist
				}
				opened = &injectedAccountCreateFile{path: path, failAt: stage, failure: failure}
				return opened, nil
			}

			removed := []string{}
			ops.remove = func(path string) error {
				removed = append(removed, path)
				return nil
			}

			err := store.createAccountWithFileOps(&model.Account{Name: "new-account", PasswordHash: "hash"}, ops)
			want := failure
			if stage == "existing file" {
				want = ErrAccountExists
			} else if stage == "short write" {
				want = io.ErrShortWrite
			}
			if !errors.Is(err, want) {
				t.Fatalf("create error=%v, want %v", err, want)
			}

			wantOpenCalls := 1
			if stage == "account lookup" || stage == "directory creation" {
				wantOpenCalls = 0
			}
			if openCalls != wantOpenCalls {
				t.Fatalf("open calls=%d, want %d", openCalls, wantOpenCalls)
			}
			wantRemovals := 0
			if stage == "write" || stage == "short write" || stage == "sync" || stage == "close" {
				wantRemovals = 1
			}
			if len(removed) != wantRemovals {
				t.Fatalf("cleanup removals=%v, want %d", removed, wantRemovals)
			}
			if opened != nil && opened.closeCalls != 1 {
				t.Fatalf("file close calls=%d, want 1", opened.closeCalls)
			}
			if owner := store.itemOwners["preserved"]; owner.Account != "existing" || owner.Location != "cargo[0]" || len(store.itemOwners) != 1 {
				t.Fatalf("failed creation changed UID index: %v", store.itemOwners)
			}
		})
	}
}
