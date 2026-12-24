package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/control"
)

// activityEventLimit bounds the history that one relation read covers.
const activityEventLimit = 5000

// recentNetworkSQL reads at most the 200 newest logins of the account and the
// 1000 newest logins of each address, so a shared address has a bounded cost.
const recentNetworkSQL = `
	WITH own AS (
		SELECT DISTINCT client_ip FROM (
			SELECT client_ip, created_at FROM account_logins WHERE account_key = $1 ORDER BY id DESC LIMIT 200) newest
		WHERE client_ip <> '' AND created_at >= now() - interval '30 days')
	SELECT other.account_key, max(other.created_at) FROM own CROSS JOIN LATERAL (
		SELECT account_key, created_at FROM account_logins l
		WHERE l.client_ip = own.client_ip AND l.client_ip <> '' ORDER BY l.id DESC LIMIT 1000) other
	WHERE other.account_key <> $1 AND other.created_at >= now() - interval '30 days'
	GROUP BY other.account_key ORDER BY 2 DESC, 1 LIMIT 50`

// ReadActivityRelations reads who shares the network of an online account and
// with whom the account exchanges items and gold. The account leases keep a
// keyed hash of the network, so the result has no address.
func (s *PostgresStore) ReadActivityRelations(ctx context.Context, account string) (control.ActivityRelations, error) {
	if !control.ValidAccountKey(account) {
		return control.ActivityRelations{}, errors.New("store: invalid relation query")
	}
	out := control.ActivityRelations{Version: 1, Account: account, SameNetwork: []string{},
		RecentNetwork: []control.ActivityNeighbor{}, Partners: []control.ActivityPartner{}}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT statement_timestamp()`).Scan(&out.AsOf); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT other.account_key FROM account_leases own
			JOIN account_leases other ON other.origin_hash = own.origin_hash AND other.account_key <> own.account_key
			JOIN game_processes p ON p.process = other.process
			JOIN game_processes own_process ON own_process.process = own.process
			WHERE own.account_key = $1 AND LEAST(p.heartbeat_at, own_process.heartbeat_at) >= clock_timestamp() - make_interval(secs => $2)
			ORDER BY other.account_key LIMIT 50`, account, AccountLeaseStaleAfter.Seconds())
		if err != nil {
			return err
		}
		if out.SameNetwork, err = pgx.AppendRows(out.SameNetwork, rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, recentNetworkSQL, account); err != nil {
			return err
		}
		out.RecentNetwork, err = pgx.AppendRows(out.RecentNetwork, rows, func(row pgx.CollectableRow) (control.ActivityNeighbor, error) {
			var n control.ActivityNeighbor
			err := row.Scan(&n.Account, &n.LastAt)
			n.LastAt = n.LastAt.UTC()
			return n, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			WITH recent AS (
				SELECT operation_id, reason, kind, counterpart, delta, created_at FROM game_events
				WHERE account_key = $1 ORDER BY id DESC LIMIT $2)
			SELECT counterpart, count(DISTINCT operation_id),
				COALESCE(sum(delta) FILTER (WHERE kind <> 'gold' AND delta > 0), 0)::bigint,
				COALESCE(-sum(delta) FILTER (WHERE kind <> 'gold' AND delta < 0), 0)::bigint,
				COALESCE(sum(delta) FILTER (WHERE kind = 'gold' AND delta > 0), 0)::bigint,
				COALESCE(-sum(delta) FILTER (WHERE kind = 'gold' AND delta < 0), 0)::bigint,
				max(created_at), counterpart = ANY($3::text[])
			FROM recent WHERE reason IN ('trade', 'player_shop') AND counterpart <> ''
			GROUP BY counterpart ORDER BY 2 DESC, 7 DESC, 1 LIMIT 20`, account, activityEventLimit, out.SameNetwork)
		if err != nil {
			return err
		}
		out.Partners, err = pgx.AppendRows(out.Partners, rows, func(row pgx.CollectableRow) (control.ActivityPartner, error) {
			var p control.ActivityPartner
			err := row.Scan(&p.Account, &p.Exchanges, &p.ItemsIn, &p.ItemsOut, &p.GoldIn, &p.GoldOut, &p.LastAt, &p.SameNetwork)
			p.LastAt = p.LastAt.UTC()
			return p, err
		})
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_events WHERE account_key = $1 ORDER BY id DESC OFFSET $2 LIMIT 1)`,
			account, activityEventLimit).Scan(&out.Truncated)
	})
	if err != nil {
		return control.ActivityRelations{}, err
	}
	out.AsOf = out.AsOf.UTC()
	return out, nil
}
