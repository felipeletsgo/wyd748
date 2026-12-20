package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

const guildExportLock int64 = 0x5759444755494c44
const guildExportReconcileInterval = 10 * time.Second

// RefreshGuildExport queues the committed registry for standalone startup.
func (s *PostgresStore) RefreshGuildExport() error {
	if s.guildsTxtPath == "" {
		return nil
	}
	registry, err := s.LoadGuilds()
	if err != nil {
		return err
	}
	s.scheduleGuildExport(registry)
	return nil
}

// EnableSharedGuildExports switches the process to exporting committed rows.
// Configure it before the game starts accepting writes.
func (s *PostgresStore) EnableSharedGuildExports() {
	s.sharedGuildExportWake = make(chan struct{}, 1)
}

// WakeSharedGuildExport coalesces local commits and peer notifications.
func (s *PostgresStore) WakeSharedGuildExport() {
	select {
	case s.sharedGuildExportWake <- struct{}{}:
	default:
	}
}

// RunSharedGuildExports rebuilds derived state after startup, guild changes
// and missed notifications. Exporting never writes the authoritative rows.
func (s *PostgresStore) RunSharedGuildExports(ctx context.Context) {
	ticker := time.NewTicker(guildExportReconcileInterval)
	defer ticker.Stop()
	s.WakeSharedGuildExport()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.sharedGuildExportWake:
		}
		exportCtx, cancel := context.WithTimeout(ctx, s.operationTimeout)
		err := s.exportSharedGuilds(exportCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("store: export shared guilds: %v", err)
		}
	}
}

func (s *PostgresStore) exportSharedGuilds(ctx context.Context) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// Take the session lock before opening the repeatable-read snapshot. Keep
	// it through the file rename so an older snapshot cannot replace a newer one.
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, guildExportLock); err != nil {
		_ = conn.Hijack().Close(context.Background())
		return err
	}
	defer func() {
		unlock, cancel := context.WithTimeout(context.Background(), postgresCleanupTimeout)
		defer cancel()
		if _, err := conn.Exec(unlock, `SELECT pg_advisory_unlock($1)`, guildExportLock); err != nil {
			_ = conn.Hijack().Close(unlock)
			return
		}
		conn.Release()
	}()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = rollbackCertifiedTx(tx) }()
	registry, exists, err := loadGuildRows(ctx, tx)
	if err != nil || !exists {
		return err
	}
	if err := registry.Validate(); err != nil {
		return fmt.Errorf("invalid committed guild registry: %w", err)
	}
	if err := writeGuildSingleton(ctx, tx, registry); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.guildsTxtPath == "" {
		return nil
	}
	payload := registry.GuildsTxt(0, 0)
	current, err := os.ReadFile(s.guildsTxtPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && bytes.Equal(current, payload) {
		return nil
	}
	return writeFileAtomic(s.guildsTxtPath, payload)
}
