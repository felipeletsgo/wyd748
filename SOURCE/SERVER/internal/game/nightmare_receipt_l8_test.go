package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func l8Nightmare(t *testing.T) (*World, *Player, *Player, *ItemInstance, *Mob, *Mob, *fakeClock) {
	t.Helper()
	w, p, member, _, clock := instanceTestWorld()
	w.gameplay = model.DefaultGameplayConfig()
	clock.current = time.Date(2026, 10, 16, 12, 3, 0, 0, time.UTC)
	rule := nightmareBossTestRule(w)
	settleWrites(w)
	w.volatiles.Items[100] = rule
	w.onUseItem(p.Session, useItemPacket(0, 0))
	settleWrites(w)
	clock.Advance(time.Minute)
	w.tickItemInstances(clock.Now())
	settleWrites(w)
	clock.Advance(10 * time.Minute)
	w.tickItemInstances(clock.Now())
	settleWrites(w)
	inst := w.itemInstances[rule.Instance.ID]
	if inst == nil || len(inst.MobIDs) != 2 {
		t.Fatal("missing room")
	}
	boss := w.mobsByID[inst.NightmareBossID]
	var ordinary *Mob
	for id := range inst.MobIDs {
		if id != inst.NightmareBossID {
			ordinary = w.mobsByID[id]
		}
	}
	if boss == nil || ordinary == nil {
		t.Fatal("missing targets")
	}
	for _, m := range []*Mob{ordinary, boss} {
		def := *m.Def
		def.ExpReward = 50
		m.Def = &def
	}
	claimCriticalTestPlayers(t, w, p, member)
	settleWrites(w)
	return w, p, member, inst, boss, ordinary, clock
}

func TestL8NightmareMixedBatch(t *testing.T) {
	for _, mode := range []string{"commit", "rejected", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			w, p, peer, inst, boss, ordinary, _ := l8Nightmare(t)
			base, q, release := l8RoomHold(t, w, "water-independent")
			if w.criticalKillParticipantsReserved(p, ordinary, boss) {
				t.Fatal("independent write stopped combat")
			}
			a, b := *p.Char, *peer.Char
			plans := []*killRewardPlan{w.planMobKill(p, ordinary, 100, 100), w.planMobKill(p, boss, 100, 100)}
			if plans[0] == nil || plans[1] == nil || !w.commitKillRewardBatch(p, plans, nil, "mixed room") {
				t.Fatal("batch refused")
			}
			write := awaitCriticalWrite(t, base.entered)
			if len(write.instanceKeys) != 1 || write.instanceKeys[0].RuntimeID != inst.RuntimeID || write.instanceKeys[0].Channel != w.instanceRowChannel() || len(write.instances.Instances) != 1 || !write.instances.Instances[0].NightmareBossKilled {
				t.Fatal("wrong room receipt")
			}
			if !w.criticalKillParticipantsReserved(peer, boss) || w.criticalInstanceRuntimeReserved("other") || inst.NightmareBossKilled || p.Char.Exp != a.Exp || peer.Char.Exp != b.Exp {
				t.Fatal("early reward or incorrect scope")
			}
			outsider, _ := networkedTestPlayer(8, "Outside", 2100, 2100)
			if w.criticalKillParticipantsReserved(outsider, &Mob{ID: 499}) {
				t.Fatal("public combat blocked")
			}
			id := q.accounts[accountSessionKey(p.Account.Name)]
			release()
			for j := 0; j < 2; j++ {
				result := awaitCriticalResult(t, q)
				if result.id == id {
					if mode == "rejected" {
						result.err = criticalCertifiedRejection(t)
					}
					if mode == "unknown" {
						result.err = errors.New("lost receipt")
					}
				}
				w.applyCriticalCompletion(result)
			}
			if w.shuttingDown || w.criticalInstanceRuntimeReserved("water-independent") || w.criticalInstanceRuntimeReserved(inst.RuntimeID) != (mode == "unknown") {
				t.Fatal("wrong retained keys")
			}
			if mode == "commit" {
				if !inst.NightmareBossKilled || inst.NightmareBossID != 0 || w.mobsByID[boss.ID] != nil {
					t.Fatal("boss not settled")
				}
				for _, account := range write.accounts {
					player := p
					if account.Name == peer.Account.Name {
						player = peer
					}
					if player.Char.Exp != account.Chars[player.CharSlot].Exp || player.Char.Gold != account.Chars[player.CharSlot].Gold {
						t.Fatal("reward differs from receipt")
					}
				}
			} else if inst.NightmareBossKilled || p.Char.Exp != a.Exp || peer.Char.Exp != b.Exp || boss.Dead != (mode == "unknown") || ordinary.Dead != (mode == "unknown") {
				t.Fatal("incorrect failed outcome")
			}
		})
	}
}

