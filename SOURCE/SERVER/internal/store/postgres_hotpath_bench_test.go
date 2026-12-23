package store

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

func buildLoadedBenchmarkAccount(prefix string, idx int) *model.Account {
	acc := &model.Account{
		Name:         fmt.Sprintf("%s%02d", prefix, idx),
		PasswordHash: "hash",
		Chars:        make([]model.Char, 4),
	}
	for slot := range acc.Chars {
		ch := model.Char{
			Name: fmt.Sprintf("%s%02dc%d", prefix, idx, slot),
			Score: &model.Score{
				Version: model.ScoreVersion,
				Level:   200,
			},
		}
		for eq := 0; eq < 10; eq++ {
			ch.Equip[eq] = model.Item{Index: uint16(1000 + eq), Eff: [6]byte{43, 9}}
		}
		for inv := 0; inv < 50; inv++ {
			ch.Inv[inv] = model.Item{Index: uint16(4011 + (inv % 5)), Eff: [6]byte{61, 10}}
		}
		acc.Chars[slot] = ch
	}
	for c := 0; c < 60; c++ {
		acc.Cargo[c] = model.Item{Index: uint16(412 + (c % 3)), Eff: [6]byte{61, 5}}
	}
	return acc
}

func BenchmarkUnchangedBatchLoadedAccounts(b *testing.B) {
	snapshots := make([]*accountSnapshot, 8)
	for i := range snapshots {
		acc := buildLoadedBenchmarkAccount("bu", i)
		snap, err := snapshotAccount(acc)
		if err != nil {
			b.Fatal(err)
		}
		snapshots[i] = snap
	}
	statePayload := []byte(`{"version":1,"affects":[]}`)
	st := &PostgresStore{}
	st.rememberUnchanged(snapshots, "char_uid_0001", statePayload)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%unchangedMaxSkips == 0 {
			st.rememberUnchanged(snapshots, "char_uid_0001", statePayload)
		} else {
			_ = st.unchangedBatch(snapshots, "char_uid_0001", statePayload)
		}
	}
}

func openHotpathBenchmarkPool(b *testing.B, tracer pgx.QueryTracer) (context.Context, *pgxpool.Pool) {
	b.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		b.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	b.Cleanup(cancel)

	schema := fmt.Sprintf("wyd_bench_%x", time.Now().UnixNano())
	adminCfg, err := pgx.ParseConfig(url)
	if err != nil {
		b.Fatal("parse test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminCfg)
	if err != nil {
		b.Fatal("connect test database")
	}
	b.Cleanup(func() { _ = admin.Close(context.Background()) })

	ident := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		b.Fatalf("create isolated schema: %v", err)
	}
	b.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+ident+" CASCADE"); err != nil {
			b.Error(err)
		}
	})

	poolCfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		b.Fatal("parse pool configuration")
	}
	poolCfg.ConnConfig.RuntimeParams["search_path"] = schema
	poolCfg.ConnConfig.Tracer = tracer
	poolCfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		b.Fatal("open pool")
	}
	b.Cleanup(pool.Close)

	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		b.Fatalf("apply schema: %v", err)
	}
	return ctx, pool
}

