//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func createUnreadableInputEntry(t *testing.T, dir, name string) func() {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("locked"), 0o600); err != nil {
		t.Fatal(err)
	}
	utf16Path, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(
		utf16Path,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		_ = syscall.CloseHandle(handle)
	}
}
