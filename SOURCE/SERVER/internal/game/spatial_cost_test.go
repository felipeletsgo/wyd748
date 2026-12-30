package game

import (
	"fmt"
	"slices"
	"testing"
	"time"
	"wydgo/internal/model"
)

func spatialCostActor(id, x, y uint16) *Mob {
	return &Mob{ID: id, X: x, Y: y, HP: 40, Def: &model.NPCDef{Name: "Patrol", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, MaxHP: 40, CurHP: 40}}}
}

func spatialCostWalls(w *World, count, local int) {
	for i := range count + local {
		m := spatialCostActor(uint16(4000+i), 3200, 3200)
		if i < count {
			m.SummonKind = summonKindThornWall
		} else {
			m.X, m.Y = 2101, 2101
		}
		w.registerMobSpatial(m)
		settleWrites(w)
	}
}

func BenchmarkSpatialCost(b *testing.B) {
	for _, n := range []int{0, 32, 256} {
		for _, rooms := range []int{0, 80} {
			b.Run(fmt.Sprintf("move%drooms%d", n, rooms), func(b *testing.B) {
				w, ps := l11Directory(n-1, rooms)
				m := spatialCostActor(3500, 2095, 2100)
				w.registerMobSpatial(m)
				settleWrites(w)
				for _, p := range ps {
					p.show(m.ID)
				}
				b.ReportAllocs()
				for b.Loop() {
					prev := m.X
					m.X = 4191 - prev
					w.publishMobMove(m, prev, m.Y, 4)
					settleWrites(w)
					for _, p := range ps {
						if _, ok := p.Session.DequeuePacketForTest(); !ok {
							b.Fatal("missing move")
						}
					}
				}
			})
		}
	}
	for _, count := range []int{12, 24, 48} {
		for _, local := range []int{0, 16, 64} {
			b.Run(fmt.Sprintf("walls%dlocal%d", count, local), func(b *testing.B) {
				w := testSpatialWorld(nil)
				spatialCostWalls(w, count, local)
				settleWrites(w)
				b.ReportAllocs()
				for b.Loop() {
					if w.thornWallAt(2100, 2100, "") {
						b.Fatal("unexpected wall")
					}
				}
			})
		}
	}
	b.Run("pets", func(b *testing.B) {
		w := testSpatialWorld(nil)
		for i := range 156 {
			m := spatialCostActor(uint16(4000+i), 2000, 2000)
			m.SummonerID = uint16(i + 1)
			if i < 48 {
				m.SummonKind = summonKindMount
				m.Def.Equip.Rosto.Index = criaPetFaceBase
			}
			w.registerMobSpatial(m)
			settleWrites(w)
		}
		b.ReportAllocs()
		for b.Loop() {
			for id := uint16(1); id <= 144; id++ {
				if (w.findCriaPet(id) != nil) != (id <= 48) {
					b.Fatal(id)
				}
			}
		}
	})
	b.Run("register", func(b *testing.B) {
		w := testSpatialWorld(nil)
		m := spatialCostActor(3900, 2000, 2000)
		m.SummonerID = 1
		m.SummonKind = summonKindMount
		m.Def.Equip.Rosto.Index = criaPetFaceBase
		b.ReportAllocs()
		for b.Loop() {
			w.registerMobSpatial(m)
			settleWrites(w)
			w.unregisterMobSpatial(m)
			settleWrites(w)
		}
	})
	for _, local := range []int{0, 16, 64} {
		b.Run(fmt.Sprintf("tick%d", local), func(b *testing.B) {
			w, ps := l11Directory(31, 0)
			w.clock = newFakeClock(time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC))
			w.rng = fixedRNG{}
			w.nextQuestZoneGuard = w.now().Add(time.Hour)
			settleWrites(w)
			w.nextQuestZoneReset = w.nextQuestZoneGuard
			w.nextAutoSave = w.now().Add(accountAutoSaveSliceInterval)
			settleWrites(w)
			spatialCostWalls(w, 48, local)
			settleWrites(w)
			m := spatialCostActor(3500, 2095, 2100)
			w.registerMobSpatial(m)
			settleWrites(w)
			for _, p := range ps {
				p.Party = nil
				p.show(m.ID)
			}
			times := make([]int64, 0, 8192)
			b.ReportAllocs()
			for b.Loop() {
				start := time.Now()
				for _, p := range ps {
					if w.thornWallAt(p.X, p.Y, "") {
						b.Fatal("wall")
					}
				}
				prev := m.X
				m.X = 4191 - prev
				w.publishMobMove(m, prev, m.Y, 4)
				settleWrites(w)
				w.tick()
				settleWrites(w)
				times = append(times, time.Since(start).Nanoseconds())
				if w.shuttingDown {
					b.Fatal("shutdown")
				}
				for _, p := range ps {
					for p.Session.QueuedPacketsForTest() > 0 {
						p.Session.DequeuePacketForTest()
					}
				}
			}
			slices.Sort(times)
			b.ReportMetric(float64(times[(len(times)-1)*99/100]), "p99-ns")
		})
	}
}
