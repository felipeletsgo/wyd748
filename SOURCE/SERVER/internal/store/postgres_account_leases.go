package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"expvar"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Account ownership leases (DOCS/server/server-correction-plan.md, W9 phase 1).
// Each game process registers itself with a heartbeat; each signed-in account
// has one lease naming its process, channel and session. A lease of another
// live process refuses the login; a lease whose process stopped beating is
// taken over. With one process this mirrors the in-memory claim, and it is
// what keeps login single once channels run in separate processes.

const postgresAccountLeasesSchema = `
CREATE TABLE IF NOT EXISTS game_processes (
    process      text PRIMARY KEY CHECK (length(process) BETWEEN 1 AND 80),
    started_at   timestamptz NOT NULL DEFAULT now(),
    heartbeat_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS account_leases (
    account_key text PRIMARY KEY CHECK (length(account_key) BETWEEN 1 AND 64),
    process     text NOT NULL CHECK (length(process) BETWEEN 1 AND 80),
    channel     smallint NOT NULL CHECK (channel BETWEEN 0 AND 255),
    session     bigint NOT NULL,
    claimed_at  timestamptz NOT NULL DEFAULT now(),
    origin_hash bytea CHECK (origin_hash IS NULL OR octet_length(origin_hash) = 32)
);
CREATE INDEX IF NOT EXISTS account_leases_process_idx ON account_leases(process);
CREATE INDEX IF NOT EXISTS account_leases_origin_idx ON account_leases(origin_hash) WHERE origin_hash IS NOT NULL;`

// AccountLeaseStaleAfter is how long a process may miss heartbeats before
// another process takes over its leases. Heartbeats run every third of it.
const AccountLeaseStaleAfter = 30 * time.Second

var (
	// ErrGameProcessFenced means the database retired this process generation.
	ErrGameProcessFenced = errors.New("store: game process registration was revoked")
	errGameProcessStale  = errors.New("store: game process heartbeat expired")
)

// Serialize registration so overlapping replacements cannot each keep a row.
const gameProcessRegistrationLock int64 = 0x5759444c45415345

// RegisterGameProcess records this process. Exclusive registration revokes
// only the processes in its startup fence scope. Otherwise it removes stale
// registrations. Both modes clean up the leases of removed processes.
func (s *PostgresStore) RegisterGameProcess() (string, error) {
	name, exclusive := s.gameInstance, s.gameInstance != ""
	if name == "" {
		var id [8]byte
		if _, err := rand.Read(id[:]); err != nil {
			return "", err
		}
		name = gameInstanceApplicationPrefix + hex.EncodeToString(id[:])
	}
	ctx, cancel := s.postgresContext()
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, gameProcessRegistrationLock); err != nil {
		return "", err
	}
	// A fenced store has one identity for its lifetime, including after replacement.
	if exclusive && s.leaseProcess.Load() != nil {
		return "", errors.New("store: game process already registered")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO game_processes(process) VALUES($1)`, name); err != nil {
		return "", err
	}
	// Exclusive registration must leave peer identities available to renew
	// after an outage, even when their leases were eligible for takeover.
	if _, err := tx.Exec(ctx, `DELETE FROM game_processes WHERE process <> $2
		AND (($4 AND (NOT $5 OR process LIKE $1 OR process ~ '^wydgo-game/[0-9a-f]+$'))
			OR (NOT $4 AND heartbeat_at < now() - make_interval(secs => $3)))`,
		gameInstancePrefix(s.fenceChannel)+"%", name, AccountLeaseStaleAfter.Seconds(), exclusive, s.fenceChannel != 0); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM account_leases l WHERE NOT EXISTS (
		SELECT 1 FROM game_processes p WHERE p.process = l.process)`); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	s.leaseProcess.Store(&name)
	return name, nil
}

// HeartbeatGameProcess renews an existing process generation.
func (s *PostgresStore) HeartbeatGameProcess(parent context.Context, process string) error {
	ctx, cancel := s.postgresOperationContext(parent)
	defer cancel()
	tag, err := s.pool.Exec(ctx, `UPDATE game_processes SET heartbeat_at=clock_timestamp() WHERE process=$1`, process)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrGameProcessFenced
	}
	return nil
}

