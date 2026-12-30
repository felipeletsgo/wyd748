package game

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

const (
	colosseumWaitX = 2615
	colosseumWaitY = 1726
	colosseumLoot  = 419
)

// newColosseumRehearsal puts two mortals in the waiting area at a UTC time.
func newColosseumRehearsal(t *testing.T, start time.Time) *warRehearsal {
	t.Helper()
	build := func() *World {
		w, _ := colosseumWorld(t, start)
		w.playersByCharacterUID = make(map[string]*Player)
		claimPlayers(w)
		return w
	}
	w := build()
	players := make([]*Player, 2)
	for i := range players {
		p, _ := networkedTestPlayer(uint16(i+1), []string{"AlphaLeader", "BetaLeader"}[i], uint16(colosseumWaitX+2*i), colosseumWaitY)
		p.Char.Gold = 1000
		p.Char.Inv[0] = model.Item{Index: colosseumElixirItem, UID: fmt.Sprintf("%032x", 0x3170+i)}
		w.players[p.Session], w.playersByID[p.ID], players[i] = p, p, p
		claimPlayers(w)
		w.indexPlayerCharacter(p)
		settleWrites(w)
		w.updatePlayerSpatial(p)
		settleWrites(w)
	}
	h := newWarRehearsal(t, w, newFakeClock(start), build, players...)
	settleWrites(w)
	h.step = func(now time.Time) { h.w.tickColosseum(now) }
	return h
}

// recoverAccounts ends the containment of an account write. PostgreSQL can
// report the outcome later, or the process restarts first.
func (h *warRehearsal) recoverAccounts(outcome warOutcome, restart bool) {
	h.t.Helper()
	if !h.contained() {
		return
	}
	if restart {
		h.restart()
		return
	}
	status := "aborted"
	if outcome == warUnknownKept {
		status = "committed"
	}
	var reports []quarantineStatus
	for id := range h.w.criticalQuarantine {
		reports = append(reports, quarantineStatus{id: id, status: status})
	}
	h.w.onQuarantineStatus(reports)
	if h.contained() {
		h.t.Fatalf("a write keeps its fence after PostgreSQL reported %s", status)
	}
	h.settle()
}

func (h *warRehearsal) enterColosseum() {
	for i := range h.names {
		h.login(i, uint16(colosseumWaitX+2*i), colosseumWaitY)
	}
}

// entries counts each unused entry: the elixir, the saved credit and the
// credit that a run holds.
func (l warLedger) entries() int64 {
	return l[fmt.Sprintf("item/%d", colosseumElixirItem)] + l["credit"] + l["pending credit"]
}

// playColosseumA runs one Colosseum A and returns how many paid players were
// in the arena when the combat opened.
func (h *warRehearsal) playColosseumA(outcome warOutcome, restart bool) (entered int64) {
	h.t.Helper()
	h.enterColosseum()
	for h.clock.Now().Format("15:04:05") < "20:18:00" {
		if h.contained() {
			h.recoverAccounts(outcome, restart)
			h.enterColosseum()
		}
		opening := h.w.colosseum.stage == 1
		var paid int64
		for p, ch := range h.w.colosseum.paid {
			if h.w.colosseumPayerPresent(p) && p.Char == ch {
				paid++
			}
		}
		h.tick()
		if opening && h.w.colosseum.stage == 2 {
			entered += paid
		}
		if at := h.clock.Now().Format("15:04:05"); at == "20:05:30" || at == "20:08:00" {
			h.enterColosseum() // a player who lost the connection comes back
		}
	}
	h.recoverAccounts(outcome, restart)
	h.enterColosseum()
	h.settle()
	return entered
}

