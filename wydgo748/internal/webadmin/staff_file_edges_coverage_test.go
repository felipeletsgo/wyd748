package webadmin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadStaffRejectsOversizedTrailingAndEmptyCapabilityFiles(t *testing.T) {
	dir := t.TempDir()
	oversized := filepath.Join(dir, "oversized.json")
	if err := os.WriteFile(oversized, make([]byte, 32769), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadStaff(oversized); err == nil || err.Error() != "invalid staff file" {
		t.Fatalf("oversized staff file: %v", err)
	}

	trailing := filepath.Join(dir, "trailing.json")
	if err := os.WriteFile(trailing, []byte(`{"operator":{"capabilities":["server.status"]}} {}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadStaff(trailing); err == nil || err.Error() != "trailing staff JSON" {
		t.Fatalf("trailing staff JSON: %v", err)
	}

	empty := filepath.Join(dir, "empty-capabilities.json")
	if err := os.WriteFile(empty, []byte(`{"operator":{"capabilities":[]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadStaff(empty); err == nil || !strings.Contains(err.Error(), "invalid capabilities") {
		t.Fatalf("empty staff capabilities: %v", err)
	}
}
