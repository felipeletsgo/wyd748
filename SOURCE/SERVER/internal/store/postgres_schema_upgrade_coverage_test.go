package store

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyPostgresSchemaReturnsAdvisoryLockError(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminConfig)
	if err != nil {
		t.Fatal("could not connect to isolated test database")
	}
	defer admin.Close(context.Background())
	if _, err := admin.Exec(ctx, `SELECT pg_advisory_lock($1)`, postgresSchemaAdvisoryLock); err != nil {
		t.Fatalf("hold schema lock for failure test: %v", err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, postgresSchemaAdvisoryLock)
	}()

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("could not parse isolated pool configuration")
	}
	poolConfig.MaxConns = 1
	poolConfig.ConnConfig.RuntimeParams["statement_timeout"] = "100ms"
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatal("could not open isolated pool")
	}
	defer pool.Close()

	applyCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	err = applyPostgresSchema(applyCtx, pool, 0)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "statement timeout") {
		t.Fatalf("advisory lock timeout error=%v", err)
	}
}
