package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Durable channel tickets (DOCS/server/server-correction-plan.md, W9 phase 2).
// The source reserves a ticket before the final write and activates it after
// the write commits. The target channel consumes the active ticket
// in the same transaction that claims the account lease. Only a hash of the
// token is stored. A pending ticket blocks other logins of the account until
// it is consumed or expires.

const postgresChannelTicketsSchema = `
CREATE TABLE IF NOT EXISTS channel_tickets (
    token_hash       bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    account_key      text NOT NULL CHECK (length(account_key) BETWEEN 1 AND 64),
    channel          smallint NOT NULL CHECK (channel BETWEEN 1 AND 255),
    slot             smallint NOT NULL CHECK (slot BETWEEN 0 AND 3),
    expires_at       timestamptz NOT NULL,
    consumed_by      text,
    consumed_session bigint,
    reserved_by text,
    reserved_session bigint
);
CREATE UNIQUE INDEX IF NOT EXISTS channel_tickets_pending_idx
    ON channel_tickets(account_key) WHERE consumed_by IS NULL;`

// ChannelTicketReservation binds a ticket to the source account lease.
type ChannelTicketReservation struct {
	Hash          []byte
	Account       string
	Channel       byte
	Slot          int
	SourceProcess string
	SourceSession int64
}

var (
	// ErrChannelTransferPending refuses a second transfer or a plain login
	// while a ticket of the account waits.
	ErrChannelTransferPending = errors.New("store: a channel transfer of the account is pending")
	// ErrChannelTicketInvalid refuses an unknown, expired, consumed or
	// mismatched ticket.
	ErrChannelTicketInvalid = errors.New("store: channel ticket is not valid")
)

// ReserveChannelTicket prevents another transfer while the final write runs.
// The destination cannot consume a reservation.
func (s *PostgresStore) ReserveChannelTicket(parent context.Context, ticket ChannelTicketReservation, ttl time.Duration) error {
	key, err := postgresAccountKey(ticket.Account)
	if err != nil {
		return err
	}
	ctx, cancel := s.postgresOperationContext(parent)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := lockLiveGameProcess(ctx, tx, ticket.SourceProcess); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM channel_tickets WHERE account_key=$1
		AND (consumed_by IS NOT NULL OR expires_at <= clock_timestamp())`, key); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO channel_tickets(token_hash,account_key,channel,slot,expires_at,reserved_by,reserved_session)
		VALUES($1,$2,$3,$4,clock_timestamp() + make_interval(secs => $5),$6,$7)`,
		ticket.Hash, key, int16(ticket.Channel), int16(ticket.Slot), ttl.Seconds(), ticket.SourceProcess, ticket.SourceSession)
	if isUniqueViolation(err) {
		return ErrChannelTransferPending
	}
	if err != nil {
		return err
	}
	if err := lockChannelTicketSourceLease(ctx, tx, key, ticket); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ActivateChannelTicket starts the destination lifetime after the final save.
// An aged reservation can activate if it still exists and the source owns it.
func (s *PostgresStore) ActivateChannelTicket(parent context.Context, ticket ChannelTicketReservation, ttl time.Duration) error {
	key, err := postgresAccountKey(ticket.Account)
	if err != nil {
		return err
	}
	ctx, cancel := s.postgresOperationContext(parent)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := lockLiveGameProcess(ctx, tx, ticket.SourceProcess); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE channel_tickets SET reserved_by=NULL, reserved_session=NULL,
		expires_at=clock_timestamp() + make_interval(secs => $5)
		WHERE token_hash=$1 AND account_key=$2 AND reserved_by=$3 AND reserved_session=$4 AND consumed_by IS NULL`,
		ticket.Hash, key, ticket.SourceProcess, ticket.SourceSession, ttl.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrChannelTicketInvalid
	}
	if err := lockChannelTicketSourceLease(ctx, tx, key, ticket); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Lock the lease after the ticket row, as in destination consumption.
func lockChannelTicketSourceLease(ctx context.Context, tx pgx.Tx, key string, ticket ChannelTicketReservation) error {
	var owned bool
	err := tx.QueryRow(ctx, `SELECT true FROM account_leases
		WHERE account_key=$1 AND process=$2 AND session=$3 FOR SHARE`, key, ticket.SourceProcess, ticket.SourceSession).Scan(&owned)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAccountLeaseFenced
	}
	return err
}

// ChannelTicketValid reports whether the ticket can admit the account on the
// channel. It does not consume the ticket.
func (s *PostgresStore) ChannelTicketValid(tokenHash []byte, account string, channel byte) (bool, error) {
	key, err := postgresAccountKey(account)
	if err != nil {
		return false, nil
	}
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	var valid bool
	err = s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channel_tickets WHERE token_hash=$1
		AND account_key=$2 AND channel=$3 AND reserved_by IS NULL AND consumed_by IS NULL AND expires_at > clock_timestamp())`,
		tokenHash, key, int16(channel)).Scan(&valid)
	return valid, err
}

// ClaimAccountLeaseWithTicket consumes the ticket and gives the account lease
// to this process and session in one transaction. It returns the character
// slot of the ticket. The account does not count against its own origin, so a
// player at the limit can change channel. A refusal keeps the ticket unused.
func (s *PostgresStore) ClaimAccountLeaseWithTicket(account, process string, channel byte, session int64, tokenHash []byte, origin LeaseOrigin) (int, error) {
	key, err := postgresAccountKey(account)
	if err != nil {
		return 0, err
	}
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := lockLiveGameProcess(ctx, tx, process); err != nil {
		return 0, err
	}
	var slot int16
	err = tx.QueryRow(ctx, `UPDATE channel_tickets SET consumed_by=$4, consumed_session=$5
		WHERE token_hash=$1 AND account_key=$2 AND channel=$3 AND reserved_by IS NULL AND consumed_by IS NULL AND expires_at > clock_timestamp()
		RETURNING slot`, tokenHash, key, int16(channel), process, session).Scan(&slot)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrChannelTicketInvalid
	}
	if err != nil {
		return 0, err
	}
	if _, err := claimAccountLeaseTx(ctx, tx, key, process, channel, session, true); err != nil {
		return 0, err
	}
	if err := s.bindLeaseOriginTx(ctx, tx, key, origin); err != nil {
		return 0, err
	}
	return int(slot), tx.Commit(ctx)
}

// CancelChannelTicket removes an unconsumed ticket that the source could not
// deliver.
func (s *PostgresStore) CancelChannelTicket(tokenHash []byte) error {
	ctx, cancel := s.postgresContext()
	defer cancel()
	_, err := s.pool.Exec(ctx, `DELETE FROM channel_tickets WHERE token_hash=$1 AND consumed_by IS NULL`, tokenHash)
	return err
}
