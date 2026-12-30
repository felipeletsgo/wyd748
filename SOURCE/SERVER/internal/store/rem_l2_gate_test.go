package store

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type remL2FakeTx struct {
	pgx.Tx
	commit func(context.Context) error
}

func (tx *remL2FakeTx) Commit(ctx context.Context) error {
	if tx.commit != nil {
		return tx.commit(ctx)
	}
	return nil
}

func (tx *remL2FakeTx) Rollback(context.Context) error { return nil }

func TestRemL2WriterGate(t *testing.T) {
	s := &PostgresStore{}
	serialErr := &pgconn.PgError{Code: "40001"}
	okBegin := func(commit func(context.Context) error) postgresCriticalBegin {
		return func(context.Context, pgx.TxOptions) (pgx.Tx, error) {
			return &remL2FakeTx{commit: commit}, nil
		}
	}
	waitErr := func(ch <-chan error, name string) error {
		t.Helper()
		select {
		case err := <-ch:
			return err
		case <-time.After(10 * time.Second):
			t.Fatalf("%s timed out", name)
			return nil
		}
	}
	runSharedBatch := func(label string, checkBound bool) {
		t.Helper()
		entered := make(chan struct{}, postgresCriticalGateWeight)
		release := make(chan struct{})
		var active atomic.Int32
		dones := make([]chan error, postgresCriticalGateWeight)
		for i := range dones {
			done := make(chan error, 1)
			dones[i] = done
			go func() {
				done <- certifiedSerializableTxWithGate(context.Background(), okBegin(nil), func(context.Context, pgx.Tx) error {
					active.Add(1)
					entered <- struct{}{}
					<-release
					active.Add(-1)
					return nil
				}, &s.criticalGate)
			}()
		}
		for i := 0; i < postgresCriticalGateWeight; i++ {
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: shared writer %d did not enter", label, i)
			}
		}
		if got := active.Load(); got != postgresCriticalGateWeight {
			t.Fatalf("%s: active shared writers = %d, want %d", label, got, postgresCriticalGateWeight)
		}
		if checkBound {
			var extraBegan atomic.Bool
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			err := certifiedSerializableTxWithGate(ctx, func(context.Context, pgx.TxOptions) (pgx.Tx, error) {
				extraBegan.Store(true)
				return &remL2FakeTx{}, nil
			}, func(context.Context, pgx.Tx) error { return nil }, &s.criticalGate)
			if !IsWriteRejected(err) || !errors.Is(err, context.DeadlineExceeded) || extraBegan.Load() {
				t.Fatalf("%s: 5th shared writer err=%v began=%v, want rejected deadline without begin", label, err, extraBegan.Load())
			}
		}
		close(release)
		for i, done := range dones {
			if err := waitErr(done, label); err != nil {
				t.Fatalf("%s: shared writer %d failed: %v", label, i, err)
			}
		}
	}

	// 1. Simultaneous shared writers up to bound 4.
	runSharedBatch("simultaneous shared", true)

	// 2. Canceled exclusive retry while a shared writer holds a slot.
	holderIn := make(chan struct{}, 1)
	releaseHolder := make(chan struct{})
	holderDone := make(chan error, 1)
	go func() {
		holderDone <- certifiedSerializableTxWithGate(context.Background(), okBegin(nil), func(context.Context, pgx.Tx) error {
			holderIn <- struct{}{}
			<-releaseHolder
			return nil
		}, &s.criticalGate)
	}()
	select {
	case <-holderIn:
	case <-time.After(10 * time.Second):
		t.Fatal("shared holder did not enter")
	}

	exclCancelCtx, cancelExcl := context.WithCancel(context.Background())
	defer cancelExcl()
	var canceledExclAttempts atomic.Int32
	canceledExclDone := make(chan error, 1)
	go func() {
		canceledExclDone <- certifiedSerializableTxWithGate(exclCancelCtx, okBegin(func(context.Context) error {
			return serialErr
		}), func(context.Context, pgx.Tx) error {
			canceledExclAttempts.Add(1)
			return nil
		}, &s.criticalGate)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if !s.criticalGate.sem.TryAcquire(1) {
			break
		}
		s.criticalGate.sem.Release(1)
		if time.Now().After(deadline) {
			t.Fatal("exclusive retry did not queue on gate")
		}
		time.Sleep(time.Millisecond)
	}
	cancelExcl()
	err := waitErr(canceledExclDone, "canceled exclusive")
	if !IsWriteRejected(err) || !errors.Is(err, context.Canceled) || canceledExclAttempts.Load() != 1 {
		t.Fatalf("canceled exclusive err=%v attempts=%d, want rejected cancel after 1 attempt", err, canceledExclAttempts.Load())
	}
	close(releaseHolder)
	if err := waitErr(holderDone, "shared holder"); err != nil {
		t.Fatalf("shared holder failed: %v", err)
	}

	// 3. Successful exclusive retry blocks a shared writer until canceled.
	exclIn := make(chan struct{}, 1)
	releaseExcl := make(chan struct{})
	var exclAttempts atomic.Int32
	exclDone := make(chan error, 1)
	go func() {
		exclDone <- certifiedSerializableTxWithGate(context.Background(), okBegin(func(context.Context) error {
			if exclAttempts.Load() == 1 {
				return serialErr
			}
			return nil
		}), func(context.Context, pgx.Tx) error {
			if exclAttempts.Add(1) == 2 {
				exclIn <- struct{}{}
				<-releaseExcl
			}
			return nil
		}, &s.criticalGate)
	}()
	select {
	case <-exclIn:
	case <-time.After(10 * time.Second):
		t.Fatal("exclusive retry did not enter")
	}

	sharedCtx, cancelShared := context.WithCancel(context.Background())
	timer := time.AfterFunc(20*time.Millisecond, cancelShared)
	defer timer.Stop()
	defer cancelShared()
	var blockedSharedBegan atomic.Bool
	err = certifiedSerializableTxWithGate(sharedCtx, func(context.Context, pgx.TxOptions) (pgx.Tx, error) {
		blockedSharedBegan.Store(true)
		return &remL2FakeTx{}, nil
	}, func(context.Context, pgx.Tx) error { return nil }, &s.criticalGate)
	if !IsWriteRejected(err) || !errors.Is(err, context.Canceled) || blockedSharedBegan.Load() {
		t.Fatalf("canceled shared err=%v began=%v, want rejected cancel without begin", err, blockedSharedBegan.Load())
	}
	close(releaseExcl)
	if err := waitErr(exclDone, "successful exclusive"); err != nil {
		t.Fatalf("successful exclusive failed: %v", err)
	}
	if exclAttempts.Load() != 2 {
		t.Fatalf("successful exclusive attempts = %d, want 2", exclAttempts.Load())
	}

	// 4. Begin error releases slot and normal simultaneous shared capacity restores.
	beginErr := errors.New("begin failed")
	err = certifiedSerializableTxWithGate(context.Background(), func(context.Context, pgx.TxOptions) (pgx.Tx, error) {
		return nil, beginErr
	}, func(context.Context, pgx.Tx) error { return nil }, &s.criticalGate)
	if !IsWriteRejected(err) || !errors.Is(err, beginErr) {
		t.Fatalf("begin error = %v, want rejected %v", err, beginErr)
	}
	runSharedBatch("normal restore", false)
}
