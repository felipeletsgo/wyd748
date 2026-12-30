package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func checkVitalDelivery(t *testing.T, viewer, subject *Player, score, vitals int) map[uint16]int {
	t.Helper()
	counts := map[uint16]int{}
	for _, b := range readPvPTestPackets(t, viewer) {
		op := wire.ParseHeader(b).Type
		if (op == wire.OpSetHpMp || op == wire.OpUpdateScore) && binary.LittleEndian.Uint16(b[6:]) != subject.ID {
			continue
		}
		counts[op]++
		if op == wire.OpSetHpMp && !bytes.Equal(b[12:], wire.HpMp(subject.ID, wireScoreState(subject.Char))[12:]) {
			t.Fatal("intermediate vitals")
		}
		if op == wire.OpUpdateScore && !bytes.Equal(b[12:152], observedPlayerScorePacket(subject)[12:152]) {
			t.Fatal("intermediate score")
		}
	}
	if counts[wire.OpUpdateScore] != score || counts[wire.OpSetHpMp] != vitals {
		t.Fatalf("viewer %s: %v", viewer.Char.Name, counts)
	}
	return counts
}

func TestVitalDeliveryArrival(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Caster", 2200, 2200)
	old, _ := networkedTestPlayer(2, "Old", 2201, 2200)
	fresh, _ := networkedTestPlayer(3, "Fresh", 2236, 2200)
	held, s := networkedTestPlayer(4, "Held", 2237, 2200)
	w := worldWithNetworkedPlayers(p, old, fresh, held)
	old.show(p.ID)
	for s.QueueFree() > held.creationReserve()+1 {
		s.Send(wire.MessagePanel("held"))
	}
	p.Char.Class, p.Char.LearnedSkill = 3, 2
	w.skills = map[int]model.SkillDef{73: {Index: 73, ManaSpent: 45}}
	effectiveScore(p.Char).Mastery[1], effectiveScore(p.Char).SaveMana = 0, 0
	setPlayerCurMP(p.Char, 100)
	w.onIllusionMove(p, wire.IllusionMove(p.ID, p.X, p.Y, 2205, 2200, 2))
	if p.X != 2205 || playerCurMP(p.Char) != 55 {
		t.Fatal("illusion not applied")
	}
	for _, v := range []*Player{p, old, fresh} {
		checkVitalDelivery(t, v, p, 0, 1)
	}
	checkVitalDelivery(t, held, p, 0, 0)
	w.showPlayerTo(held, p)
	checkVitalDelivery(t, held, p, 0, 1)
	w.rematerializePlayerAfterRevive(p)
	for _, v := range []*Player{p, old, fresh, held} {
		checkVitalDelivery(t, v, p, 0, 1)
	}
}

func TestVitalDeliveryFloor(t *testing.T) {
	w, leader, p, _, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, leader, clock, 4)
	leader.X, leader.Y = 3455, 1310
	p.X, p.Y = 3418, 1316
	w.updatePlayerSpatial(p)
	effectiveScore(p.Char).MaxHP = 8000
	setPlayerCurHP(p.Char, 8000)
	readPvPTestPackets(t, p)
	for _, want := range []int{1, 0} {
		w.runeTrackFloorDamage(inst)
		counts := checkVitalDelivery(t, p, p, 0, want)
		if counts[0x3A2] < 4 || playerCurHP(p.Char) != 1000 {
			t.Fatalf("effects %v HP %d", counts, playerCurHP(p.Char))
		}
	}
}

func TestVitalDeliveryLevel(t *testing.T) {
	w, p, _, backend, q, release := criticalCargoFixture(t)
	observer := criticalGuildJoinRegister(t, w, 2, "Observer", p)
	observer.show(p.ID)
	p.Char.CP, p.Char.Score.Level, p.Char.Exp = 0, 10, mortalNextLevel[11]-1
	p.Char.Inv[0] = model.Item{Index: 412, UID: "cp-reward"}
	if err := w.queueItemExperience(p, 0, model.VolatileRule{Action: "grant_exp", Exp: 1, Consume: true}, 0); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	counts := checkVitalDelivery(t, p, p, 1, 0)
	checkVitalDelivery(t, observer, p, 0, 1)
	if counts[wire.OpUpdateEtc] != 1 || counts[wire.OpSendItem] == 0 || p.Char.Inv[0].Index != 0 || p.Char.Score.Level != 11 {
		t.Fatalf("progress %v", counts)
	}
}

func TestVitalDeliveryBlessingAndExpiry(t *testing.T) {
	w, p, master, _ := carbMasterTestWorld(t, "Carb_Mstr5")
	observer, _ := networkedTestPlayer(92, "Watcher", p.X, p.Y)
	w.players[observer.Session], w.playersByID[observer.ID] = observer, observer
	claimPlayers(w)
	w.updatePlayerSpatial(observer)
	w.updatePlayerSpatial(p)
	observer.show(p.ID)
	w.onUseNPC(p.Session, useNPCPacket(master.ID))
	settleWrites(w)
	for _, v := range []*Player{p, observer} {
		checkVitalDelivery(t, v, p, 1, 0)
	}
	now := time.Now()
	p.Char.Affects[0] = model.Affect{Type: 20, Value: 3, NextTick: now, ExpiresAt: now.Add(time.Minute)}
	p.Char.Affects[1] = model.Affect{Type: 11, Value: 15, ExpiresAt: now.Add(-time.Second)}
	prior := playerCurHP(p.Char)
	w.tickPlayerAffects(now)
	settleWrites(w)
	if playerCurHP(p.Char) >= prior || p.Char.Affects[1].Type != 0 {
		t.Fatal("damage or expiry missing")
	}
	for _, v := range []*Player{p, observer} {
		checkVitalDelivery(t, v, p, 1, 0)
	}
}

func TestVitalDeliveryDamageWhenHealthBonusExpires(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(base, boosted uint32) uint32
	}{
		{"damage-visible", func(base, _ uint32) uint32 { return base - 20 }},
		{"clamp-to-restored-limit", func(_, boosted uint32) uint32 { return boosted - 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "Poisoned", 2200, 2200)
			observer, _ := networkedTestPlayer(2, "Observer", 2201, 2200)
			w := worldWithNetworkedPlayers(p, observer)
			observer.show(p.ID)
			clock := newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
			w.clock = clock
			w.recalcPlayer(p.Char)
			base := playerMaxHP(p.Char)
			expires := clock.Now().Add(time.Second)
			p.Char.Affects[0] = model.Affect{Type: 35, Value: 10, ExpiresAt: expires}
			const damage = uint32(7)
			p.Char.Affects[1] = model.Affect{Type: 20, Value: int(damage), NextTick: expires, ExpiresAt: expires.Add(time.Minute)}
			w.recalcPlayer(p.Char)
			boosted := playerMaxHP(p.Char)
			if boosted != base*110/100 || boosted-base <= damage {
				t.Fatalf("health potion did not activate: base=%d, boosted=%d", base, boosted)
			}
			start := tc.start(base, boosted)
			setPlayerCurHP(p.Char, start)
			clock.Advance(time.Second)
			w.tickPlayerAffects(clock.Now())
			settleWrites(w)
			if maxHP, hp := playerMaxHP(p.Char), playerCurHP(p.Char); maxHP != base || hp != min(base, start-damage) || p.Char.Affects[0].Type != 0 {
				t.Fatalf("final HP = %d/%d, want %d/%d with potion removed", hp, maxHP, min(base, start-damage), base)
			}
			checkVitalDelivery(t, p, p, 1, 0)
			checkVitalDelivery(t, observer, p, 1, 0)
		})
	}
}