// One entry opens one combat. An event without combat keeps the entry.
func TestWarRehearsalColosseumEntries(t *testing.T) {
	for _, restart := range []bool{false, true} {
		warFaultCases(t, []string{"charge", "settlement", "decision", "finalization"},
			func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
				h := newColosseumRehearsal(t, time.Date(2026, 10, 21, 20, 4, 55, 0, time.UTC))
				before := h.ledger()
				during := func() {}
				if disconnect {
					during = func() { h.disconnect(0); h.disconnect(1) }
				}
				h.inject(outcome, during, func(a, b *warState) bool {
					from := &a.accounts["alphaleaderaccount"].Chars[0]
					to := &b.accounts["alphaleaderaccount"].Chars[0]
					switch step {
					case "charge":
						return !from.ColosseumElixirCredit && from.ColosseumPendingCredit == "" && to.ColosseumElixirCredit
					case "settlement":
						return from.ColosseumPendingCredit == "" && to.ColosseumPendingCredit != ""
					case "decision":
						return from.ColosseumPendingCredit != "" && reflect.DeepEqual(from, to)
					default:
						return from.ColosseumPendingCredit != "" && to.ColosseumPendingCredit == "" && !to.ColosseumElixirCredit
					}
				})
				entered := h.playColosseumA(outcome, restart)
				h.requireFault()
				after := h.ledger()
				// Known owner decision: a crash after the combat opened and
				// before the final receipt returns the entry.
				returned := int64(0)
				if step == "finalization" && outcome == warUnknownLost && restart {
					returned = entered
				}
				if after.entries() != before.entries()-entered+returned || after["pending credit"] != 0 || after["gold"] != before["gold"] {
					t.Fatalf("%d player(s) entered: entries %d -> %d, pending %d, gold %d -> %d", entered,
						before.entries(), after.entries(), after["pending credit"], before["gold"], after["gold"])
				}
				if outcome == warCommit && !disconnect && entered != 2 {
					t.Fatalf("%d players entered a run without faults", entered)
				}
				// Each kept entry opens exactly one combat on the next day.
				h.clock.Advance(time.Date(2026, 10, 22, 20, 4, 55, 0, time.UTC).Sub(h.clock.Now()))
				next := h.playColosseumA(warCommit, false)
				last := h.ledger()
				if next != after.entries() || last.entries() != 0 || last["gold"] != before["gold"] {
					t.Fatalf("day two: %d entered with %d entries, %d left", next, after.entries(), last.entries())
				}
			})
	}
}

// A wave monster pays its loot once. A full bag sends it to the ground.
func TestWarRehearsalColosseumWaveReward(t *testing.T) {
	for _, full := range []bool{false, true} {
		warFaultCases(t, []string{fmt.Sprintf("full bag %v", full)}, func(t *testing.T, _ string, outcome warOutcome, disconnect bool) {
			h := newColosseumRehearsal(t, time.Date(2026, 10, 21, 18, 4, 55, 0, time.UTC))
			p := h.player(0)
			for i := range p.Char.Inv {
				if full && p.Char.Inv[i].Index == 0 {
					p.Char.Inv[i] = model.Item{Index: 401}
				}
			}
			h.until("18:06:05")
			p = h.login(0, 2630, 1726)
			var m *Mob
			for _, mob := range h.w.mobs {
				if mob != nil && mob.GenerIndex >= colosseumIndexBase {
					m = mob
					break
				}
			}
			if m == nil {
				t.Fatal("the first wave has no monster")
			}
			def := *m.Def
			def.Tipo, def.Carry = model.TipoMonstro, []model.Item{{Index: colosseumLoot}}
			m.Def, h.w.rng = &def, fixedRNG{} // the slot always drops
			loot := func() (total uint64) {
				state := h.stored()
				total = uint64(warLedgerOf(t, state)[fmt.Sprintf("item/%d", colosseumLoot)])
				for _, ground := range h.w.groundItems {
					if ground.Item.Index == colosseumLoot {
						total += uint64(itemStackAmount(ground.Item))
					}
				}
				return total
			}
			during := func() {}
			if disconnect {
				during = func() { h.disconnect(0) }
			}
			h.inject(outcome, during, func(_, b *warState) bool { return true })
			kill := func() {
				for range 3 {
					if !m.Dead {
						m.HP = 0
					}
					h.w.killMobState(p, m, 100, 100)
				}
				h.settle()
			}
			kill()
			h.requireFault()
			want := uint64(1)
			switch outcome {
			case warReject:
				if loot() != 0 || m.Dead {
					t.Fatalf("the rejected kill paid %d or kept the monster dead", loot())
				}
				p = h.login(0, 2630, 1726)
				kill()
			case warUnknownKept:
				if full {
					want = 0 // the ground item was never published
				}
			case warUnknownLost:
				want = 0
			}
			if got := loot(); got != want {
				t.Fatalf("the monster paid %d, want %d", got, want)
			}
			// A kill also holds the monster, so an unknown write waits for a restart.
			h.recoverAccounts(outcome, true)
			h.login(0, 2630, 1726)
			h.until("18:18:00")
			if got := loot(); got != want {
				t.Fatalf("the loot after the event is %d, want %d", got, want)
			}
		})
	}
}
