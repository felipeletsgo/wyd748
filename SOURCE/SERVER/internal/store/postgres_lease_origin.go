package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EXTENSAO_COORDENADA: the limit of accounts per network address covers every
// channel process, because all of them claim their leases here.

// LeaseOrigin is the network that claims an account and its account limit.
// The zero value has no limit and records no origin.
type LeaseOrigin struct {
	// Key is the limit key of the address: an IPv4 address or an IPv6 /64.
	Key   string
	Limit int
}

// ErrLeaseOriginLimit refuses a claim from a network at its account limit.
var ErrLeaseOriginLimit = errors.New("store: the network already uses its account limit")

// leaseOriginKey derives the hash key from the database password. All channels
// share that credential, and a database copy does not contain it.
func leaseOriginKey(pool *pgxpool.Pool) [32]byte {
	secret := "wydgo account lease origin v1\x00"
	if pool != nil {
		secret += pool.Config().ConnConfig.Password
	}
	return sha256.Sum256([]byte(secret))
}

func (s *PostgresStore) leaseOriginHash(origin LeaseOrigin) []byte {
	if origin.Key == "" || origin.Limit <= 0 {
		return nil
	}
	mac := hmac.New(sha256.New, s.originKey[:])
	mac.Write([]byte(origin.Key))
	return mac.Sum(nil)
}

// bindLeaseOriginTx records the origin of a lease that this transaction
// claimed, and refuses it when other accounts already fill the limit. Claims
// of one origin run in sequence until commit. This lock comes after the lease
// row lock, and its owner waits for no other row, so claims cannot deadlock.
// A lease of a stopped process does not use a place.
func (s *PostgresStore) bindLeaseOriginTx(ctx context.Context, tx pgx.Tx, account string, origin LeaseOrigin) error {
	hash := s.leaseOriginHash(origin)
	if hash != nil {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(binary.BigEndian.Uint64(hash))); err != nil {
			return err
		}
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_leases l JOIN game_processes p ON p.process = l.process
			WHERE l.origin_hash=$1 AND l.account_key<>$2 AND p.heartbeat_at >= clock_timestamp() - make_interval(secs => $3)`,
			hash, account, AccountLeaseStaleAfter.Seconds()).Scan(&others); err != nil {
			return err
		}
		if others >= origin.Limit {
			return ErrLeaseOriginLimit
		}
	}
	_, err := tx.Exec(ctx, `UPDATE account_leases SET origin_hash=$2 WHERE account_key=$1`, account, hash)
	return err
}
