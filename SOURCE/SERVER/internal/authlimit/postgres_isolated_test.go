package authlimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/authlimit"
	"wydgo/internal/disposabledb/dbtest"
	"wydgo/internal/store"
)

// quotaTables opens the tables that the server creates.
func quotaTables(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := dbtest.Schema(t)
	st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: address, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	return dbtest.Pool(t, address, 3)
}

func TestPostgresLimiterReservesQuotasAtomicallyInIsolatedSchema(t *testing.T) {
	pool := quotaTables(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	limiter := authlimit.Postgres{Pool: pool}
	quota := []authlimit.Limit{
		{Key: "global", Window: time.Hour, Maximum: 10},
		{Key: "account", Window: time.Hour, Maximum: 1},
	}
	if wait, err := limiter.Admit(ctx, quota); err != nil || wait != 0 {
		t.Fatalf("first reservation wait=%v err=%v", wait, err)
	}
	if wait, err := limiter.Admit(ctx, quota); err != nil || wait <= 0 {
		t.Fatalf("exhausted quota wait=%v err=%v", wait, err)
	}
	var globalAttempts, accountAttempts int
	if err := pool.QueryRow(ctx, `SELECT attempts FROM web_auth_limits WHERE key='global'`).Scan(&globalAttempts); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT attempts FROM web_auth_limits WHERE key='account'`).Scan(&accountAttempts); err != nil {
		t.Fatal(err)
	}
	if globalAttempts != 1 || accountAttempts != 1 {
		t.Fatalf("rejected reservation burned shared quota: global=%d account=%d", globalAttempts, accountAttempts)
	}
	if _, err := pool.Exec(ctx, `UPDATE web_auth_limits SET expires_at=now()-interval '1 second' WHERE key='account'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO web_auth_limits(key,attempts,expires_at) VALUES('expired',1,now()-interval '1 second')`); err != nil {
		t.Fatal(err)
	}
	if wait, err := limiter.Admit(ctx, quota); err != nil || wait != 0 {
		t.Fatalf("expired quota did not recover: wait=%v err=%v", wait, err)
	}
	if err := pool.QueryRow(ctx, `SELECT attempts FROM web_auth_limits WHERE key='account'`).Scan(&accountAttempts); err != nil || accountAttempts != 1 {
		t.Fatalf("expired quota attempts=%d err=%v", accountAttempts, err)
	}
	var expiredRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM web_auth_limits WHERE key='expired'`).Scan(&expiredRows); err != nil || expiredRows != 0 {
		t.Fatalf("expired quota cleanup count=%d err=%v", expiredRows, err)
	}

	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := limiter.Admit(cancelled, quota); err == nil {
		t.Fatal("cancelled PostgreSQL admission succeeded")
	}
}

func TestPostgresLimiterFailsClosedWhenQuotaTableIsMissing(t *testing.T) {
	pool := dbtest.Pool(t, dbtest.Schema(t), 2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	limits := []authlimit.Limit{{Key: "global", Window: time.Hour, Maximum: 10}}
	if wait, err := (authlimit.Postgres{Pool: pool}).Admit(ctx, limits); err == nil || wait != 0 {
		t.Fatalf("missing-table admission wait=%v err=%v", wait, err)
	}
}
