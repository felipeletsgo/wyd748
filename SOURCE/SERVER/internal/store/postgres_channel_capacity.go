package store

import (
	"context"
	"time"
)

const capacityTopic = "wyd_channel_capacity_v1"

func (s *PostgresStore) PublishChannelCapacity(ctx context.Context, payload string) error {
	_, err := s.pool.Exec(ctx, `SELECT pg_notify($1,$2)`, capacityTopic, payload)
	return err
}

// Observations expire independently. Wait for the next sample after reconnect.
func (s *PostgresStore) ListenChannelCapacity(ctx context.Context, receive func(string)) {
	for ctx.Err() == nil {
		_ = s.listen(ctx, capacityTopic, func() {}, receive)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
