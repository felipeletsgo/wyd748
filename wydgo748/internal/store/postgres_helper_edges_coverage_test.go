package store

import "testing"

func TestValidDirectoryKeyEnforcesMaximumLength(t *testing.T) {
	if !validDirectoryKey("abcdefghijkl", false) {
		t.Fatal("valid 12-character directory key was rejected")
	}
	if validDirectoryKey("abcdefghijklm", false) {
		t.Fatal("13-character directory key was accepted")
	}
}

func TestLatestJobChecksRejectMissingPayloads(t *testing.T) {
	store := &PostgresStore{}
	if store.isLatestAccountJob(postgresWriteJob{}) {
		t.Fatal("account job without a snapshot was reported as latest")
	}
	if store.isLatestCharStateJob(postgresWriteJob{}) {
		t.Fatal("character-state job without a snapshot was reported as latest")
	}
}
