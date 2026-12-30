package game

import (
	"testing"

	"wydgo/internal/model"
)

const (
	noatumRehearsalTower = 1 // the actor on the seal tile
	noatumRehearsalGate  = 4 // the actor that holds the first gate
)

// Beta owns the castle of channel 1. Alpha owns one city there, so its leader
// can take the seal. Channel 2 has the opposite owners.
func setupNoatumRehearsal(w *World) {
	w.npcRoles.NoatumTowers = []warNPCSpawn{
		{"ConfiguredTower", 1051, 1690}, {"ConfiguredTower", 1046, 1690},
		{"ConfiguredTower", 1124, 1708}, {"ConfiguredTower", 1106, 1718},
	}
	w.npcRoles.NoatumGate = "ConfiguredBreach"
	w.npcs = append(w.npcs,
		model.NPCDef{Name: "ConfiguredTower", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 300}},
		model.NPCDef{Name: "ConfiguredBreach", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 150}})
	w.guilds.Wars.Castle.Owner = 2
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	other := model.GuildWarState{Castle: model.CastleWarState{Owner: 1}}
	other.Cities.Territories[0].Owner = 2
	w.guilds.ChannelWars = map[byte]model.GuildWarState{1: w.guilds.Wars, 2: other}
	if w.groundItems == nil {
		w.groundItems = make(map[uint16]*GroundItem)
	}
	for i, pos := range noatumGates {
		index := uint16(773)
		if i == 3 {
			index = 800
		}
		w.registerGroundItem(&GroundItem{ID: uint16(15042 + i), Permanent: true, State: gateOpen,
			Item: model.Item{Index: index}, X: pos[0], Y: pos[1]})
		settleWrites(w)
	}
}

func (h *warRehearsal) recoverNoatum() {
	h.t.Helper()
	if h.contained() {
		h.restart()
		h.tick()
	}
}

// breachNoatum defeats one actor. The stored breach must survive a restart.
func (h *warRehearsal) breachNoatum(attacker, actor int) {
	h.t.Helper()
	bit := uint8(1 << actor)
	for attempt := 0; attempt < 4; attempt++ {
		h.recoverNoatum()
		if h.w.guilds.Wars.Castle.Breaches&bit != 0 {
			if h.w.noatumActors[actor] != nil {
				h.t.Fatalf("defeated actor %d is alive", actor)
			}
			return
		}
		m := h.w.noatumActors[actor]
		if m == nil {
			h.t.Fatalf("actor %d is absent during the assault", actor)
		}
		p := h.login(attacker, 1047, 1691)
		for range 3 {
			h.w.defeatNoatumActor(p, m, 1)
		}
		h.settle()
	}
	h.t.Fatalf("actor %d cannot be defeated", actor)
}

func TestWarRehearsalNoatumCapture(t *testing.T) {
	steps := []string{"preparing", "assault", "tower", "gate", "seal", "capture"}
	warFaultCases(t, steps, func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
		h := newScheduledRehearsal(t, "2026-09-20 20:59", setupNoatumRehearsal)
		before := h.ledger()
		during := func() {}
		if disconnect {
			during = func() { h.disconnect(0); h.disconnect(1) }
		}
		h.inject(outcome, during, func(a, b *warState) bool {
			from, to := a.guilds.Wars.Castle, b.guilds.Wars.Castle
			switch step {
			case "tower":
				return from.Breaches&(1<<noatumRehearsalTower) == 0 && to.Breaches&(1<<noatumRehearsalTower) != 0
			case "gate":
				return from.Breaches&(1<<noatumRehearsalGate) == 0 && to.Breaches&(1<<noatumRehearsalGate) != 0
			case "capture":
				return !from.Captured && to.Captured
			default:
				return from.Phase != to.Phase && string(to.Phase) == step
			}
		})
		h.until("21:00:02")
		h.recoverNoatum()
		h.until("21:06:02")
		h.recoverNoatum()
		h.breachNoatum(0, noatumRehearsalTower)
		h.breachNoatum(0, noatumRehearsalGate)
		if h.w.noatumGateAt(noatumGates[0]).State != gateOpen || h.w.noatumGateAt(noatumGates[1]).State != gateClosed {
			t.Fatal("the breach did not open only its gate")
		}
		h.restart() // the battle continues in a new process
		h.tick()
		h.until("21:15:02")
		h.recoverNoatum()
		if h.w.noatumActors[noatumRehearsalTower] != nil || h.w.noatumActors[noatumRehearsalGate] != nil ||
			h.w.noatumGateAt(noatumGates[0]).State != gateOpen {
			t.Fatal("a defeated actor returned after the restart")
		}
		h.requireChange(before, "")
		h.login(0, 1046, 1690)
		h.until("21:20:00")
		if h.contained() || h.w.guilds.Wars.Castle.Phase != model.CastleFinished {
			h.recoverNoatum()
			h.login(0, 1046, 1690)
			h.until("21:25:00")
		}
		h.requireFault()
		const want = "fame/1+650 fame/2-650 owner/1/Noatum-1"
		h.requireChange(before, want)
		if s := h.w.guilds.Wars.Castle; s.Victories != 1 || !s.Captured {
			t.Fatalf("the conquest is not stored once: %+v", s)
		}
		// Neither the loser nor a new process can open the round again.
		h.restart()
		h.login(0, 1046, 1690)
		h.until("22:00:00")
		h.requireChange(before, want)
		if h.w.guilds.Wars.Castle.Victories != 1 {
			t.Fatal("the finished round counted another victory")
		}
	})
}