func TestL8NightmareReceiptPostgres(t *testing.T) {
	st := final3Database(t)
	w, p, peer, inst, boss, _, clock := l8Nightmare(t)
	for _, actor := range []*Player{p, peer} {
		if err := st.CreateAccount(actor.Account); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := w.instanceStateSnapshot()
	snapshot.GambleJackpot = 12345
	if err := st.SaveInstanceState(snapshot); err != nil {
		t.Fatal(err)
	}
	q := newCriticalTestQueue(t, st, 2, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	before := p.Char.Exp
	w.killMobState(p, boss, 100, 100)
	if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceWholeReserved() {
		t.Fatal("missing room scope")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	saved, err := st.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Instances) != 1 || !saved.Instances[0].NightmareBossKilled || saved.GambleJackpot != 12345 || inst.NightmareBossKilled || p.Char.Exp != before {
		t.Fatal("incorrect instance or global state")
	}
	earned := map[*Player]uint64{}
	for _, actor := range []*Player{p, peer} {
		account, err := st.LoadAccount(actor.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		earned[actor] = uint64(account.Chars[actor.CharSlot].Exp)
	}
	w.applyCriticalCompletion(result)
	if !inst.NightmareBossKilled || uint64(p.Char.Exp) != earned[p] || uint64(peer.Char.Exp) != earned[peer] || p.Char.Exp <= before {
		t.Fatalf("reward publication mismatch %v", earned)
	}
	next, _, _, _, nextClock := instanceTestWorld()
	nextClock.current = clock.Now().Add(time.Second)
	next.volatiles.Items[100] = nightmareBossTestRule(next)
	next.store = &gambleStore{load: saved}
	if err := next.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	restored := next.itemInstances[inst.RuntimeID]
	if restored == nil || !restored.NightmareBossKilled || restored.NightmareBossID != 0 || !restored.HardDeadline.Equal(inst.HardDeadline) {
		t.Fatal("restored boss or shifted deadline")
	}
}

func TestNightmareBossKeepsAdmissionTimeAtSettlement(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w, p, peer, inst, boss, _, clock := l8Nightmare(t)
	w.store = st
	for _, participant := range []*Player{p, peer} {
		if err := st.CreateAccount(participant.Account); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SaveInstanceState(w.instanceStateSnapshot()); err != nil {
		t.Fatal(err)
	}
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	cutoff := inst.HardDeadline
	clock.Advance(cutoff.Sub(clock.Now()))
	before := p.Char.Exp
	w.killMobStateAt(p, boss, boss.HP, boss.HP, cutoff)
	if len(q.pending) != 0 || boss.Dead || p.Char.Exp != before {
		t.Fatal("action at the cutoff entered persistence")
	}
	w.killMobStateAt(p, boss, boss.HP, boss.HP, cutoff.Add(-time.Nanosecond))
	if len(q.pending) != 1 || !w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceWholeReserved() {
		t.Fatal("eligible defeat did not retain its room")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.tickItemInstances(clock.Now())
	if inst.NightmareBossKilled || p.Char.Exp != before || w.mobsByID[boss.ID] != boss {
		t.Fatal("room or account changed before acknowledgement")
	}
	saved, err := st.LoadInstanceState()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Instances) != 1 || !saved.Instances[0].NightmareBossKilled ||
		!saved.Instances[0].HardDeadline.Equal(cutoff) {
		t.Fatal("durable boss result lost its original cutoff")
	}
	w.applyCriticalCompletion(result)
	account, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	if p.Char.Exp <= before || p.Char.Exp != account.Chars[0].Exp ||
		!inst.NightmareBossKilled || w.mobsByID[boss.ID] != nil {
		t.Fatal("boss defeat or account reward did not settle")
	}
}

func TestL8NightmareConcurrentExit(t *testing.T) {
	w, p, _, inst, boss, _, clock := l8Nightmare(t)
	const id = "expired-room"
	w.itemInstances[id] = &ItemInstance{RuntimeID: id, Config: model.VolatileInstance{ID: id, ExitX: 2100, ExitY: 2100}, HardDeadline: clock.Now()}
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 8), release: gate}
	q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 2, 6)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	w.killMobState(p, boss, 100, 100)
	kill := awaitCriticalWrite(t, base.entered)
	killID := q.accounts[accountSessionKey(p.Account.Name)]
	w.tickItemInstances(clock.Now())
	exit := awaitCriticalWrite(t, base.entered)
	if len(kill.instanceKeys) != 1 || kill.instanceKeys[0].RuntimeID != inst.RuntimeID || len(exit.instanceKeys) != 1 || exit.instanceKeys[0].RuntimeID != id || len(exit.instances.Instances) != 0 {
		t.Fatal("overlapping room mutations")
	}
	release()
	first, last := awaitCriticalResult(t, q), awaitCriticalResult(t, q)
	if first.id == killID {
		first, last = last, first
	}
	w.applyCriticalCompletion(first)
	if w.itemInstances[id] != nil || w.criticalInstanceRuntimeReserved(id) || !w.criticalInstanceRuntimeReserved(inst.RuntimeID) || inst.NightmareBossKilled {
		t.Fatal("expiry moved the combat boundary")
	}
	w.applyCriticalCompletion(last)
	if !inst.NightmareBossKilled || w.itemInstances[inst.RuntimeID] != inst || w.mobsByID[boss.ID] != nil || w.criticalInstanceRuntimeReserved(inst.RuntimeID) || len(q.pending) != 0 || w.shuttingDown {
		t.Fatal("unrelated expiry invalidated the kill")
	}
}
