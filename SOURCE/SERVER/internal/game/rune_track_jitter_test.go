package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestRuneTrackJitterDispatchesFloorAndPortals(t *testing.T) {
	for _, tc := range []struct {
		name string
		room int
	}{{"floor", 4}, {"portal", 5}} {
		t.Run(tc.name, func(t *testing.T) {
			w, leader, member, _, clock := runeTrackTestWorld(t)
			inst := enterRuneTrack(t, w, leader, clock, tc.room)
			start := inst.RuneTrack.Start
			clock.Advance(31 * time.Second)
			w.tickItemInstances(clock.Now())
			if inst.State != "combat" || inst.RuneTrack.Ticks != 1 {
				t.Fatal("combat did not enter on its first population boundary")
			}
			advance := func(offset time.Duration, ticks int) {
				t.Helper()
				clock.Advance(start.Add(offset).Sub(clock.Now()))
				w.tickItemInstances(clock.Now())
				settleWrites(w)
				if rt := inst.RuneTrack; rt.Ticks != ticks || !rt.NextTick.Equal(start.Add(time.Duration(31+ticks)*time.Second)) {
					t.Fatalf("at %s, ticks=%d, next=%s", offset, rt.Ticks, rt.NextTick.Sub(start))
				}
			}
			move := func(p *Player, x, y uint16) {
				p.X, p.Y, p.Char.X, p.Char.Y = x, y, x, y
				w.updatePlayerSpatial(p)
			}
			if tc.room == 4 {
				move(leader, 3455, 1310)
				move(member, 3440, 1310)
				effectiveScore(member.Char).MaxHP = 8000
				setPlayerCurHP(member.Char, 8000)
				for _, pulse := range []struct {
					offset time.Duration
					ticks  int
					hp     uint32
				}{
					{32800 * time.Millisecond, 2, 8000},
					{33150 * time.Millisecond, 3, 6000},
					{33500 * time.Millisecond, 3, 6000},
					{39250 * time.Millisecond, 9, 4000},
					{40025 * time.Millisecond, 10, 4000},
				} {
					advance(pulse.offset, pulse.ticks)
					if hp := playerCurHP(member.Char); hp != pulse.hp {
						t.Fatalf("at %s, HP=%d, want %d", pulse.offset, hp, pulse.hp)
					}
				}
			} else {
				w.rng = zeroRNG{}
				move(leader, 3363, 1224)
				leader.Char.Inv[3] = model.Item{Index: 4032}
				advance(44900*time.Millisecond, 14)
				if leader.X != 3363 || leader.Char.Inv[3].Index != 4032 {
					t.Fatal("portal checked before the fifteenth boundary")
				}
				advance(45150*time.Millisecond, 15)
				if leader.Char.Inv[3].Index != 0 || chebyshev(leader.X, leader.Y, 3390, 1250) > 4 ||
					chebyshev(member.X, member.Y, 3390, 1250) > 4 {
					t.Fatal("the delayed fifteenth boundary did not move both party members")
				}
				move(leader, 3363, 1224)
				leader.Char.Inv[3] = model.Item{Index: 4032}
				advance(45750*time.Millisecond, 15)
				if leader.X != 3363 || leader.Char.Inv[3].Index != 4032 {
					t.Fatal("a second update in the same boundary consumed the powder")
				}
			}
			ticks, hp := inst.RuneTrack.Ticks, playerCurHP(member.Char)
			powder := leader.Char.Inv[3]
			deadline := start.Add(runeTrackDuration)
			clock.Advance(deadline.Sub(clock.Now()))
			if w.tickRuneTrack(inst, clock.Now()) || !inst.RuneTrack.Settled || inst.RuneTrack.Ticks != ticks ||
				playerCurHP(member.Char) != hp || leader.Char.Inv[3] != powder {
				t.Fatal("combat expiration dispatched scheduled floor or portal work")
			}
		})
	}
}

func TestDelayedRecoveryKeepsTheScheduledPhase(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Player", 2200, 2200)
	w := worldWithNetworkedPlayers(p)
	start := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	w.clock = clock
	p.NextRegen = start.Add(8 * time.Second)
	effectiveScore(p.Char).RegenHP = 0
	setPlayerCurHP(p.Char, 100)
	for _, tc := range []struct {
		offset, next time.Duration
		hp           uint32
	}{
		{7900 * time.Millisecond, 8 * time.Second, 100},
		{24500 * time.Millisecond, 32 * time.Second, 300},
		{31900 * time.Millisecond, 32 * time.Second, 300},
		{32050 * time.Millisecond, 40 * time.Second, 500},
	} {
		clock.Advance(start.Add(tc.offset).Sub(clock.Now()))
		w.tickPlayerRegen(clock.Now())
		if hp := playerCurHP(p.Char); hp != tc.hp || !p.NextRegen.Equal(start.Add(tc.next)) {
			t.Fatalf("at %s, HP=%d, next=%s", tc.offset, hp, p.NextRegen.Sub(start))
		}
	}
}
