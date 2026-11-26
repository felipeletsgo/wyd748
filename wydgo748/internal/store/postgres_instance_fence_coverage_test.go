package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNewGameInstanceNameCoversRandomSuccessAndFailure(t *testing.T) {
	name, err := newGameInstanceName(2)
	if err != nil || !strings.HasPrefix(name, "wydgo-game/ch2/") || len(strings.TrimPrefix(name, "wydgo-game/ch2/")) != 16 {
		t.Fatalf("newGameInstanceName() = %q, %v; want a channel-scoped 16-digit random suffix", name, err)
	}

	name, err = newGameInstanceNameWithReader(1, func(id []byte) (int, error) {
		if len(id) != 8 {
			t.Fatalf("random ID buffer has length %d, want 8", len(id))
		}
		for i := range id {
			id[i] = 0xab
		}
		return len(id), nil
	})
	if err != nil || name != "wydgo-game/ch1/abababababababab" {
		t.Fatalf("deterministic game instance name = %q, %v", name, err)
	}

	wantErr := errors.New("random source unavailable")
	if name, err := newGameInstanceNameWithReader(0, func([]byte) (int, error) { return 0, wantErr }); name != "" || !errors.Is(err, wantErr) {
		t.Fatalf("random source failure returned name=%q err=%v", name, err)
	}
}

func TestFencePreviousGameInstancesReportsClosedPool(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	terminated, err := fencePreviousGameInstances(context.Background(), pool, "self", 1)
	if err == nil || terminated != 0 || !strings.Contains(err.Error(), "terminate previous game instance backends") {
		t.Fatalf("fencePreviousGameInstances() = %d, %v; want initial query failure", terminated, err)
	}
}
