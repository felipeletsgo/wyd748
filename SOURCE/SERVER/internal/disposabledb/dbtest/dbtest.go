// Package dbtest gives each PostgreSQL test a schema of its own. Only tests
// import it, so the server programs do not carry the testing package.
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema returns an address whose tables start empty. The test that calls it
// owns the schema, which goes away with the test. Without the test database
// the test is skipped.
func Schema(t testing.TB) string {
	t.Helper()
	address := os.Getenv("WYD_TEST_POSTGRES_URL")
	if address == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	isolated, err := url.Parse(address)
	if err != nil {
		t.Fatal("WYD_TEST_POSTGRES_URL is not a valid address")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	schema := fmt.Sprintf("wyd_test_%d_%x", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop the schema of the test: %v", err)
		}
	})
	query := isolated.Query()
	query.Set("search_path", schema)
	isolated.RawQuery = query.Encode()
	return isolated.String()
}

// Pool opens the address and closes the pool before Schema drops its tables.
func Pool(t testing.TB, address string, conns int32, options ...func(*pgxpool.Config)) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatal("the test database address is invalid")
	}
	config.MaxConns = conns
	for _, option := range options {
		option(config)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// ClosedPool returns a pool whose every operation fails without a database.
func ClosedPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool := Pool(t, "postgres://test:test@127.0.0.1:1/closed_test", 1)
	pool.Close()
	return pool
}
