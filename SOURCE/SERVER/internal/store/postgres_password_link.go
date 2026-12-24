package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/control"
)

var _ control.PasswordLinkStore = (*PostgresStore)(nil)

// CreatePasswordLink adds a link that wyd_complete_password_reset accepts. The
// link has the same rules as a link from the recovery by email.
func (s *PostgresStore) CreatePasswordLink(ctx context.Context, account string, hash []byte, entry control.AuditEntry) (expires time.Time, err error) {
	if s.readOnly {
		return expires, errors.New("store: PostgreSQL is read-only")
	}
	if len(hash) != 32 {
		return expires, errors.New("store: invalid password link")
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM password_resets WHERE expires_at <= now()`); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO password_resets(token_hash, account_key, credential, expires_at)
			SELECT $2, name_key, sha256(convert_to(payload->>'passwordHash', 'UTF8')), now() + interval '30 minutes'
			FROM accounts WHERE name_key = $1 RETURNING expires_at`, account, hash).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return errAccountMissing
		}
		if err != nil {
			return err
		}
		return appendStaffAudit(ctx, tx, entry)
	})
	return expires, err
}
