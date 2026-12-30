package game

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

func BenchmarkOptimizationAutosaveSlice(b *testing.B) {
	w, _, queue := inputFenceFixture()
	w.players = make(map[*net.Session]*Player, 900)
	claimPlayers(w)
	queue.pending[1] = &criticalPersistencePending{}
	for id := int64(1); id <= 900; id++ {
		name := fmt.Sprintf("autosave-%d", id)
		account := &model.Account{Name: name, Chars: make([]model.Char, 4)}
		for slot := range account.Chars {
			account.Chars[slot].UID = fmt.Sprintf("%s-%d", name, slot)
			claimPlayers(w)
		}
		if accountAutoSaveBucket(name) == 0 {
			queue.accounts[name] = 1
		}
		session := &net.Session{ID: id}
		w.players[session] = &Player{Session: session, Account: account, Char: &account.Chars[0], InWorld: true}
		claimPlayers(w)
	}
	now := time.Unix(1_700_000_000, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		w.autoSaveBucket = 0
		w.autoSaveAccounts(now)
		settleWrites(w)
	}
}

func BenchmarkOptimizationAccountWriteFence(b *testing.B) {
	w, p, queue := inputFenceFixture()
	queue.characters["unrelated"] = 1
	queue.pending[1] = &criticalPersistencePending{}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if w.criticalAccountWriteReserved(p.Account) {
			b.Fatal("unrelated UID fenced the account")
		}
	}
}

func BenchmarkOptimizationTimedItemSweep(b *testing.B) {
	w, _, _ := inputFenceFixture()
	w.players = make(map[*net.Session]*Player, 64)
	claimPlayers(w)
	now := time.Unix(1_700_000_000, 0)
	for id := int64(1); id <= 64; id++ {
		account := &model.Account{Name: fmt.Sprintf("timed-%d", id), Chars: make([]model.Char, 4)}
		for slot := range account.Chars {
			ch := &account.Chars[slot]
			ch.Score = &model.Score{}
			ch.Inv[1] = model.Item{Index: 3, ExpiresUnix: now.Unix() + 3600}
		}
		session := &net.Session{ID: id}
		w.players[session] = &Player{Session: session, Account: account, Char: &account.Chars[0], InWorld: true}
		claimPlayers(w)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		w.nextTimedItemSweep = time.Time{}
		w.tickTimedItems(now)
		settleWrites(w)
	}
}

