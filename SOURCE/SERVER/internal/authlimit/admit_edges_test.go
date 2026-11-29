package authlimit_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/authlimit"
)

func TestAdmitFailsClosedOnWaitLookupDeleteAndCommitErrorsOverWire(t *testing.T) {
	limits := []authlimit.Limit{{Key: "wire-quota", Window: time.Hour, Maximum: 1}}

	for _, mode := range []string{"wait_lookup_error", "delete_error", "commit_error"} {
		t.Run(mode, func(t *testing.T) {
			addr := serveStubPostgres(t, mode)
			cfg, err := pgxpool.ParseConfig(fmt.Sprintf("postgres://wyd:wyd@%s/wyd?sslmode=disable", addr))
			if err != nil {
				t.Fatal(err)
			}
			cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
			cfg.MaxConns = 1

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			wait, err := (authlimit.Postgres{Pool: pool}).Admit(ctx, limits)
			if err == nil || wait != 0 {
				t.Fatalf("Admit(%s) = (%v, %v), want (0, error)", mode, wait, err)
			}
		})
	}
}

func serveStubPostgres(t *testing.T, mode string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go handleStubPostgresConn(conn, mode)
		}
	}()
	return ln.Addr().String()
}

func handleStubPostgresConn(conn net.Conn, mode string) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	backend := pgproto3.NewBackend(conn, conn)
	if _, err := backend.ReceiveStartupMessage(); err != nil {
		return
	}
	backend.Send(&pgproto3.AuthenticationOk{})
	backend.Send(&pgproto3.ParameterStatus{Name: "TimeZone", Value: "UTC"})
	backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := backend.Flush(); err != nil {
		return
	}

	txStatus := byte('I')
	for {
		msg, err := backend.Receive()
		if err != nil {
			return
		}
		switch m := msg.(type) {
		case *pgproto3.Terminate:
			return
		case *pgproto3.Query:
			q := strings.TrimSpace(m.String)
			lower := strings.ToLower(q)
			switch {
			case lower == "begin":
				txStatus = 'T'
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			case strings.Contains(q, "INSERT INTO web_auth_limits"):
				backend.Send(&pgproto3.RowDescription{
					Fields: []pgproto3.FieldDescription{{
						Name:         []byte("expires_at"),
						DataTypeOID:  1184,
						DataTypeSize: 8,
						TypeModifier: -1,
						Format:       0,
					}},
				})
				if mode != "wait_lookup_error" {
					backend.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("2026-11-18 12:00:00+00")}})
					backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("INSERT 0 1")})
				} else {
					backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("INSERT 0 0")})
				}
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			case strings.Contains(q, "SELECT greatest"):
				txStatus = 'E'
				backend.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "XX000", Message: "wait lookup failed"})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			case strings.Contains(q, "DELETE FROM web_auth_limits"):
				if mode == "delete_error" {
					txStatus = 'E'
					backend.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "XX000", Message: "cleanup failed"})
				} else {
					backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("DELETE 0")})
				}
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			case lower == "commit":
				txStatus = 'I'
				if mode == "commit_error" {
					backend.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "40001", Message: "commit failed"})
				} else {
					backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("COMMIT")})
				}
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			case lower == "rollback":
				txStatus = 'I'
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("ROLLBACK")})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			default:
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("OK")})
				backend.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
			}
			if err := backend.Flush(); err != nil {
				return
			}
		}
	}
}

func TestPostgresLimiterTriggerFailuresInIsolatedSchema(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("authlimit_triggers_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close(context.Background())
		t.Fatal(err)
	}
	defer func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(context.Background())
	}()

	if _, err := admin.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `CREATE TABLE web_auth_limits(
		key text PRIMARY KEY, attempts integer NOT NULL, expires_at timestamptz NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	limiter := authlimit.Postgres{Pool: pool}
	limits := []authlimit.Limit{{Key: "trigger-quota", Window: time.Hour, Maximum: 5}}

	// 1. BEFORE INSERT returning NULL makes INSERT RETURNING yield no rows and SELECT greatest yield no rows.
	if _, err := admin.Exec(ctx, `
		CREATE FUNCTION skip_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
		CREATE TRIGGER trg_skip_insert BEFORE INSERT ON web_auth_limits FOR EACH ROW EXECUTE FUNCTION skip_insert();
	`); err != nil {
		t.Fatal(err)
	}
	if wait, err := limiter.Admit(ctx, limits); err == nil || wait != 0 {
		t.Fatalf("skip-insert trigger Admit = (%v, %v), want error", wait, err)
	}
	if _, err := admin.Exec(ctx, `DROP TRIGGER trg_skip_insert ON web_auth_limits`); err != nil {
		t.Fatal(err)
	}

	// 2. BEFORE DELETE raising an exception fails expired-row cleanup.
	if _, err := admin.Exec(ctx, `
		INSERT INTO web_auth_limits(key, attempts, expires_at) VALUES ('stale', 1, now() - interval '1 minute');
		CREATE FUNCTION fail_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'cleanup blocked'; END $$;
		CREATE TRIGGER trg_fail_delete BEFORE DELETE ON web_auth_limits FOR EACH ROW EXECUTE FUNCTION fail_delete();
	`); err != nil {
		t.Fatal(err)
	}
	if wait, err := limiter.Admit(ctx, limits); err == nil || wait != 0 {
		t.Fatalf("fail-delete trigger Admit = (%v, %v), want error", wait, err)
	}
	if _, err := admin.Exec(ctx, `DROP TRIGGER trg_fail_delete ON web_auth_limits; DELETE FROM web_auth_limits`); err != nil {
		t.Fatal(err)
	}

	// 3. Deferred constraint trigger fails at tx.Commit.
	if _, err := admin.Exec(ctx, `
		CREATE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'commit blocked'; END $$;
		CREATE CONSTRAINT TRIGGER trg_fail_commit AFTER INSERT ON web_auth_limits DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_commit();
	`); err != nil {
		t.Fatal(err)
	}
	if wait, err := limiter.Admit(ctx, limits); err == nil || wait != 0 {
		t.Fatalf("deferred commit trigger Admit = (%v, %v), want error", wait, err)
	}
}
