package game

import (
	"testing"

	"wydgo/internal/model"
)

const (
	warTowerX = 2500
	warTowerY = 1870
)

func newTowerRehearsal(t *testing.T) *warRehearsal {
	return newScheduledRehearsal(t, "2026-09-14 20:59", func(w *World) { w.guilds.Wars.Castle.Owner = 1 })
}

// captureTower repeats the lethal hit until the guild holds the tower. Every
// hit after the capture is a repeated request.
func (h *warRehearsal) captureTower(i int) {
	h.t.Helper()
	guild := uint16(i + 1)
	for attempt := 0; attempt < 4; attempt++ {
		if h.contained() {
			h.restart()
			h.tick() // the tower returns with the stored owner
		}
		p := h.login(i, warTowerX, warTowerY)
		m := h.w.warTower()
		if m == nil {
			h.t.Fatal("the tower is absent during the battle")
		}
		for range 3 {
			h.w.captureWarTower(p, m, 10)
		}
		h.settle()
		if !h.contained() && h.w.guilds.Wars.Tower.Owner == guild {
			return
		}
	}
	h.t.Fatalf("guild %d cannot capture the tower: %+v", guild, h.w.guilds.Wars.Tower)
}

func warMedals(state *warState) int {
	total := 0
	for _, wars := range state.guilds.Clone().ChannelWars {
		total += len(wars.Medals)
	}
	return total
}

// Alpha holds the realm of the castle. Beta captures, Alpha recaptures and
// Beta captures again, so the realm changes once with a divisor of two.
func TestWarRehearsalTowerRound(t *testing.T) {
	steps := []string{"start", "capture", "recapture", "finish", "delivery"}
	warFaultCases(t, steps, func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
		h := newTowerRehearsal(t)
		before := h.ledger()
		during := func() {}
		if disconnect {
			during = func() { h.disconnect(0); h.disconnect(1) }
		}
		h.inject(outcome, during, func(a, b *warState) bool {
			from, to := a.guilds.Wars.Tower, b.guilds.Wars.Tower
			switch step {
			case "start":
				return !from.Started && to.Started
			case "capture":
				return from.Captures == 0 && to.Captures == 1
			case "recapture":
				return from.Captures == 1 && to.Captures == 2
			case "finish":
				return !from.Finished && to.Finished
			default:
				return to.Finished && warMedals(b) < warMedals(a)
			}
		})
		h.until("21:06:00")
		if h.contained() {
			h.restart()
			h.tick()
		}
		h.captureTower(1)
		h.captureTower(0)
		h.captureTower(1)
		// The winner waits in the arena. Medals go to the realm at the cutoff.
		h.until("21:34:58")
		if h.contained() {
			h.restart()
		}
		h.login(0, warTowerX, warTowerY)
		h.login(1, warTowerX, warTowerY)
		h.until("21:36:00")
		online := true
		if h.contained() {
			// A lost finish leaves no witness of the cutoff. The new process
			// finds the arena empty and gives no finish medal.
			online = !(step == "finish" && outcome == warUnknownLost)
			h.restart()
		}
		h.tick()
		h.login(0, 2100, 2100)
		h.login(1, 2101, 2100)
		h.until("21:40:00")
		if h.contained() {
			h.restart()
			h.login(0, 2100, 2100)
			h.login(1, 2101, 2100)
			h.until("21:44:00")
		}
		h.requireFault()
		if h.contained() || warMedals(h.stored()) != 0 {
			t.Fatal("a medal claim was not delivered")
		}
		want := "fame/1-500 fame/2+100 medal/alpha+1 medal/beta+3"
		if !online {
			want = "fame/1-500 fame/2+100 medal/alpha+1 medal/beta+2"
		}
		h.requireChange(before, want)
		// The finished round cannot pay again after another restart.
		h.restart()
		h.login(1, warTowerX, warTowerY)
		h.until("21:50:00")
		h.requireChange(before, want)
	})
}

// A full bag keeps the claim across a restart. One free slot receives it once.
func TestWarRehearsalTowerMedalFullBagRestart(t *testing.T) {
	h := newTowerRehearsal(t)
	before := h.ledger()
	h.until("21:06:00")
	h.captureTower(1)
	p := h.player(1)
	free := p.Char.Inv
	for i := range p.Char.Inv {
		if p.Char.Inv[i].Index == 0 {
			p.Char.Inv[i] = model.Item{Index: 401}
		}
	}
	for range 5 {
		h.tick()
	}
	if warMedals(h.stored()) != 1 || len(h.w.criticalWrites.queue.pending) != 0 {
		t.Fatal("a full bag consumed the medal claim")
	}
	p.Char.Inv = free
	h.restart()
	h.login(1, 2101, 2100)
	h.until("21:08:00")
	if warMedals(h.stored()) != 0 {
		t.Fatal("the medal did not follow the character")
	}
	h.requireChange(before, "medal/beta+1")
}
