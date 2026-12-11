package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ClaimCorruptedCrystal advances the durable weekly start for one channel.
// Instance snapshots preserve this field because the event owns it directly.
func (s *PostgresStore) ClaimCorruptedCrystal(channel byte, startsAt time.Time) (bool, error) {
	occurrence := startsAt.Unix()
	if channel == 0 || s.instanceChannel != 0 && s.instanceChannel != channel || occurrence <= 0 {
		return false, rejectWrite(errors.New("store: invalid corrupted crystal occurrence or channel"))
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return false, rejectWrite(err)
	}
	defer release()
	process := s.leaseProcess.Load()
	if process == nil {
		return false, rejectWrite(errors.New("store: corrupted crystal requires a registered game process"))
	}
	var claimed bool
	err = s.withCertifiedSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		if err := lockLiveGameProcess(ctx, tx, *process); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO instance_channel_state(channel,payload)
			VALUES($1, jsonb_build_object('corruptedCrystalOccurrence', $2::bigint))
			ON CONFLICT(channel) DO UPDATE SET payload=instance_channel_state.payload || EXCLUDED.payload
			WHERE COALESCE((instance_channel_state.payload->>'corruptedCrystalOccurrence')::bigint, 0) < $2`,
			int16(channel), occurrence)
		claimed = tag.RowsAffected() == 1
		return err
	})
	return err == nil && claimed, err
}
