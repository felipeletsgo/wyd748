package game

import (
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/wire"
)

func newChallengeRehearsal(t *testing.T) *warRehearsal {
	t.Helper()
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	h := newScheduledRehearsal(t, "2026-09-15 12:00", func(w *World) { w.terrain = terrain })
	h.step = func(now time.Time) { h.w.tickPlayerChallenge(now) }
	return h
}

// duel sends the real invitation and answers it twice.
func (h *warRehearsal) duel() (a, b *Player) {
	h.t.Helper()
	a, b = h.login(0, 2100, 2100), h.login(1, 2101, 2100)
	a.show(b.ID)
	h.w.onPlayerChallenge(a.Session, wire.StandardParm2(wire.OpPlayerChallenge, a.ID, uint32(b.ID), 0))
	answer := challengeFrame(b.ID, a.ID, 0, b.ChallengeID)
	h.w.onChallengeDecision(b.Session, answer)
	match := h.w.playerChallenge
	if match == nil || len(match.seats) != 2 {
		h.t.Fatal("the invitation did not open the arena")
	}
	h.w.onChallengeDecision(b.Session, answer)
	h.w.onPlayerChallenge(a.Session, wire.StandardParm2(wire.OpPlayerChallenge, a.ID, uint32(b.ID), 0))
	h.w.onChallengeDecision(b.Session, answer)
	if h.w.playerChallenge != match || len(match.seats) != 2 {
		h.t.Fatal("a repeated answer changed the match")
	}
	return a, b
}

// The challenge has no bet and no reward. No outcome of a save, a death, a
// lost connection or a restart may change what a player owns.
func TestWarRehearsalChallengeKeepsWealth(t *testing.T) {
	for _, restart := range []bool{false, true} {
		warFaultCases(t, []string{"death", "deadline"}, func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
			h := newChallengeRehearsal(t)
			before, stored := h.ledger(), h.stored()
			a, b := h.duel()
			during := func() {}
			if disconnect {
				during = func() { h.disconnect(0) }
			}
			h.inject(outcome, during, func(_, _ *warState) bool { return true })
			if err := h.w.queueAccountAutoSave(a, h.clock.Now()); err != nil {
				t.Fatal(err)
			}
			h.settle()
			h.requireFault()
			if step == "death" && h.player(0) == a && !h.w.criticalPlayerReserved(a) {
				h.w.commitPvPKillMutation(h.w.preparePvPKillMutation(a, a.ID, func(bool) {}, b))
				h.settle()
				if playerCurHP(b.Char) != 0 {
					t.Fatal("the lethal hit did not stage a death")
				}
			}
			if restart {
				h.restart()
			}
			for range int(challengeDuration/time.Second) + 60 {
				h.tick()
			}
			h.recoverAccounts(outcome, restart)
			if h.w.playerChallenge != nil {
				t.Fatal("the match did not close")
			}
			a, b = h.player(0), h.player(1)
			for i, p := range []*Player{a, b} {
				if p != nil && (challengeArena.contains(p.X, p.Y) || playerCurHP(p.Char) == 0) {
					t.Fatalf("player %d stays in the arena or dead", i)
				}
			}
			h.login(0, 2100, 2100)
			h.login(1, 2101, 2100)
			h.requireChange(before, "")
			for name, old := range stored.accounts {
				was, now := old.Chars[0], h.stored().accounts[name].Chars[0]
				if now.CP != was.CP || now.Exp != was.Exp || now.Hold != was.Hold || challengeArena.contains(now.X, now.Y) {
					t.Fatalf("%s: CP %d -> %d, EXP %d -> %d, held %d -> %d, position %d,%d", name,
						was.CP, now.CP, was.Exp, now.Exp, was.Hold, now.Hold, now.X, now.Y)
				}
			}
			// The players can start another match.
			h.duel()
		})
	}
}