// Lock the generation before any account or ticket row. Replacement waits
// for transactions that acquired this lock. Renewal can update the timestamp.
func lockLiveGameProcess(ctx context.Context, tx pgx.Tx, process string) error {
	var live bool
	err := tx.QueryRow(ctx, `SELECT heartbeat_at >= clock_timestamp() - make_interval(secs => $2)
		FROM game_processes WHERE process=$1 FOR KEY SHARE`, process, AccountLeaseStaleAfter.Seconds()).Scan(&live)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGameProcessFenced
	}
	if err != nil {
		return err
	}
	if !live {
		return errGameProcessStale
	}
	return nil
}

// ClaimAccountLease gives the account to this process and session. It
// returns the owning process when another live process holds the account,
// ErrChannelTransferPending while a channel ticket of the account waits, and
// ErrLeaseOriginLimit when the origin already uses its account limit.
func (s *PostgresStore) ClaimAccountLease(account, process string, channel byte, session int64, origin LeaseOrigin) (string, error) {
	key, err := postgresAccountKey(account)
	if err != nil {
		return "", err
	}
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := lockLiveGameProcess(ctx, tx, process); err != nil {
		return "", err
	}
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channel_tickets
		WHERE account_key=$1 AND consumed_by IS NULL AND expires_at > now())`, key).Scan(&pending); err != nil {
		return "", err
	}
	if pending {
		return "", ErrChannelTransferPending
	}
	owner, err := claimAccountLeaseTx(ctx, tx, key, process, channel, session, false)
	if err != nil || owner != "" {
		return owner, err
	}
	if err := s.bindLeaseOriginTx(ctx, tx, key, origin); err != nil {
		return "", err
	}
	return "", tx.Commit(ctx)
}

// claimAccountLeaseTx claims the lease in tx. With force, a live owner is
// replaced too: a consumed channel ticket proves that the source gave up the
// account after its final write.
func claimAccountLeaseTx(ctx context.Context, tx pgx.Tx, key, process string, channel byte, session int64, force bool) (string, error) {
	var owner string
	var alive bool
	err := tx.QueryRow(ctx, `SELECT l.process, COALESCE(p.heartbeat_at >= now() - make_interval(secs => $2), false)
		FROM account_leases l LEFT JOIN game_processes p ON p.process = l.process
		WHERE l.account_key=$1 FOR UPDATE OF l`, key, AccountLeaseStaleAfter.Seconds()).Scan(&owner, &alive)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		tag, err := tx.Exec(ctx, `INSERT INTO account_leases(account_key,process,channel,session) VALUES($1,$2,$3,$4)
			ON CONFLICT(account_key) DO UPDATE SET channel=EXCLUDED.channel,session=EXCLUDED.session,claimed_at=now()
			WHERE account_leases.process=EXCLUDED.process`, key, process, int16(channel), session)
		if err != nil {
			return "", err
		}
		// A concurrent claim may have inserted first; read and lock the winner.
		if err := tx.QueryRow(ctx, `SELECT process FROM account_leases WHERE account_key=$1 FOR UPDATE`, key).Scan(&owner); err != nil {
			return "", err
		}
		if owner == process {
			if tag.String() == "INSERT 0 0" {
				if _, err := tx.Exec(ctx, `UPDATE account_leases SET process=$2,channel=$3,session=$4,claimed_at=now()
					WHERE account_key=$1`, key, process, int16(channel), session); err != nil {
					return "", err
				}
			}
			return "", nil
		}
		if !force {
			return owner, nil
		}
		return "", errors.New("store: account lease changed during a channel transfer")
	case err != nil:
		return "", err
	case owner != process && alive && !force:
		return owner, nil
	}
	// Ours, a stopped process, or a consumed transfer: take it for this session.
	if _, err := tx.Exec(ctx, `UPDATE account_leases SET process=$2,channel=$3,session=$4,claimed_at=now()
		WHERE account_key=$1`, key, process, int16(channel), session); err != nil {
		return "", err
	}
	return "", nil
}

// ReleaseAccountLease ends one session's lease. A later session's claim of
// the same account is kept.
func (s *PostgresStore) ReleaseAccountLease(account, process string, session int64) error {
	key, err := postgresAccountKey(account)
	if err != nil {
		return err
	}
	ctx, cancel := s.postgresContext()
	defer cancel()
	_, err = s.pool.Exec(ctx, `DELETE FROM account_leases WHERE account_key=$1 AND process=$2 AND session=$3`,
		key, process, session)
	return err
}

// ReconcileAccountLeases removes this process's leases for accounts it no
// longer holds. Leases younger than the stale bound are kept, so a claim
// made after the held list was taken survives.
func (s *PostgresStore) ReconcileAccountLeases(process string, held []string) error {
	keys := make([]string, 0, len(held))
	for _, account := range held {
		if key, err := postgresAccountKey(account); err == nil {
			keys = append(keys, key)
		}
	}
	ctx, cancel := s.postgresContext()
	defer cancel()
	_, err := s.pool.Exec(ctx, `DELETE FROM account_leases WHERE process=$1 AND NOT (account_key = ANY($2::text[]))
		AND claimed_at < now() - make_interval(secs => $3)`, process, keys, AccountLeaseStaleAfter.Seconds())
	return err
}

// ReleaseProcessLeases ends every lease of this process at shutdown.
func (s *PostgresStore) ReleaseProcessLeases(process string) error {
	ctx, cancel := s.postgresContext()
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `DELETE FROM game_processes WHERE process=$1`, process); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM account_leases WHERE process=$1`, process); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ErrAccountLeaseFenced rejects an account write that lost its process or lease.
var ErrAccountLeaseFenced = errors.New("store: another game process owns the account")

