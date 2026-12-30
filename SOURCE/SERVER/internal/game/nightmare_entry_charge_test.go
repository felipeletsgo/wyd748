package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func nightmareCelestial(p *Player, entries uint32) {
	p.Char.Evolution, p.Char.RuntimeScore = "celestial", nil
	p.Char.Score.Level = 100
	applyScore(p.Char)
	p.Char.NightmareTickets = entries
}

// Three parties can share one arcane room. Each Celestial pays one entry, also
// when another party opened the room.
func TestArcaneNightmareChargesEveryAdmission(t *testing.T) {
	rule := scheduledNightmareTestRule("arcane", 0)
	rule.PartyMode = "solo"
	start := time.Date(2026, 10, 16, 12, 1, 0, 0, time.UTC)

	t.Run("synchronous", func(t *testing.T) {
		w, first, second, _, clock := instanceTestWorld()
		clock.current = start
		first.Party, second.Party = nil, nil
		w.volatiles.Items[100] = rule
		for _, p := range []*Player{first, second} {
			nightmareCelestial(p, 2)
			p.Char.Inv[0] = model.Item{Index: 100}
			w.onUseItem(p.Session, useItemPacket(0, 0))
			settleWrites(w)
			if p.Char.Inv[0].Index != 0 || p.Char.NightmareTickets != 1 || w.itemInstanceForPlayer(p.ID) == nil {
				t.Fatalf("%s: item=%d entries=%d", p.Char.Name, p.Char.Inv[0].Index, p.Char.NightmareTickets)
			}
		}
	})
	for _, outcome := range []string{"commit", "rejection"} {
		t.Run("critical "+outcome, func(t *testing.T) {
			w, first, _, second, _, base, q, _, release := criticalInstanceEntryFixture(t, "water", outcome)
			first.Trade, second.Trade, first.Party, second.Party = nil, nil, nil, nil
			w.clock = newFakeClock(start)
			w.volatiles.Items[100] = rule
			release()
			for i, p := range []*Player{first, second} {
				nightmareCelestial(p, 2)
				p.Char.Inv[0] = model.Item{Index: 100}
				if err := w.queueCriticalInstanceTicket(p, 0, rule, ""); err != nil {
					t.Fatal(i, err)
				}
				awaitCriticalWrite(t, base.entered)
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				item, entries := uint16(0), uint32(1)
				if outcome == "rejection" {
					item, entries = 100, 2
				}
				if p.Char.Inv[0].Index != item || p.Char.NightmareTickets != entries {
					t.Fatalf("player %d: item=%d entries=%d", i, p.Char.Inv[0].Index, p.Char.NightmareTickets)
				}
			}
		})
	}
}