func BenchmarkOptimizationGuildWarIdleEconomy(b *testing.B) {
	const sunday = "2026-11-29"
	local := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	w := inlineWorld(&World{guilds: &model.GuildRegistry{FameResetDay: sunday, Guilds: make([]model.Guild, 100)}})
	w.guilds.Wars.FameResetDay = sunday
	w.guilds.Wars.Cities = model.CityWarState{Phase: "finished", FameBids: true}
	for i := range w.guilds.Guilds {
		w.guilds.Guilds[i] = model.Guild{ID: uint16(i + 1), Members: make([]model.GuildMember, 24)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if pending, err := w.tickGuildWarEconomy(local); pending || err != nil {
			b.Fatalf("idle economy submitted a change: pending=%t err=%v", pending, err)
		}
	}
}

func optimizationAdmissionFixture(b *testing.B, reciprocal bool) (*World, *Player, *criticalPersistence) {
	b.Helper()
	p, _ := networkedTestPlayer(1, "OptimizeOwner", 2100, 2100)
	peer, _ := networkedTestPlayer(3, "OptimizePeer", 2101, 2100)
	w, _ := economyWorld(p, peer)
	w.clock = newFakeClock(time.Unix(1_700_000_000, 0))
	for _, participant := range []*Player{p, peer} {
		active := *participant.Char
		participant.Account.Chars = make([]model.Char, 4)
		claimPlayers(w)
		participant.Account.Chars[0] = active
		participant.Char = &participant.Account.Chars[0]
		claimPlayers(w)
		if !w.claimAccountSession(participant.Session, participant.Account.Name) {
			b.Fatal("failed to claim benchmark account")
		}
	}
	if reciprocal {
		p.Trade, peer.Trade = &TradeState{OpponentID: peer.ID}, &TradeState{OpponentID: p.ID}
	}
	_, _, q := inputFenceFixture()
	q.store = certified(&criticalBatchTestStore{&criticalTestStore{}})
	q.capacity = 1
	q.jobs = make(chan criticalPersistenceJob, 1)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return w, p, q
}

// Release the synthetic job without measuring worker or acknowledgement work.
func resetOptimizationAdmission(b *testing.B, w *World, q *criticalPersistence) {
	b.Helper()
	job := <-q.jobs
	q.pending[job.id].completed = true
	if err := q.acknowledge(job.id); err != nil {
		b.Fatal(err)
	}
	delete(w.criticalWrites.continuations, job.id)
}

func BenchmarkOptimizationPotionAdmission(b *testing.B) {
	for _, scenario := range []string{"accepted", "full", "cancellation", "cooldown"} {
		b.Run(scenario, func(b *testing.B) {
			w, p, q := optimizationAdmissionFixture(b, false)
			p.Char.Inv[0] = model.Item{Index: 900}
			rule := model.VolatileRule{Action: "restore", HP: 100, MP: 100, Consume: true}
			if scenario != "full" {
				setPlayerCurHP(p.Char, 500)
			}
			switch scenario {
			case "cancellation":
				p.Char.Affects[0] = model.Affect{Type: affectCancellation, ExpiresAt: w.now().Add(time.Minute)}
				settleWrites(w)
			case "cooldown":
				p.PotionReadyAt = w.now().Add(potionCooldown)
				settleWrites(w)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				err := w.queueBasicConsumable(p, 0, rule, model.ItemDef{})
				settleWrites(w)
				if scenario == "accepted" {
					if err != nil {
						b.Fatal(err)
					}
					resetOptimizationAdmission(b, w, q)
					settleWrites(w)
				} else {
					var rejection *nativeConsumableRejection
					if !errors.As(err, &rejection) {
						b.Fatalf("expected a gameplay refusal, got %v", err)
					}
				}
			}
		})
	}
}

func BenchmarkOptimizationAccountMutationAdmission(b *testing.B) {
	for _, tc := range []struct {
		name       string
		reciprocal bool
		reject     bool
	}{
		{name: "accepted"},
		{name: "producer_rejected", reject: true},
		{name: "accepted_with_trade", reciprocal: true},
		{name: "producer_rejected_with_trade", reciprocal: true, reject: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			w, p, q := optimizationAdmissionFixture(b, tc.reciprocal)
			proposed := accountStateSnapshot(p.Account)
			hooks := criticalAccountMutationHooks{check: func() error {
				if tc.reject {
					return errCriticalPersistenceIdentity
				}
				return nil
			}}
			apply := func() {}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				err := w.queueCriticalAccountWrite(p, proposed, criticalWrite{}, "benchmark", "", apply, nil, false, hooks)
				settleWrites(w)
				if tc.reject {
					if !errors.Is(err, errCriticalPersistenceIdentity) || len(q.pending) != 0 {
						b.Fatalf("expected a producer refusal without a pending write, got %v", err)
					}
					continue
				}
				if err != nil {
					b.Fatal(err)
				}
				resetOptimizationAdmission(b, w, q)
				settleWrites(w)
			}
		})
	}
}

func optimizationMobDropFixture() (*World, *Player, *Mob) {
	w := inlineWorld(&World{channel: 1, items: map[uint16]model.ItemDef{
		820: {Index: 820, Pos: 64},
		821: {Index: 821, Pos: 64, Grade: 5},
		823: {Index: 823},
	}})
	p := &Player{Char: &model.Char{
		Class: 3, LearnedSkill: 1 << (91 - 72), Citizenship: 1, Exp: 400_000_000,
		Score: testScore(model.Score{Mastery: [4]uint32{0, 0, 0, 40}}),
	}}
	p.Char.Equip[6] = model.Item{Index: 821}
	m := &Mob{X: 2103, Y: 2188, InstanceID: "audit-room", Def: &model.NPCDef{
		Name: "Loot fixture", Score: &model.Score{Level: 120}, Carry: make([]model.Item, model.MaxCarry),
	}}
	return w, p, m
}

