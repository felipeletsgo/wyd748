package store

import (
	"testing"
)

func TestPostgresFenceSetReclaimsKeys(t *testing.T) {
	var fences postgresFenceSet
	unlock := fences.lock("bravo", "alpha", "alpha", "")
	fences.mu.Lock()
	if len(fences.entries) != 2 {
		fences.mu.Unlock()
		t.Fatalf("fences materializados=%d, esperado=2", len(fences.entries))
	}
	fences.mu.Unlock()
	unlock()
	fences.mu.Lock()
	remaining := len(fences.entries)
	fences.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("fences vazaram depois do unlock: %d", remaining)
	}
}
