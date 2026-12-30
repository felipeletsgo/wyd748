package store

import (
	"context"
	"expvar"
	"os"
	"sync"
	"testing"

	"wydgo/internal/control"
)

func poolMetric(t *testing.T, name string) int64 {
	t.Helper()
	f, ok := expvar.Get(name).(expvar.Func)
	if !ok {
		t.Fatalf("%s is not published", name)
	}
	value, ok := f().(int64)
	if !ok {
		t.Fatalf("%s is not an integer", name)
	}
	return value
}

func TestL17PrimaryPoolSnapshotExpvarsAndZeroState(t *testing.T) {
	fn, ok := expvar.Get(control.PoolMetricsName).(expvar.Func)
	if !ok {
		t.Fatalf("%s is not published as expvar.Func", control.PoolMetricsName)
	}
	snapshot, ok := fn().(control.PoolReading)
	if !ok {
		t.Fatalf("%s returned %T, want control.PoolReading", control.PoolMetricsName, fn())
	}
	if primaryPool.Load() == nil && snapshot != (control.PoolReading{}) {
		t.Fatalf("unpublished primary pool snapshot = %+v, want zero", snapshot)
	}
	if got := poolReadingFromStat(nil); got != (control.PoolReading{}) {
		t.Fatalf("poolReadingFromStat(nil) = %+v, want zero", got)
	}
	expectedNames := []string{
		"postgres_pool_acquired_conns",
		"postgres_pool_idle_conns",
		"postgres_pool_constructing_conns",
		"postgres_pool_total_conns",
		"postgres_pool_max_conns",
		"postgres_pool_acquire_total",
		"postgres_pool_acquire_micros_total",
		"postgres_pool_empty_acquire_total",
		"postgres_pool_empty_wait_micros_total",
		"postgres_pool_canceled_acquire_total",
		"postgres_pool_new_conns_total",
		"postgres_pool_lifetime_destroyed_total",
	}
	for _, name := range expectedNames {
		got := poolMetric(t, name)
		if primaryPool.Load() == nil && got != 0 {
			t.Fatalf("%s = %d without primary pool, want 0", name, got)
		}
	}
	if primaryPool.Load() == nil {
		if got := control.ReadRuntime().Pool; got != (control.PoolReading{}) {
			t.Fatalf("ReadRuntime().Pool = %+v without primary pool, want zero", got)
		}
	}
}

func TestL17PrimaryPoolSnapshotConsistentUnderChurnAndClose(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	st, err := NewPostgresStore(context.Background(), PostgresConfig{URL: url, MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	before := poolMetric(t, "postgres_pool_acquire_total")
	if err := st.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if poolMetric(t, "postgres_pool_acquire_total") <= before || poolMetric(t, "postgres_pool_total_conns") < 1 {
		t.Fatal("pool acquisition is not visible")
	}

	// Preserve read-only pool isolation alongside the primary pool.
	readOnly, err := NewPostgresReadOnlyStore(context.Background(), PostgresConfig{URL: url, MaxConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer readOnly.Close()

	stop := make(chan struct{})
	var workers sync.WaitGroup
	for range 4 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = st.Ping(context.Background())
				}
			}
		}()
	}
	for range 200 {
		pool := control.ReadRuntime().Pool
		if pool.Max != 3 {
			close(stop)
			workers.Wait()
			t.Fatalf("pool max = %d, want 3 (read-only pool isolation violated)", pool.Max)
		}
		if pool.Acquired < 0 || pool.Idle < 0 || pool.Constructing < 0 || pool.Total < 0 {
			close(stop)
			workers.Wait()
			t.Fatalf("negative pool gauge in snapshot: %+v", pool)
		}
		if pool.Acquired+pool.Idle > pool.Total || pool.Total > pool.Max {
			close(stop)
			workers.Wait()
			t.Fatalf("inconsistent pool snapshot under churn: acquired=%d idle=%d total=%d max=%d",
				pool.Acquired, pool.Idle, pool.Total, pool.Max)
		}
	}
	close(stop)
	workers.Wait()

	readOnly.Close()
	if got := control.ReadRuntime().Pool.Max; got != 3 {
		t.Fatalf("closing read-only pool altered primary snapshot max = %d, want 3", got)
	}
	if got := poolMetric(t, "postgres_pool_max_conns"); got != 3 {
		t.Fatalf("closing read-only pool altered legacy max_conns = %d, want 3", got)
	}

	st.Close()
	if got := control.ReadRuntime().Pool; got != (control.PoolReading{}) {
		t.Fatalf("primary pool snapshot not zero after close: %+v", got)
	}
	for name := range poolStatReaders {
		if got := poolMetric(t, name); got != 0 {
			t.Fatalf("%s = %d after close, want 0", name, got)
		}
	}
}
