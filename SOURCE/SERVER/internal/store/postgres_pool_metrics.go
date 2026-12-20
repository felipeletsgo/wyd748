package store

import (
	"expvar"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/control"
)

// Pool diagnostics (DOCS/server/server-correction-plan.md, W0). Only the
// game store pool is published; staff and template read pools stay separate.
// Counters are cumulative since that pool opened; gauges are current values.
var primaryPool atomic.Pointer[pgxpool.Pool]

func poolReadingFromStat(s *pgxpool.Stat) control.PoolReading {
	if s == nil {
		return control.PoolReading{}
	}
	return control.PoolReading{
		Acquired:          int64(s.AcquiredConns()),
		Idle:              int64(s.IdleConns()),
		Constructing:      int64(s.ConstructingConns()),
		Total:             int64(s.TotalConns()),
		Max:               int64(s.MaxConns()),
		Acquires:          s.AcquireCount(),
		AcquireMicros:     s.AcquireDuration().Microseconds(),
		EmptyAcquires:     s.EmptyAcquireCount(),
		EmptyWaitMicros:   s.EmptyAcquireWaitTime().Microseconds(),
		Canceled:          s.CanceledAcquireCount(),
		NewConns:          s.NewConnsCount(),
		LifetimeDestroyed: s.MaxLifetimeDestroyCount(),
	}
}

func readPrimaryPool() control.PoolReading {
	pool := primaryPool.Load()
	if pool == nil {
		return control.PoolReading{}
	}
	return poolReadingFromStat(pool.Stat())
}

var poolStatReaders = map[string]func(control.PoolReading) int64{
	"postgres_pool_acquired_conns":           func(r control.PoolReading) int64 { return r.Acquired },
	"postgres_pool_idle_conns":               func(r control.PoolReading) int64 { return r.Idle },
	"postgres_pool_constructing_conns":       func(r control.PoolReading) int64 { return r.Constructing },
	"postgres_pool_total_conns":              func(r control.PoolReading) int64 { return r.Total },
	"postgres_pool_max_conns":                func(r control.PoolReading) int64 { return r.Max },
	"postgres_pool_acquire_total":            func(r control.PoolReading) int64 { return r.Acquires },
	"postgres_pool_acquire_micros_total":     func(r control.PoolReading) int64 { return r.AcquireMicros },
	"postgres_pool_empty_acquire_total":      func(r control.PoolReading) int64 { return r.EmptyAcquires },
	"postgres_pool_empty_wait_micros_total":  func(r control.PoolReading) int64 { return r.EmptyWaitMicros },
	"postgres_pool_canceled_acquire_total":   func(r control.PoolReading) int64 { return r.Canceled },
	"postgres_pool_new_conns_total":          func(r control.PoolReading) int64 { return r.NewConns },
	"postgres_pool_lifetime_destroyed_total": func(r control.PoolReading) int64 { return r.LifetimeDestroyed },
}

func init() {
	expvar.Publish(control.PoolMetricsName, expvar.Func(func() any {
		return readPrimaryPool()
	}))
	for name, read := range poolStatReaders {
		read := read
		expvar.Publish(name, expvar.Func(func() any {
			return read(readPrimaryPool())
		}))
	}
}

func publishPrimaryPool(pool *pgxpool.Pool) { primaryPool.Store(pool) }

func unpublishPrimaryPool(pool *pgxpool.Pool) { primaryPool.CompareAndSwap(pool, nil) }
