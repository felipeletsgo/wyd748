package store

import "testing"

func TestValidAccountDirectoryQueryEnforcesSearchAndCursorLengths(t *testing.T) {
	if !ValidAccountDirectoryQuery("", "", 20) ||
		!ValidAccountDirectoryQuery("abcdefghijklm", "abcdefghijkl", 20) {
		t.Fatal("valid directory search or cursor was rejected")
	}
	if ValidAccountDirectoryQuery("abcdefghijklmn", "", 20) ||
		ValidAccountDirectoryQuery("", "abcdefghijklm", 20) ||
		ValidAccountDirectoryQuery("a_b", "", 20) {
		t.Fatal("invalid directory search or cursor was accepted")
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
