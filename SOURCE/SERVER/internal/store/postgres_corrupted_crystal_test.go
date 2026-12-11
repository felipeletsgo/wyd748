package store

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestPostgresCorruptedCrystalOccurrence(t *testing.T) {
	fixture, ctx := newIsolatedPostgresStoreForCoverage(t)
	openChannel := func(channel byte) *PostgresStore {
		t.Helper()
		// Separate registrations on the fixture's isolated PostgreSQL schema.
		st := &PostgresStore{pool: fixture.pool, instanceChannel: channel, operationTimeout: 5 * time.Second}
		if _, err := st.RegisterGameProcess(); err != nil {
			t.Fatal(err)
		}
		return st
	}
	startsAt := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	one, rival, two := openChannel(1), openChannel(1), openChannel(2)
	check := func(st *PostgresStore, channel byte, date time.Time, want bool) {
		t.Helper()
		if claimed, err := st.ClaimCorruptedCrystal(channel, date); err != nil || claimed != want {
			t.Fatalf("channel %d, start %v: claimed=%t, want %t, error=%v", channel, date, claimed, want, err)
		}
	}
	if claimed, err := two.ClaimCorruptedCrystal(1, startsAt); claimed || !IsWriteRejected(err) {
		t.Fatalf("cross-channel claim: claimed=%t, error=%v", claimed, err)
	}
	results := make(chan struct {
		claimed bool
		err     error
	}, 2)
	for _, st := range []*PostgresStore{one, rival} {
		go func(st *PostgresStore) {
			claimed, err := st.ClaimCorruptedCrystal(1, startsAt)
			results <- struct {
				claimed bool
				err     error
			}{claimed, err}
		}(st)
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.claimed == second.claimed {
		t.Fatalf("concurrent claim: %+v and %+v", first, second)
	}
	check(two, 2, startsAt, true)
	if err := one.SaveCriticalInstanceState(&model.InstanceStateSnapshot{
		Version: model.InstanceStateVersion, GamblePool: 100,
	}); err != nil {
		t.Fatal(err)
	}
	restarted := openChannel(1)
	check(restarted, 1, startsAt, false)
	check(openChannel(2), 2, startsAt, false)
	check(restarted, 1, startsAt.AddDate(0, 0, 7), true)
	check(restarted, 1, startsAt, false)
	state, err := restarted.LoadInstanceState()
	if err != nil || state.GamblePool != 100 {
		t.Fatalf("claim changed saved channel globals: %+v, error=%v", state, err)
	}
	if _, err := fixture.pool.Exec(ctx, `DELETE FROM game_processes WHERE process=$1`, *one.leaseProcess.Load()); err != nil {
		t.Fatal(err)
	}
	if claimed, err := one.ClaimCorruptedCrystal(1, startsAt.AddDate(0, 0, 14)); claimed || !errors.Is(err, ErrGameProcessFenced) {
		t.Fatalf("retired process claim: claimed=%t, error=%v", claimed, err)
	}
	check(restarted, 1, startsAt.AddDate(0, 0, 14), true)
}
