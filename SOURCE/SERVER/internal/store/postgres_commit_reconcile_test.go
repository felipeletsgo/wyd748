package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lostAckTx models a lost COMMIT acknowledgement. The real transaction either
// commits or rolls back on the server, and the caller only sees a transport
// error with no pgconn send certification.
type lostAckTx struct {
	pgx.Tx
	commit bool
}

func (tx *lostAckTx) Commit(ctx context.Context) error {
	if tx.commit {
		if err := tx.Tx.Commit(ctx); err != nil {
			return err
		}
	} else {
		_ = tx.Tx.Rollback(ctx)
	}
	return errors.New("read tcp: connection reset by peer")
}

// W4/D2: an unknown COMMIT is resolved by the attempt's exact transaction ID
// before the worker reports it. Only "in progress" stays unknown.
func TestUnknownCommitReconciledByTransactionStatus(t *testing.T) {
	for _, tc := range []struct {
		name               string
		commit             bool
		wantRow, rejection bool
	}{
		{"committed-ack-lost", true, true, false},
		{"aborted-ack-lost", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, table := criticalFaultStore(t, 2*time.Second)
			begin := func(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
				tx, err := st.pool.BeginTx(ctx, options)
				if err != nil {
					return nil, err
				}
				return &lostAckTx{Tx: tx, commit: tc.commit}, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err := st.certifiedTxWithReconciliation(ctx, begin, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO `+table+`(id, v) VALUES('reconcile', 1)`)
				return err
			}, time.Second)
			if tc.rejection != IsWriteRejected(err) || (!tc.rejection && err != nil) {
				t.Fatalf("reconciled outcome err=%v rejected=%t", err, IsWriteRejected(err))
			}
			if got := faultRowCount(t, st, table, "reconcile") == 1; got != tc.wantRow {
				t.Fatalf("durable row present=%t, want %t", got, tc.wantRow)
			}
		})
	}
}

func TestUnknownCommitStaysUnknownWhileInProgress(t *testing.T) {
	st, _ := criticalFaultStore(t, 2*time.Second)
	tx, err := st.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var xid string
	if err := tx.QueryRow(context.Background(), `SELECT pg_current_xact_id()::text`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	unknown := indeterminateWrite(errors.New("commit acknowledgement lost"))
	err = st.reconcileUnknownCommit(xid, unknown, 200*time.Millisecond)
	if err == nil || IsWriteRejected(err) || !errors.Is(err, unknown) {
		t.Fatalf("an open transaction was settled: %v", err)
	}
}

func TestUnknownCommitReconciliationBudgetIncludesPoolWait(t *testing.T) {
	st, _ := criticalFaultStore(t, 2*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for range st.pool.Config().MaxConns {
		conn, err := st.pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
	}

	const budget = 150 * time.Millisecond
	const xid = "1"
	unknown := indeterminateWrite(errors.New("commit acknowledgement lost"))
	start := time.Now()
	err := st.reconcileUnknownCommit(xid, unknown, budget)
	elapsed := time.Since(start)
	var unresolved *UnresolvedCommitError
	if !errors.As(err, &unresolved) || unresolved.XID != xid || !errors.Is(err, unknown) || IsWriteRejected(err) {
		t.Fatalf("pool wait produced the wrong transaction outcome: %v", err)
	}
	if elapsed > budget+500*time.Millisecond {
		t.Fatalf("pool acquisition exceeded the reconciliation budget: %v", elapsed)
	}
}

// Delay the second status poll with a real PostgreSQL response on the same
// connection and context. The first poll still reads the real open XID.
type slowSecondStatusPoll struct {
	count    int
	readErr  error
	started  time.Time
	deadline time.Time
}

func (p *slowSecondStatusPoll) TraceQueryStart(ctx context.Context, conn *pgx.Conn, query pgx.TraceQueryStartData) context.Context {
	if strings.Contains(query.SQL, "pg_xact_status(") {
		p.count++
		if p.count == 2 {
			p.started = time.Now()
			p.deadline, _ = ctx.Deadline()
			_, p.readErr = conn.PgConn().Exec(ctx, "SELECT pg_sleep(2)").ReadAll()
		}
	}
	return ctx
}

func (*slowSecondStatusPoll) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestUnknownCommitReconciliationBudgetIncludesSlowStatusResponse(t *testing.T) {
	st, _ := criticalFaultStore(t, 2*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var xid string
	if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&xid); err != nil {
		t.Fatal(err)
	}

	tracer := &slowSecondStatusPoll{}
	config := st.pool.Config()
	config.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	const budget = 300 * time.Millisecond
	start := time.Now()
	reader := &PostgresStore{pool: pool}
	unknown := indeterminateWrite(errors.New("commit acknowledgement lost"))
	err = reader.reconcileUnknownCommit(xid, unknown, budget)
	if !errors.Is(err, unknown) || IsWriteRejected(err) || tracer.count != 2 || tracer.readErr == nil {
		t.Fatalf("slow second poll: polls=%d query err=%v outcome=%v", tracer.count, tracer.readErr, err)
	}
	if !tracer.deadline.After(tracer.started) || tracer.deadline.After(start.Add(budget+30*time.Millisecond)) {
		t.Fatalf("status poll deadline %s went past the original budget ending near %s", tracer.deadline, start.Add(budget))
	}
}

func TestTransactionStatusReadsCommittedOutcome(t *testing.T) {
	st, _ := criticalFaultStore(t, 2*time.Second)
	tx, err := st.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var xid string
	if err := tx.QueryRow(context.Background(), `SELECT pg_current_xact_id()::text`).Scan(&xid); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	status, err := st.TransactionStatus(xid)
	if err != nil || status != "committed" {
		t.Fatalf("transaction status=%q err=%v", status, err)
	}
	if _, err := st.TransactionStatus("not-an-xid"); err == nil {
		t.Fatal("invalid transaction ID did not return a query error")
	}
	unknown := &UnresolvedCommitError{XID: xid, Cause: errors.New("acknowledgement lost")}
	if unknown.Error() != "acknowledgement lost" || !errors.Is(unknown, unknown.Cause) {
		t.Fatalf("unresolved error=%v", unknown)
	}
}

// closedAfterSendTx models pgconn returning its "conn closed" lock error
// after COMMIT reached PostgreSQL. That error claims SafeToRetry, but the
// outcome must still come from the exact transaction status.
type closedAfterSendTx struct {
	pgx.Tx
	commit bool
}

type closedAfterSendError struct{}

func (closedAfterSendError) Error() string     { return "conn closed" }
func (closedAfterSendError) SafeToRetry() bool { return true }
func (closedAfterSendError) Unwrap() error     { return pgconn.ErrConnClosed }

func (tx *closedAfterSendTx) Commit(ctx context.Context) error {
	if tx.commit {
		if err := tx.Tx.Commit(ctx); err != nil {
			return err
		}
	} else {
		_ = tx.Tx.Rollback(ctx)
	}
	return closedAfterSendError{}
}

func TestClosedConnectionAtCommitIsReconciledNotCertified(t *testing.T) {
	for _, tc := range []struct {
		name               string
		commit             bool
		wantRow, rejection bool
	}{
		{"committed", true, true, false},
		{"aborted", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, table := criticalFaultStore(t, 2*time.Second)
			begin := func(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
				tx, err := st.pool.BeginTx(ctx, options)
				if err != nil {
					return nil, err
				}
				return &closedAfterSendTx{Tx: tx, commit: tc.commit}, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err := st.certifiedTxWithReconciliation(ctx, begin, func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO `+table+`(id, v) VALUES('closed', 1)`)
				return err
			}, time.Second)
			if tc.rejection != IsWriteRejected(err) || (!tc.rejection && err != nil) {
				t.Fatalf("closed-at-commit outcome err=%v rejected=%t", err, IsWriteRejected(err))
			}
			if got := faultRowCount(t, st, table, "closed") == 1; got != tc.wantRow {
				t.Fatalf("durable row present=%t, want %t", got, tc.wantRow)
			}
		})
	}
}
