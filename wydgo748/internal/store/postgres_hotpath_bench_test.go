package store

import (
	"context"
	"fmt"
	"os"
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

func BenchmarkWriteAccountSnapshotsPostgres(b *testing.B) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		b.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	schema := fmt.Sprintf("wyd_bench_%x", time.Now().UnixNano())
	adminCfg, err := pgx.ParseConfig(url)
	if err != nil {
		b.Fatal("parse test database configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, adminCfg)
	if err != nil {
		b.Fatal("connect test database")
	}
	defer admin.Close(context.Background())

	ident := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		b.Fatalf("create isolated schema: %v", err)
	}
	b.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+ident+" CASCADE")
	})

	poolCfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		b.Fatal("parse pool configuration")
	}
	poolCfg.ConnConfig.RuntimeParams["search_path"] = schema
	poolCfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		b.Fatal("open pool")
	}
	defer pool.Close()

	if err := applyPostgresSchema(ctx, pool); err != nil {
		b.Fatalf("apply schema: %v", err)
	}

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
