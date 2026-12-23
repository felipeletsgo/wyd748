package store

import (
	"testing"

	"wydgo/internal/model"
)

// BenchmarkEconomyAutosavePostgres measures one player save for each number of
// history rows. It also runs on a tree without the history, for a paired
// comparison.
func BenchmarkEconomyAutosavePostgres(b *testing.B) {
	for _, scenario := range []string{"experience", "gold", "potion-and-gold"} {
		b.Run(scenario, func(b *testing.B) {
			ctx, pool := openHotpathBenchmarkPool(b, nil)
			st := newPostgresStore(pool, PostgresConfig{})
			acc := buildLoadedBenchmarkAccount("bench", 1)
			ch := &acc.Chars[0]
			potion := model.Item{Index: 400, Eff: [6]byte{economyAmountEffect, 100}}
			ch.Inv[5] = potion
			if err := st.SaveAccount(acc); err != nil {
				b.Fatal(err)
			}
			state := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 1}}
			var history bool
			var first, last int64
			count := func(rows *int64) {
				if err := pool.QueryRow(ctx, `SELECT to_regclass('game_events') IS NOT NULL`).Scan(&history); err != nil {
					b.Fatal(err)
				}
				if history {
					if err := pool.QueryRow(ctx, `SELECT count(*) FROM game_events`).Scan(rows); err != nil {
						b.Fatal(err)
					}
				}
			}
			count(&first)
			b.ResetTimer()
			for i := range b.N {
				ch.Exp = uint32(i + 1)
				if scenario != "experience" {
					ch.Gold = uint32(1000 + i%2)
				}
				if scenario == "potion-and-gold" {
					ch.Inv[5].Eff[1] = byte(50 + i%2)
				}
				if err := st.SavePlayerStateBatch(nil, ch.UID, state, acc); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			count(&last)
			b.ReportMetric(float64(last-first)/float64(b.N), "history-rows/op")
		})
	}
}
