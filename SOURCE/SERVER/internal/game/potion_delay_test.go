package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestPotionDelayIsSharedAndAcceptsEarlyPackets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rule  model.VolatileRule
		delay time.Duration
	}{
		{"HP", model.VolatileRule{Action: "restore", HP: 100}, 500 * time.Millisecond},
		{"MP", model.VolatileRule{Action: "restore", MP: 100}, 500 * time.Millisecond},
		{"HP and MP", model.VolatileRule{Action: "restore", HP: 100, MP: 100}, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := useItemWorld(tc.rule)
			clock := newFakeClock(time.Unix(1_800_000_000, 0))
			w.clock = clock
			use := func() bool {
				setPlayerCurHP(p.Char, 100)
				setPlayerCurMP(p.Char, 100)
				w.onUseItem(p.Session, useItemPacket(0, 0))
				settleWrites(w)
				return playerCurHP(p.Char) != 100 || playerCurMP(p.Char) != 100
			}
			if !use() || use() {
				t.Fatal("only the first of two potions must restore")
			}
			clock.Advance(tc.delay - potionEarlyLimit - time.Millisecond)
			if use() {
				t.Fatal("a potion before the early limit was accepted")
			}
			clock.Advance(time.Millisecond)
			if !use() {
				t.Fatal("a packet at the early limit was refused")
			}
			// The early packet does not shorten the next delay.
			clock.Advance(tc.delay - time.Millisecond)
			if use() {
				t.Fatal("an early packet raised the potion rate")
			}
		})
	}
}

// A client that sends without a pause gets two potions for each second.
func TestContinuousPotionUseKeepsTheRate(t *testing.T) {
	w, p, _ := useItemWorld(model.VolatileRule{Action: "restore", HP: 1})
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	setPlayerCurHP(p.Char, 100)
	for range 1000 {
		w.onUseItem(p.Session, useItemPacket(0, 0))
		settleWrites(w)
		drainPlayerPackets(p)
		clock.Advance(10 * time.Millisecond)
	}
	if got := playerCurHP(p.Char) - 100; got < 20 || got > 21 {
		t.Fatalf("potions in 10 seconds=%d, want 20 or 21", got)
	}
}
