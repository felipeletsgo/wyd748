package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

func writeAccountSnapshots(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot, createOnly bool) error {
	return writeAccountSnapshotsForChannel(ctx, tx, snapshots, createOnly, 0)
}

// certifiedTxWithReconciliation records each attempt's top-level transaction
// ID before its callback. Only a COMMIT that may have reached the server stays
// unknown; its exact ID is then resolved before the result leaves the worker.
func (s *PostgresStore) certifiedTxWithReconciliation(ctx context.Context, begin postgresCriticalBegin,
	run func(context.Context, pgx.Tx) error, budget time.Duration) error {
	return s.certifiedTxWithReconciliationGate(ctx, begin, run, budget, nil)
}

func certifiedSerializableTx(ctx context.Context, begin postgresCriticalBegin,
	run func(context.Context, pgx.Tx) error) error {
	return certifiedSerializableTxWithGate(ctx, begin, run, nil)
}

// loadInstanceRows rebuilds the snapshot root from participant rows.
func loadInstanceRows(ctx context.Context, q instanceRowQuerier) (*model.InstanceStateSnapshot, error) {
	return loadInstanceRowsForChannel(ctx, q, 0)
}
