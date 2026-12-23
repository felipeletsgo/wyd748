package game

import (
	"testing"

	"wydgo/internal/model"
)

// warCityPositions are public tiles inside each city.
var warCityPositions = [4][2]uint16{{2100, 2100}, {2500, 1700}, {2460, 2000}, {3652, 3122}}

// Alpha owns Armia and Erion. Beta owns Azran and Nippleheim.
func newCityRehearsal(t *testing.T) *warRehearsal {
	return newScheduledRehearsal(t, "2026-09-12 11:59", func(w *World) {
		w.guilds.Wars.Castle.Owner = 1
		for city, owner := range []uint16{1, 2, 1, 2} {
			w.guilds.Wars.Cities.Territories[city].Owner = owner
		}
	})
}

func (h *warRehearsal) enterCity(i, city int) *Player {
	return h.login(i, warCityPositions[city][0], warCityPositions[city][1])
}

// bidCity repeats one cumulative bid until the store holds it, then repeats
// it once more. Only the increase can be charged.
func (h *warRehearsal) bidCity(i, city int, bid uint32) {
	h.t.Helper()
	guild := uint16(i + 1)
	saved := func() bool {
		for _, entry := range h.stored().guilds.Wars.Cities.Entries {
			if entry.Guild == guild && entry.City == city && entry.Bid == bid {
				return true
			}
		}
		return false
	}
	repeats := 0
	for attempt := 0; attempt < 8 && repeats < 2; attempt++ {
		if h.contained() {
			h.restart()
			h.tick()
		}
		if saved() {
			repeats++
		}
		p := h.enterCity(i, city)
		_ = h.w.registerCityWar(p, city, bid)
		_ = h.w.registerCityWar(p, city, bid)
		h.settle()
	}
	if repeats != 2 {
		h.t.Fatalf("guild %d has no bid of %d for city %d", guild, bid, city)
	}
}

// Beta attacks Armia and Alpha attacks Azran. Nobody defends. The challengers
// of Erion and Nippleheim do not come, so those owners stay.
func TestWarRehearsalFourCityWars(t *testing.T) {
	steps := []string{"opening", "bid", "raise", "reset", "preparing", "battle", "settlement"}
	warFaultCases(t, steps, func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
		h := newCityRehearsal(t)
		before := h.ledger()
		during := func() {}
		if disconnect {
			during = func() { h.disconnect(0); h.disconnect(1) }
		}
		bid := func(s *warState) uint32 {
			for _, entry := range s.guilds.Wars.Cities.Entries {
				if entry.Guild == 2 && entry.City == 0 {
					return entry.Bid
				}
			}
			return 0
		}
		h.inject(outcome, during, func(a, b *warState) bool {
			from, to := a.guilds.Wars.Cities.Phase, b.guilds.Wars.Cities.Phase
			switch step {
			case "opening":
				return from != to && to == "registration"
			case "bid":
				return bid(a) == 0 && bid(b) == 300
			case "raise":
				return bid(a) == 300 && bid(b) == 500
			case "reset":
				return a.guilds.FameResetDay != b.guilds.FameResetDay
			case "settlement":
				return from != to && to == "finished"
			default:
				return from != to && to == step
			}
		})
		recoverWorld := func() {
			if h.contained() {
				h.restart()
			}
		}
		h.jump("2026-09-12 12:00:00")
		recoverWorld()
		h.tick()
		h.bidCity(1, 0, 300)
		h.bidCity(0, 1, 100)
		h.bidCity(1, 0, 500)
		h.bidCity(1, 2, 50)
		h.bidCity(0, 3, 60)
		h.requireChange(before, "bid/1+160 bid/2+550 fame/1-160 fame/2-550")
		h.restart() // the night restart keeps the bids

		h.jump("2026-09-13 00:00:01")
		recoverWorld()
		h.tick()
		h.requireChange(before, "bid/1+160 bid/2+550 fame/1-2000 fame/2-2000")
		h.jump("2026-09-13 19:59:00")
		h.enterCity(0, 1)
		h.enterCity(1, 0)
		h.until("20:03:01")
		if h.contained() {
			h.restart()
			h.enterCity(0, 1)
			h.enterCity(1, 0)
		}
		h.until("20:06:01")
		recoverWorld()
		h.until("20:31:03")
		recoverWorld()
		h.tick()
		h.until("20:33:00")
		h.requireFault()

		unknown := outcome == warUnknownKept || outcome == warUnknownLost
		conquered := true
		switch step {
		case "preparing":
			// A stored preparation cannot continue in another process. A
			// disconnect before the summons leaves both attackers outside.
			conquered = outcome == warUnknownLost || !unknown && !disconnect
		case "battle":
			conquered = !unknown && !disconnect
		case "settlement":
			// The cutoff decided the scores before the disconnect.
			conquered = outcome != warUnknownLost
		}
		// Fame is zero after the weekly reset. Armia pays Beta 50 and Azran
		// then pays Alpha 50 and takes the 50 of Beta. Spent bids do not return.
		want := "fame/1-2000 fame/2-2000"
		if conquered {
			want = "fame/1-1950 fame/2-2000 owner/1/Armia+1 owner/1/Azran-1"
		}
		if h.contained() || h.w.guilds.Wars.Cities.Phase != "finished" {
			t.Fatalf("the city war did not close: %+v", h.w.guilds.Wars.Cities)
		}
		h.requireChange(before, want)
		h.restart()
		h.enterCity(0, 1)
		h.enterCity(1, 0)
		h.until("20:40:00")
		h.requireChange(before, want)
		for city, territory := range h.w.guilds.Wars.Cities.Territories {
			if territory.Challenger != 0 || territory.Bid != 0 {
				t.Fatalf("city %d keeps a challenger: %+v", city, territory)
			}
		}
	})
}

// A rejected or repeated bid cannot spend more fame than the guild has.
func TestWarRehearsalCityBidBounds(t *testing.T) {
	h := newCityRehearsal(t)
	before := h.ledger()
	h.jump("2026-09-12 12:00:00")
	p := h.enterCity(1, 0)
	for _, bid := range []struct {
		amount uint32
		want   error
	}{{2001, model.ErrCityBidFame}, {1999, nil}, {1998, model.ErrCityBidLower}, {2001, model.ErrCityBidFame}, {2000, nil}} {
		if err := h.w.registerCityWar(p, 0, bid.amount); err != bid.want {
			t.Fatalf("bid %d: %v, want %v", bid.amount, err, bid.want)
		}
		h.settle()
	}
	h.requireChange(before, "bid/2+2000 fame/2-2000")
}
