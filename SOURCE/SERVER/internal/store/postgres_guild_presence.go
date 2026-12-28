package store

import (
	"context"
	"time"
)

// GuildAccountsOnline returns the accounts that a live game process holds.
func (s *PostgresStore) GuildAccountsOnline(ctx context.Context, accounts []string) (map[string]bool, error) {
	online := make(map[string]bool)
	rows, err := s.pool.Query(ctx, `SELECT l.account_key FROM account_leases l
		JOIN game_processes p ON p.process = l.process
		WHERE l.account_key = ANY($1::text[]) AND p.heartbeat_at >= now() - make_interval(secs => $2)`,
		accounts, AccountLeaseStaleAfter.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			return nil, err
		}
		online[account] = true
	}
	return online, rows.Err()
}

// GuildLastLogins returns the time since the newest recorded login of each
// account. An account without a retained login has no entry.
func (s *PostgresStore) GuildLastLogins(ctx context.Context, accounts []string) (map[string]time.Duration, error) {
	ages := make(map[string]time.Duration)
	rows, err := s.pool.Query(ctx, `SELECT a.key, GREATEST(0, extract(epoch FROM now() - l.created_at))::bigint
		FROM unnest($1::text[]) a(key) CROSS JOIN LATERAL (
			SELECT created_at FROM account_logins WHERE account_key = a.key ORDER BY id DESC LIMIT 1) l`, accounts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var account string
		var seconds int64
		if err := rows.Scan(&account, &seconds); err != nil {
			return nil, err
		}
		ages[account] = time.Duration(seconds) * time.Second
	}
	return ages, rows.Err()
}
