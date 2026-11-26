//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func createUnreadableInputEntry(t *testing.T, dir, name string) func() {
	t.Helper()
	linkPath := filepath.Join(dir, name)
	if err := os.Symlink(filepath.Join(dir, "missing-target"), linkPath); err != nil {
		t.Fatal(err)
	}
	return func() {}
}
