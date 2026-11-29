package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/control"
)

const postgresMaintenanceSchema = `
CREATE TABLE IF NOT EXISTS game_maintenance (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    revision bigint NOT NULL DEFAULT 0,
    plan_id bigint NOT NULL DEFAULT 0,
    phase text NOT NULL DEFAULT 'idle' CHECK (phase IN ('idle','scheduled','cancelled','draining','finished')),
    mode text NOT NULL DEFAULT '',
    execute_at timestamptz,
    actor text NOT NULL DEFAULT '',
    reason text NOT NULL DEFAULT '',
    channels smallint[] NOT NULL DEFAULT '{}',
    completed smallint[] NOT NULL DEFAULT '{}',
    CHECK (phase NOT IN ('scheduled','draining') OR
        (execute_at IS NOT NULL AND mode IN ('shutdown','restart') AND cardinality(channels)>0))
);
INSERT INTO game_maintenance (singleton) VALUES (true) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS game_maintenance_operations (
    actor text NOT NULL,
    operation_id text NOT NULL,
    fingerprint text NOT NULL,
    code text NOT NULL,
    PRIMARY KEY (actor, operation_id)
);`

// EnsureMaintenanceSchema adds tables used only by standalone channel servers.
// The tables are additive so the previous server binary can still open the database.
func (s *PostgresStore) EnsureMaintenanceSchema(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, postgresSchemaAdvisoryLock); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, postgresMaintenanceSchema); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type MaintenancePlan struct {
	Revision, ID        int64
	Phase, Mode         string
	At                  *time.Time
	AsOf                time.Time
	Actor, Reason       string
	Channels, Completed []int16
}

const selectMaintenance = `SELECT revision,plan_id,phase,mode,execute_at,clock_timestamp(),actor,reason,channels,completed
	FROM game_maintenance WHERE singleton`

func readMaintenance(row pgx.Row) (p MaintenancePlan, err error) {
	err = row.Scan(&p.Revision, &p.ID, &p.Phase, &p.Mode, &p.At, &p.AsOf, &p.Actor, &p.Reason, &p.Channels, &p.Completed)
	return p, err
}

func (s *PostgresStore) LoadMaintenance(ctx context.Context) (MaintenancePlan, error) {
	return readMaintenance(s.pool.QueryRow(ctx, selectMaintenance))
}

// AdvanceMaintenance freezes the plan at the database deadline. A stale reader
// cannot start a cancelled or superseded generation.
func (s *PostgresStore) AdvanceMaintenance(ctx context.Context) (MaintenancePlan, error) {
	p, err := s.LoadMaintenance(ctx)
	if err != nil || p.Phase != "scheduled" || p.At.After(p.AsOf) {
		return p, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE game_maintenance SET phase='draining',revision=revision+1
		WHERE singleton AND plan_id=$1 AND phase='scheduled' AND execute_at<=clock_timestamp()`, p.ID); err != nil {
		return MaintenancePlan{}, err
	}
	return s.LoadMaintenance(ctx)
}

func (s *PostgresStore) ChangeMaintenance(ctx context.Context, actor string, cmd control.ShutdownCommand, channels []int16, authorize func() bool) (p MaintenancePlan, code string, replayed bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return p, "", false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Lock first, then read the database time and check authorization.
	if _, err := tx.Exec(ctx, `SELECT singleton FROM game_maintenance WHERE singleton FOR UPDATE`); err != nil {
		return p, "", false, err
	}
	p, err = readMaintenance(tx.QueryRow(ctx, selectMaintenance))
	if err != nil {
		return p, "", false, err
	}
	if actor == "" || authorize == nil || !authorize() {
		return p, "capability_required", false, nil
	}
	fingerprint := fmt.Sprintf("%#v", cmd)
	var previous string
	err = tx.QueryRow(ctx, `SELECT fingerprint,code FROM game_maintenance_operations WHERE actor=$1 AND operation_id=$2`,
		actor, cmd.OperationID).Scan(&previous, &code)
	switch {
	case err == nil && previous != fingerprint:
		return p, "operation_conflict", false, nil
	case err == nil:
		return p, code, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		err = nil
	default:
		return p, "", false, err
	}

	scheduled := p.Phase == "scheduled"
	switch {
	case p.Phase == "draining" || (scheduled && !p.At.After(p.AsOf)):
		code = "already_started"
	case cmd.Action == "schedule" && scheduled:
		code = "already_scheduled"
	case cmd.Action != "schedule" && !scheduled:
		code = "not_scheduled"
	case cmd.Action == "cancel":
		_, err = tx.Exec(ctx, `UPDATE game_maintenance SET phase='cancelled',revision=revision+1 WHERE singleton`)
		code = "ok"
	default:
		if scheduled {
			channels = p.Channels
		}
		at := p.AsOf.Add(time.Duration(cmd.DelaySeconds) * time.Second)
		_, err = tx.Exec(ctx, `UPDATE game_maintenance SET phase='scheduled',revision=revision+1,plan_id=revision+1,
			mode=$1,execute_at=$2,actor=$3,reason=$4,channels=$5,completed='{}' WHERE singleton`,
			cmd.Mode, at, actor, cmd.Reason, channels)
		code = "ok"
	}
	if err != nil {
		return p, "", false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO game_maintenance_operations (actor,operation_id,fingerprint,code) VALUES ($1,$2,$3,$4)`,
		actor, cmd.OperationID, fingerprint, code); err != nil {
		return p, "", false, err
	}
	p, err = readMaintenance(tx.QueryRow(ctx, selectMaintenance))
	if err != nil {
		return p, "", false, err
	}
	return p, code, false, tx.Commit(ctx)
}

// CompleteMaintenance acknowledges a successful drain. Restarted processes
// skip a plan their channel already completed, even if a peer is still down.
func (s *PostgresStore) CompleteMaintenance(ctx context.Context, planID int64, channel uint8) error {
	tag, err := s.pool.Exec(ctx, `UPDATE game_maintenance SET completed=array_append(completed,$2),revision=revision+1,
		phase=CASE WHEN channels <@ array_append(completed,$2) THEN 'finished' ELSE phase END
		WHERE singleton AND plan_id=$1 AND phase='draining' AND $2=ANY(channels) AND NOT $2=ANY(completed)`, planID, int16(channel))
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	p, err := s.LoadMaintenance(ctx)
	if err != nil {
		return err
	}
	if p.ID > planID || (p.ID == planID && slices.Contains(p.Completed, int16(channel))) {
		return nil
	}
	return errors.New("maintenance plan did not accept this channel's completion")
}
