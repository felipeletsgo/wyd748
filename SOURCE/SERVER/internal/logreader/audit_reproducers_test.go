package logreader

import (
	"testing"
)

func TestAuditReproducerSanitizeNonCSIEscapeSwallowsFollowingText(t *testing.T) {
	const (
		input = "\x1b7hello@world"
		want  = "hello@world"
	)
	got := Sanitize(input)
	if got != want {
		t.Fatalf("Sanitize(%q) = %q, want %q", input, got, want)
	}
}
