package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingAtomicWriteFile struct {
	file       *os.File
	failAt     string
	failure    error
	closeCalls int
}

func (f *failingAtomicWriteFile) Name() string { return f.file.Name() }
func (f *failingAtomicWriteFile) Chmod(mode os.FileMode) error {
	if f.failAt == "chmod" {
		return f.failure
	}
	return f.file.Chmod(mode)
}
func (f *failingAtomicWriteFile) Write(data []byte) (int, error) {
	if f.failAt == "write" {
		return 0, f.failure
	}
	return f.file.Write(data)
}
func (f *failingAtomicWriteFile) Sync() error {
	if f.failAt == "sync" {
		return f.failure
	}
	return f.file.Sync()
}
func (f *failingAtomicWriteFile) Close() error {
	f.closeCalls++
	err := f.file.Close()
	if f.failAt == "close" {
		return f.failure
	}
	return err
}

func TestAtomicFileWriteReturnsEveryInjectedPersistenceFailure(t *testing.T) {
	for _, stage := range []string{"create", "chmod", "write", "sync", "close", "rename", "directory sync"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "state.json")
			failure := errors.New("injected " + stage + " failure")
			var created *failingAtomicWriteFile
			ops := systemAtomicFileOps()
			ops.createTemp = func(dir, pattern string) (atomicWriteFile, error) {
				file, err := os.CreateTemp(dir, pattern)
				if err != nil {
					return nil, err
				}
				created = &failingAtomicWriteFile{file: file, failAt: stage, failure: failure}
				if stage == "create" {
					_ = file.Close()
					_ = os.Remove(file.Name())
					return nil, failure
				}
				return created, nil
			}
			if stage == "rename" {
				ops.rename = func(string, string) error { return failure }
			}
			if stage == "directory sync" {
				ops.syncDirectory = func(string) error { return failure }
			}

			err := writeAtomicInExistingDir(root, target, []byte("state"), ops)
			if !errors.Is(err, failure) {
				t.Fatalf("write error=%v, want %v", err, failure)
			}
			if stage != "create" && created.closeCalls != 1 {
				t.Fatalf("temporary file close calls=%d", created.closeCalls)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.Contains(entry.Name(), ".tmp-") {
					t.Fatalf("temporary file was not removed: %s", entry.Name())
				}
			}
			if stage == "directory sync" {
				if got, err := os.ReadFile(target); err != nil || string(got) != "state" {
					t.Fatalf("renamed target=%q err=%v", got, err)
				}
			} else if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatalf("target exists after %s failure: err=%v", stage, err)
			}
		})
	}
}

type failingSyncWriteFile struct {
	failAt     string
	failure    error
	closeCalls int
}

func (f *failingSyncWriteFile) Write(data []byte) (int, error) {
	if f.failAt == "write" {
		return 0, f.failure
	}
	return len(data), nil
}
func (f *failingSyncWriteFile) Sync() error {
	if f.failAt == "sync" {
		return f.failure
	}
	return nil
}
func (f *failingSyncWriteFile) Close() error {
	f.closeCalls++
	if f.failAt == "close" {
		return f.failure
	}
	return nil
}

func TestSyncedFileWriteReturnsEveryInjectedPersistenceFailure(t *testing.T) {
	for _, stage := range []string{"open", "write", "sync", "close"} {
		t.Run(stage, func(t *testing.T) {
			failure := errors.New("injected " + stage + " failure")
			var opened *failingSyncWriteFile
			open := func(path string, flags int, mode os.FileMode) (syncWriteFile, error) {
				if path != "state.json" || flags != os.O_WRONLY|os.O_CREATE|os.O_TRUNC || mode != 0o600 {
					t.Fatalf("open arguments: path=%q flags=%d mode=%o", path, flags, mode)
				}
				if stage == "open" {
					return nil, failure
				}
				opened = &failingSyncWriteFile{failAt: stage, failure: failure}
				return opened, nil
			}
			err := writeSyncedFileWithOpen("state.json", []byte("state"), 0o600, open)
			if !errors.Is(err, failure) {
				t.Fatalf("write error=%v, want %v", err, failure)
			}
			if stage == "open" {
				if opened != nil {
					t.Fatal("file opened after injected open failure")
				}
				return
			}
			wantCloseCalls := 1
			if opened.closeCalls != wantCloseCalls {
				t.Fatalf("file close calls=%d, want %d", opened.closeCalls, wantCloseCalls)
			}
		})
	}
}
