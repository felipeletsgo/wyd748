package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
)

// SaveCriticalAccounts is the account-only adapter for the World coordinator.
// It distinguishes a definite transaction rejection from an unknown outcome and
// never splits its accounts.
func (s *PostgresStore) SaveCriticalAccounts(accounts ...*model.Account) (err error) {
	writeStarted := false
	defer func() {
		if err != nil && !writeStarted {
			err = rejectWrite(err)
		}
	}()
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	if len(accounts) == 0 {
		return errors.New("store: critical account write requires participants")
	}
	for _, account := range accounts {
		if account == nil {
			return errors.New("store: critical account write has a nil participant")
		}
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlock := s.accountFences.lock(accountModelKeys(accounts...)...)
	defer unlock()
	snapshots, err := snapshotAccounts(accounts...)
	if err != nil {
		return err
	}
	s.forgetUnchanged(accountSnapshotKeys(snapshots), nil)
	writeStarted = true
	return s.withGatedCertifiedSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		return s.persistAccountSnapshots(ctx, tx, snapshots, false)
	})
}
