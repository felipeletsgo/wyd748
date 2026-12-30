package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// postgresSchemaUpgrades maps a schema version to the DDL that produces the
// next version. Each entry must leave the catalog equal to a new installation.
// Never edit an entry after its release: installed databases already ran it.
//
// The upgrades from versions 22 to 27 were removed: every installed database
// has version 28 or starts empty.
var postgresSchemaUpgrades = map[int]string{}

var errPostgresSchemaInUse = errors.New("store: a game process still uses the database; stop every channel before the schema upgrade")

// upgradePostgresSchemaTx runs every pending upgrade in the caller's
// transaction. The caller holds the schema lock and validates the result, so a
// failure at any step leaves the previous version and its data unchanged.
//
// The operator names the installed version. A restart therefore cannot change
// a database that has no verified backup.
func upgradePostgresSchemaTx(ctx context.Context, tx schemaTx, installed, upgradeFrom int) error {
	if installed > postgresSchemaVersion {
		return fmt.Errorf("schema v%d is newer than this binary, which requires v%d", installed, postgresSchemaVersion)
	}
	for version := installed; version < postgresSchemaVersion; version++ {
		if postgresSchemaUpgrades[version] == "" {
			return fmt.Errorf("schema v%d; this binary requires v%d in a new database", installed, postgresSchemaVersion)
		}
	}
	if upgradeFrom != installed {
		return fmt.Errorf("schema v%d; this binary requires v%d. Take a verified backup, then authorize the upgrade from v%d",
			installed, postgresSchemaVersion, installed)
	}
	live, err := gameProcessConnected(ctx, tx, AccountLeaseStaleAfter)
	if err != nil {
		return err
	}
	if live {
		return errPostgresSchemaInUse
	}
	log.Printf("PostgreSQL schema upgrade v%d to v%d started. Do not stop this process", installed, postgresSchemaVersion)
	// A forgotten transaction must not hold the upgrade for its full time limit.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '30s'`); err != nil {
		return err
	}
	for version := installed; version < postgresSchemaVersion; version++ {
		if _, err := tx.Exec(ctx, postgresSchemaUpgrades[version]); err != nil {
			return fmt.Errorf("upgrade schema v%d to v%d: %w", version, version+1, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, version+1); err != nil {
			return err
		}
	}
	return nil
}

// gameProcessConnected finds a channel that can still write. Such a channel
// has prepared statements and code for the old version. A process without a
// heartbeat counts while it holds a connection older than the given time.
// Another channel that starts now has only new connections and waits.
func gameProcessConnected(ctx context.Context, tx schemaTx, after time.Duration) (live bool, err error) {
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_processes
			WHERE heartbeat_at >= clock_timestamp() - make_interval(secs => $1))
		OR EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
			AND application_name LIKE $2 AND application_name <> current_setting('application_name')
			AND backend_start < clock_timestamp() - make_interval(secs => $1))`,
		after.Seconds(), gameInstanceApplicationPrefix+"%").Scan(&live)
	return live, err
}
