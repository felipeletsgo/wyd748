package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

// One entrant whose payment or settlement does not finish must not cancel
// Colosseum A for the entrants who are ready.
func TestColosseumDropsOnlyTheLateEntrant(t *testing.T) {
	for _, mode := range []string{"payment held", "settlement refused"} {
		t.Run(mode, func(t *testing.T) {
			st := newRemL3RefundStore()
			st.entered = make(chan remL3RefundBatchWrite, 512)
			start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
			w, clock, q := remL3RefundWorld(t, st, start, 2, 8)
			var players []*Player
			for i, name := range []string{"readya", "readyb", "slowone"} {
				seedRemL3RefundAccount(st, name, "uid-"+name, true)
				players = append(players, loadRemL3RefundPlayer(t, w, st, uint16(i+1), name, 2615, 1726))
			}
			slow, held := players[2], 0
			gate := make(chan struct{})
			if mode == "payment held" {
				slow.Char.ColosseumElixirCredit = false
				slow.Char.Inv[2] = model.Item{Index: colosseumElixirItem}
				st.gates["slowone"], held = gate, 1
			} else {
				st.failures["slowone"] = criticalCertifiedRejection(t)
			}
			settle := func() {
				for len(q.pending) > held {
					awaitReadyCriticalResults(t, q, 1)
					w.processCriticalCompletions(1)
				}
			}
			w.startColosseum(model.ColosseumTierA, start)
			for second := 0; second < 60; second++ {
				settle()
				if w.colosseum.stage != 1 {
					t.Fatalf("stage %d after %d seconds", w.colosseum.stage, second)
				}
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
			}
			if w.colosseum.stage != 2 || colosseumMobs(w) == 0 {
				t.Fatalf("the late entrant stopped the run: stage %d", w.colosseum.stage)
			}
			close(gate)
			held = 0
			st.mu.Lock()
			delete(st.failures, "slowone")
			st.mu.Unlock()
			for i := 0; i < 5; i++ {
				settle()
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
			}
			settle()
			if colosseumArea.contains(slow.X, slow.Y) || len(w.colosseum.dropped) != 0 {
				t.Fatal("the late entrant stayed in the arena")
			}
			for i, p := range players {
				late := i == 2
				if p.Char.ColosseumElixirCredit != late || st.storedCredit(p.Account.Name) != late || p.Char.ColosseumPendingCredit != "" {
					t.Fatalf("%s credit = %v, stored %v, marker %q", p.Account.Name, p.Char.ColosseumElixirCredit,
						st.storedCredit(p.Account.Name), p.Char.ColosseumPendingCredit)
				}
				if !late && !colosseumArea.contains(p.X, p.Y) {
					t.Fatal("a ready entrant left the arena")
				}
			}
			if slow.Char.Inv[2].Index != 0 {
				t.Fatal("the late payment kept the elixir and granted a credit")
			}
		})
	}
}