type optimizationDropRNG struct {
	rng   *rand.Rand
	calls [][2]int
	first func()
}

func (r *optimizationDropRNG) Intn(n int) int {
	if len(r.calls) == 0 && r.first != nil {
		r.first()
	}
	roll := r.rng.Intn(n)
	r.calls = append(r.calls, [2]int{n, roll})
	return roll
}

func TestOptimizationMobDropSequence(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		expire     bool
	}{
		{name: "active-fairy", want: "43bcf310b80330a58464a93dd98483e400577fe89ca85dc76c3bbbfa4c63b1d1"},
		{name: "expires-during-kill", want: "1ac3c72ed66c749b8ccab8be34006e1bbf969776e04ae904984807f7790af184", expire: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, m := optimizationMobDropFixture()
			clock := newFakeClock(time.Unix(1_700_000_000, 0))
			w.clock = clock
			// This seed gives different loot when the fairy expires during the kill.
			rng := &optimizationDropRNG{rng: rand.New(rand.NewSource(283))}
			w.rng = rng
			if tc.expire {
				rng.first = func() { clock.Advance(time.Second) }
			}
			w.items[silverFairyIndex] = model.ItemDef{Index: silverFairyIndex,
				StaticEffects: []model.StaticEffect{{Name: "EF_WDAY", Value: 1}}}
			p.Char.Equip[fairySlot] = model.Item{Index: silverFairyIndex, ExpiresUnix: clock.Now().Unix() + 1}
			for slot := 1; slot < model.PlayerCarrySlots; slot++ {
				p.Char.Inv[slot] = model.Item{Index: 822}
			}
			p.Char.Gold = maxCharacterGold - 5
			w.volatiles = model.VolatileCatalog{
				Items:     map[uint16]model.VolatileRule{823: {Action: "ground_gold", Gold: 5}},
				ItemCodes: map[uint16]int{823: 1},
			}
			gear := model.Item{Index: 820, Eff: [6]byte{itemBonusGrade0 + 3, 4}}
			m.Def.Carry[0], m.Def.Carry[11], m.Def.Carry[16], m.Def.Carry[32] = gear, gear, gear, gear
			m.Def.Carry[12], m.Def.Carry[17] = model.Item{Index: 823}, model.Item{Index: 823}
			w.dropRates[0], w.dropRates[32] = 47, 19

			drops := w.planMobDrops(p, m)
			if p.Char.Gold != maxCharacterGold || p.Char.Inv[0].Index != gear.Index || len(drops) < 3 {
				t.Fatalf("fixture missed inventory or gold fallback: gold=%d inv=%v drops=%v", p.Char.Gold, p.Char.Inv[0], drops)
			}
			hash := sha256.New()
			// The hashes were recorded with a gold limit of two billion.
			fmt.Fprintf(hash, "%d/%v/%v", p.Char.Gold-(maxCharacterGold-2_000_000_000), p.Char.Inv[0].Eff, rng.calls)
			for _, drop := range drops {
				// Item UIDs repeat neither across kills nor across program runs.
				fmt.Fprintf(hash, "/%d/%x/%d/%d/%d/%s/%s/%d", drop.item.Index, drop.item.Eff,
					drop.inventoryPos, drop.x, drop.y, drop.instanceID, drop.source, drop.sourceSlot)
			}
			got := fmt.Sprintf("%x", hash.Sum(nil))
			if got != tc.want {
				t.Fatalf("ordinary loot and RNG sequence SHA-256 %s, want %s", got, tc.want)
			}
			t.Logf("ordinary loot and RNG sequence SHA-256 %s", got)
		})
	}
}

func BenchmarkOptimizationMobDropBonus(b *testing.B) {
	w, p, m := optimizationMobDropFixture()
	w.rng = fixedRNG{value: 1}
	const start, end = 24, 56
	for slot := start; slot < end; slot++ {
		m.Def.Carry[slot] = model.Item{Index: 820}
		w.dropRates[slot] = 100
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if got := w.planMobDrops(p, m); len(got) != 0 {
			b.Fatal("fixture must miss each eligible drop roll")
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*(end-start)), "ns/eligible-drop")
}
