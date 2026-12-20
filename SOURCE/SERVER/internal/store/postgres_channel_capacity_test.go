package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestChannelCapacityPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("isolated database required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &PostgresStore{pool: pool}
	received := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ListenChannelCapacity(ctx, func(payload string) {
			select {
			case received <- payload:
			case <-ctx.Done():
			}
		})
	}()
	defer func() { cancel(); <-done }()
	const sample = "2 399 400 100"
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := s.PublishChannelCapacity(ctx, sample); err != nil {
				t.Fatal(err)
			}
		case payload := <-received:
			if payload != sample {
				t.Fatal(payload)
			}
			return
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