// Without a capture the owner stays and counts one victory.
func TestWarRehearsalNoatumDefended(t *testing.T) {
	warFaultCases(t, []string{"closing", "finished"}, func(t *testing.T, step string, outcome warOutcome, disconnect bool) {
		h := newScheduledRehearsal(t, "2026-09-20 20:59", setupNoatumRehearsal)
		before := h.ledger()
		during := func() {}
		if disconnect {
			during = func() { h.disconnect(0); h.disconnect(1) }
		}
		h.inject(outcome, during, func(a, b *warState) bool {
			return a.guilds.Wars.Castle.Phase != b.guilds.Wars.Castle.Phase && string(b.guilds.Wars.Castle.Phase) == step
		})
		h.until("21:50:02")
		h.recoverNoatum()
		// Beta cannot take its own seal.
		h.login(1, 1046, 1690)
		h.until("21:55:02")
		h.recoverNoatum()
		h.until("21:57:00")
		h.requireFault()
		h.requireChange(before, "")
		if s := h.w.guilds.Wars.Castle; s.Phase != model.CastleFinished || s.Captured || s.Victories != 1 {
			t.Fatalf("the defended round is not stored once: %+v", s)
		}
	})
}

// Each Sunday opens the castle of one channel. A war on one channel does not
// change the owner of the other channel.
func TestWarRehearsalNoatumChannelAlternation(t *testing.T) {
	h := newScheduledRehearsal(t, "2026-09-20 20:59", setupNoatumRehearsal)
	before := h.ledger()
	play := func(leader int) {
		h.until("21:15:02")
		h.login(leader, 1046, 1690)
		h.until("21:20:00")
	}
	h.w.channel = 2
	h.restart()
	play(1)
	if h.w.guilds.Wars.Castle.Day != "" {
		t.Fatal("channel 2 opened the round of channel 1")
	}
	h.requireChange(before, "")

	h = newScheduledRehearsal(t, "2026-09-20 20:59", setupNoatumRehearsal)
	play(0)
	h.requireChange(before, "fame/1+650 fame/2-650 owner/1/Noatum-1")

	h.jump("2026-09-27 20:59:00")
	play(1)
	if h.w.guilds.Wars.Castle.Day != "2026-09-20" {
		t.Fatal("channel 1 opened two weeks in succession")
	}
	h.w.channel = 2
	h.restart()
	h.clock.Advance(-h.clock.Now().Sub(h.w.guilds.ChannelWars[1].Castle.StartsAt.AddDate(0, 0, 7)))
	play(1)
	// The weekly reset removed all fame before the round of channel 2.
	h.requireChange(before, "fame/1-2000 fame/2-1350 owner/1/Noatum-1 owner/2/Noatum+1")
	h.w.channel = 1
	h.restart()
	h.until("22:00:00")
	h.requireChange(before, "fame/1-2000 fame/2-1350 owner/1/Noatum-1 owner/2/Noatum+1")
}