func BenchmarkWriteAccountSnapshotsPostgres(b *testing.B) {
	ctx, pool := openHotpathBenchmarkPool(b, nil)

	accounts := make([]*model.Account, 8)
	initial := make([]*accountSnapshot, 8)
	mutatedA := make([]*accountSnapshot, 8)
	mutatedB := make([]*accountSnapshot, 8)
	for i := range accounts {
		acc := buildLoadedBenchmarkAccount("bp", i)
		snap0, err := snapshotAccount(acc)
		if err != nil {
			b.Fatal(err)
		}
		initial[i] = snap0

		for inv := 0; inv < 30; inv++ {
			acc.Chars[0].Inv[inv].Eff[1] = 9
		}
		snapA, err := snapshotAccount(acc)
		if err != nil {
			b.Fatal(err)
		}
		mutatedA[i] = snapA

		for inv := 0; inv < 30; inv++ {
			acc.Chars[0].Inv[inv].Eff[1] = 10
		}
		snapB, err := snapshotAccount(acc)
		if err != nil {
			b.Fatal(err)
		}
		mutatedB[i] = snapB
	}

	tx0, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		b.Fatal(err)
	}
	if err := writeAccountSnapshots(ctx, tx0, initial, false); err != nil {
		_ = tx0.Rollback(ctx)
		b.Fatal(err)
	}
	if err := tx0.Commit(ctx); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		batch := mutatedA
		if i%2 == 1 {
			batch = mutatedB
		}
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			b.Fatal(err)
		}
		if err := writeAccountSnapshots(ctx, tx, batch, false); err != nil {
			_ = tx.Rollback(ctx)
			b.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

type hotpathQueryTrace struct {
	active bool
	stages map[string]struct {
		calls   int
		elapsed time.Duration
	}
	stage   string
	started time.Time
}

func (t *hotpathQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if !t.active {
		return ctx
	}
	sql := strings.TrimSpace(data.SQL)
	switch {
	case strings.Contains(sql, "character_states"):
		t.stage = "sidecar"
	case strings.Contains(sql, "character_names"), strings.Contains(sql, "INTO characters"),
		strings.Contains(sql, "FROM characters"), strings.Contains(sql, "UPDATE characters"):
		t.stage = "names-and-characters"
	case strings.Contains(sql, "item_instances"):
		t.stage = "ledger-read"
		if !strings.HasPrefix(sql, "SELECT") {
			t.stage = "ledger-write"
		}
	case strings.Contains(sql, "account_leases"), strings.Contains(sql, "game_processes"):
		t.stage = "lease"
	case strings.HasPrefix(sql, "commit"):
		t.stage = "commit"
	default:
		t.stage = "other"
	}
	t.started = time.Now()
	return ctx
}

func (t *hotpathQueryTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {
	if t.active {
		measurement := t.stages[t.stage]
		measurement.calls++
		measurement.elapsed += time.Since(t.started)
		t.stages[t.stage] = measurement
	}
}

func BenchmarkNormalPlayerStatePostgres(b *testing.B) {
	for _, scenario := range []string{"idle", "active-stable-items", "item-move"} {
		b.Run(scenario, func(b *testing.B) {
			trace := &hotpathQueryTrace{}
			_, pool := openHotpathBenchmarkPool(b, trace)
			st := newPostgresStore(pool, PostgresConfig{})
			acc := buildLoadedBenchmarkAccount("bench", 1)
			if err := st.SaveAccount(acc); err != nil {
				b.Fatal(err)
			}
			process, err := st.RegisterGameProcess()
			if err != nil {
				b.Fatal(err)
			}
			if owner, err := st.ClaimAccountLease(acc.Name, process, 1, 1, LeaseOrigin{}); err != nil || owner != "" {
				b.Fatalf("claim benchmark account: owner=%q err=%v", owner, err)
			}
			acc.PersistenceLeaseSession = 1
			ch := &acc.Chars[0]
			state := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 1}}
			if err := st.SavePlayerStateBatch(nil, ch.UID, state, acc); err != nil {
				b.Fatal(err)
			}
			trace.stages = make(map[string]struct {
				calls   int
				elapsed time.Duration
			})
			trace.active = true
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if scenario != "idle" {
					ch.Exp = uint32(i + 1)
				}
				if scenario == "item-move" {
					ch.Inv[0], ch.Inv[1] = ch.Inv[1], ch.Inv[0]
				}
				if err := st.SavePlayerStateBatch(nil, ch.UID, state, acc); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			trace.active = false
			commits := trace.stages["commit"].calls
			if scenario != "idle" && commits != b.N {
				b.Fatalf("committed %d active saves, want %d", commits, b.N)
			}
			if scenario != "item-move" && trace.stages["ledger-write"].calls != 0 ||
				scenario == "item-move" && trace.stages["ledger-write"].calls == 0 {
				b.Fatal("unexpected item ledger activity")
			}
			b.ReportMetric(float64(b.N-commits)/float64(b.N), "skips/op")
			var calls int
			var elapsed time.Duration
			for stage, m := range trace.stages {
				calls += m.calls
				elapsed += m.elapsed
				b.ReportMetric(float64(m.calls)/float64(b.N), stage+"-sql/op")
				b.ReportMetric(float64(m.elapsed.Microseconds())/float64(b.N), stage+"-us/op")
			}
			b.ReportMetric(float64(calls)/float64(b.N), "sql/op")
			b.ReportMetric(float64(elapsed.Microseconds())/float64(b.N), "traced-us/op")
		})
	}
}