// IsAccountLeaseLost reports a write refused because another session or process
// holds the account. No later attempt of that snapshot can succeed. A stale
// heartbeat or a revoked process is not a lost lease.
func IsAccountLeaseLost(err error) bool {
	return errors.Is(err, ErrAccountLeaseFenced) &&
		!errors.Is(err, errGameProcessStale) && !errors.Is(err, ErrGameProcessFenced)
}

var metricAccountLeaseFenced = expvar.NewInt("postgres_account_lease_fenced_total")

// persistAccountSnapshots writes account rows after the lease fence. In a
// registered game process the write locks the accounts' lease rows and is
// rejected when another live process owns one. A snapshot from a leased
// login must still own its exact lease, even if the current row is absent.
// The shared lock keeps a
// takeover waiting until this transaction ends, so the new owner reads the
// committed state. Without registration (tools, tests) there is no fence.
func (s *PostgresStore) persistAccountSnapshots(ctx context.Context, tx pgx.Tx,
	snapshots []*accountSnapshot, createOnly bool) error {
	if process := s.leaseProcess.Load(); process != nil && len(snapshots) > 0 {
		if err := lockLiveGameProcess(ctx, tx, *process); err != nil {
			if errors.Is(err, ErrGameProcessFenced) || errors.Is(err, errGameProcessStale) {
				metricAccountLeaseFenced.Add(1)
				return errors.Join(ErrAccountLeaseFenced, err)
			}
			return err
		}
		keys := make([]string, len(snapshots))
		expected := make(map[string]int64)
		for i, snapshot := range snapshots {
			keys[i] = snapshot.key
			if snapshot.leaseSession != 0 {
				expected[snapshot.key] = snapshot.leaseSession
			}
		}
		rows, err := tx.Query(ctx, `SELECT l.process, COALESCE(p.heartbeat_at >= now() - make_interval(secs => $2), false),
			l.account_key, l.session
			FROM account_leases l LEFT JOIN game_processes p ON p.process = l.process
			WHERE l.account_key = ANY($1::text[]) ORDER BY l.account_key FOR SHARE OF l`,
			keys, AccountLeaseStaleAfter.Seconds())
		if err != nil {
			return err
		}
		fenced := false
		for rows.Next() {
			var owner string
			var alive bool
			var key string
			var session int64
			if err := rows.Scan(&owner, &alive, &key, &session); err != nil {
				rows.Close()
				return err
			}
			if binding, bound := expected[key]; bound {
				fenced = fenced || owner != *process || session != binding
				delete(expected, key)
			} else {
				fenced = fenced || (owner != *process && alive)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if fenced || len(expected) != 0 {
			metricAccountLeaseFenced.Add(1)
			return ErrAccountLeaseFenced
		}
	}
	return writeAccountSnapshotsForChannel(ctx, tx, snapshots, createOnly, s.instanceChannel)
}

func postgresAccountKey(account string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(account))
	if key == "" {
		return "", errors.New("store: account name is empty")
	}
	return key, nil
}
