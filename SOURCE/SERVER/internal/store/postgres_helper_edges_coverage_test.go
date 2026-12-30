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
