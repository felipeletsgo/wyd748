package game

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The arcane Nightmare room is shared. One ticket admits one party, and each
// Celestial pays one entry, also in a room that another party opened.
const (
	economyNightmareParty = uint16(3326)
	economyNightmareSolo  = uint16(3392)
)

type economyNightmare struct {
	room    string
	known   map[string]economyNightmareState
	entered int // paid entries of Celestials
	later   int // paid entries in a room that was already open
	free    int // entries of other evolutions, which pay the ticket only
	closed  int
	victims map[*Mob]*ItemInstance // deaths that wait for their write
	killed  int
}

type economyNightmareState struct {
	player  *Player
	member  bool
	entries uint32
	asked   bool     // a ticket of this player, or of its party, can still have a result
	leader  bool     // the player sent the ticket
	group   []string // the characters that this ticket can admit
	credit  bool     // a used ticket can admit this player, and no admission was seen
	sure    bool     // no later packet of the player can remove the ticket
	debt    bool     // a member paid before this check saw the ticket of the leader
}

func economyCelestial(i int) bool { return i%3 == 1 }

func (e *economySimulation) prepareNightmare(i int, char *model.Char) {
	if !economyCelestial(i) {
		return
	}
	char.Evolution, char.Score.Level = "celestial", 150
	char.CelestialLevel40Unlocked, char.CelestialLevel90Unlocked = true, true // or the rooms pay no experience
	char.NightmareTickets = []uint32{1000, 1000, 5}[i/3]                      // the last player uses them all
}

func (e *economySimulation) addNightmare() {
	rule := scheduledNightmareTestRule("arcane", 0)
	room := rule.Instance
	room.ID, room.SharedGroup, room.MaxPlayers = "economy-nightmare", "economy-nightmare", 13
	room.X, room.Y, room.SpawnX, room.SpawnY = 1205, 173, 1205, 173
	room.ExitX, room.ExitY = economyBaseX, economyBaseY
	guard := &model.NPCDef{Name: "EconomyNightmare", Tipo: model.TipoMonstro, Gold: 500,
		Score: &model.Score{Version: model.ScoreVersion, Level: 10, MaxHP: 100, CurHP: 100}}
	guard.Equip.Rosto.Index = economyMysticMonster
	e.w.npcDefsByName[generName(guard.Name)] = guard
	room.Spawns = []model.VolatileInstanceSpawn{{NPC: guard.Name, Count: 1}}
	room.Schedule = nil
	for minute := 0; minute < 60; minute += 5 {
		room.Schedule = append(room.Schedule, model.VolatileInstanceWindow{StartMinute: minute, DurationSeconds: 240})
	}
	e.w.volatiles.Items[economyNightmareParty] = rule
	rule.PartyMode = "solo"
	e.w.volatiles.Items[economyNightmareSolo] = rule
	e.nightmare = economyNightmare{room: instanceRuntimeKey(room), known: map[string]economyNightmareState{},
		victims: map[*Mob]*ItemInstance{}}
}

// enterNightmare uses a ticket, alone or as the leader of a party.
func (e *economySimulation) enterNightmare(i, j int) {
	x := &e.nightmare
	if inst := e.w.itemInstances[x.room]; inst != nil && !e.w.criticalInstanceRuntimeReserved(x.room) {
		if e.rng.Intn(6) == 0 {
			inst.HardDeadline = e.clock.Now() // the room reaches its end
			x.closed++
			e.tickInstances()
			return
		}
		for k, p := range e.players {
			if e.online(k) && slices.Contains(inst.MemberIDs, p.ID) {
				e.fightNightmare(k, inst)
				return
			}
		}
	}
	ticket := economyNightmareSolo
	if i != j && e.online(j) && e.rng.Intn(2) == 0 {
		ticket = economyNightmareParty
	}
	slots, ready := e.need(i, model.Item{Index: ticket})
	if !ready || !e.online(i) {
		return
	}
	asked := []int{i}
	if ticket == economyNightmareParty {
		e.leaveParty(i)
		e.leaveParty(j)
		p, q := e.players[i], e.players[j]
		if !e.online(i) || !e.online(j) || p.Party != nil || q.Party != nil || e.w.criticalPlayerReserved(p) || e.w.criticalPlayerReserved(q) {
			return
		}
		p.Party = &Party{Members: []*Player{p, q}}
		q.Party = p.Party
		asked = append(asked, j)
	}
	e.askNightmare(asked)
	b := e.packet(wire.OpUseItem, e.players[i], 36)
	b[12], b[16] = placeInv, byte(slots[0])
	e.twice(i, "nightmare", b)
	e.leaveParty(asked[len(asked)-1]) // the server refuses it while the entry commits
	if e.rng.Intn(6) == 0 {
		e.disconnect(asked[e.rng.Intn(len(asked))]) // a member leaves while the entry commits
	}
}

// askNightmare records a ticket of the first player for all these players.
func (e *economySimulation) askNightmare(asked []int) {
	x, i := &e.nightmare, asked[0]
	// The ticket waits for an earlier write of the player. That write can be a
	// sale of the ticket, so the entry is possible but not sure.
	waiting := e.w.criticalPlayerReserved(e.players[i])
	for _, k := range asked {
		uid := e.players[k].Char.UID
		state := x.known[uid]
		if !state.asked || !e.w.criticalPlayerReserved(e.players[k]) {
			state = economyNightmareState{player: state.player, member: state.member, entries: state.entries}
		} // else an earlier ticket of this player can still have a result
		state.asked, state.leader = true, state.leader || k == i
		state.sure = k == i && !waiting
		for _, member := range asked {
			state.group = append(state.group, e.players[member].Char.UID)
		}
		x.known[uid] = state
	}
}

// fightNightmare kills the monster of the room. These monsters pay experience
// only. The monster carries loot, so a payment is an unexplained change.
func (e *economySimulation) fightNightmare(i int, inst *ItemInstance) {
	x := &e.nightmare
	e.w.npcDefByName("EconomyNightmare").Carry = e.loot
	if nightmareWaiting(inst) {
		inst.ScheduleEnd = e.clock.Now() // the admission ends and the combat starts
		e.tickInstances()
	}
	for id := range maps.Clone(inst.MobIDs) {
		m := e.w.mobsByID[id]
		if m == nil || m.pendingDefeat || m.Dead {
			continue
		}
		m.HP = 0
		e.w.killMobState(e.players[i], m, 100, 100)
		e.w.killMobState(e.players[i], m, 100, 100)
		if m.pendingDefeat {
			x.victims[m] = inst
		}
		for k, p := range e.players {
			if !e.online(k) || !slices.Contains(inst.MemberIDs, p.ID) || e.rng.Intn(2) == 0 {
				continue
			}
			if e.rng.Intn(3) == 0 {
				e.disconnect(k)
			} else {
				e.selectCharacter(k) // a member leaves while the death commits
			}
		}
	}
	e.observe("a Nightmare kill")
}

// askReplayedTicket records an old packet that uses the ticket now in its slot.
// While an earlier write is open, the slot can still receive a ticket.
func (e *economySimulation) askReplayedTicket(i int, pkt []byte) {
	if !e.cfg.instances || !e.online(i) || len(pkt) != 36 || binary.LittleEndian.Uint16(pkt[4:]) != wire.OpUseItem ||
		pkt[12] != placeInv || int(pkt[16]) >= len(e.players[i].Char.Inv) {
		return
	}
	p := e.players[i]
	ticket := p.Char.Inv[pkt[16]].Index
	if ticket != economyNightmareParty && ticket != economyNightmareSolo && !e.w.criticalPlayerReserved(p) {
		return
	}
	asked := []int{i}
	if p.Party != nil && ticket != economyNightmareSolo {
		for k := range e.players {
			if k != i && e.online(k) && slices.Contains(p.Party.Members, e.players[k]) {
				asked = append(asked, k)
			}
		}
	}
	e.askNightmare(asked)
}

// otherAction forgets the certainty: a waiting packet can delete, sell or drop
// the ticket after the server refuses the entry.
func (x *economyNightmare) otherAction(p *Player, action string) {
	if state, seen := x.known[p.Char.UID]; seen && action != "nightmare" && action != "nightmare repeat" && action != "leave party" {
		state.sure = false
		x.known[p.Char.UID] = state
	}
}

func (e *economySimulation) leaveParty(i int) {
	if e.online(i) && e.players[i].Party != nil {
		e.send(i, "leave party", e.packet(wire.OpPartyRemove, e.players[i], 16))
	}
}

// indebt records a payment of a member whose leader has not returned yet.
func (x *economyNightmare) indebt(member string) bool {
	for uid, leader := range x.known {
		if uid != member && leader.asked && leader.leader && slices.Contains(leader.group, member) {
			leader.debt = true
			x.known[uid] = leader
			return true
		}
	}
	return false
}

// checkNightmare explains each change of the entry counter. An admission must
// also consume exactly one ticket.
func (e *economySimulation) checkNightmare(now economyCount) error {
	x := &e.nightmare
	tickets := func(count map[uint16]int64) int64 { return count[economyNightmareParty] + count[economyNightmareSolo] }
	used := tickets(e.live.items) - tickets(now.items)
	inst := e.w.itemInstances[x.room]
	joined, present := 0, 0
	if inst != nil {
		if len(inst.MobIDs) > 1 {
			return fmt.Errorf("one Nightmare death made %d monsters", len(inst.MobIDs))
		}
		present = len(inst.MemberIDs)
	}
	// A ticket used for a closed session admits nobody that this check can see.
	// Its players can pay one entry each when they return.
	for k := range e.players {
		if tickets(e.live.owned[k])-tickets(now.owned[k]) != 1 || used != 1 {
			continue
		}
		// After an unknown result, the ticket is gone only at the next sign-in.
		leader := x.known[e.players[k].Account.Chars[0].UID]
		if !leader.asked || !leader.leader {
			continue
		}
		for _, uid := range leader.group {
			member := x.known[uid]
			member.credit, member.debt = true, false
			x.known[uid] = member
		}
	}
	for m, room := range x.victims {
		if room != inst {
			delete(x.victims, m) // the room closed first
		} else if _, tracked := inst.MobIDs[m.ID]; !tracked {
			delete(x.victims, m)
			x.killed++
			// A room at its deadline makes no replacement.
			if len(inst.MobIDs) != 1 && e.clock.Now().Before(inst.HardDeadline) {
				return fmt.Errorf("a Nightmare death left %d monsters: remaining=%d state=%q clock=%v combat end=%v deadline=%v", len(inst.MobIDs),
					inst.Remaining, inst.State, e.clock.Now(), inst.CombatDeadline, inst.HardDeadline)
			}
		} else if !m.pendingDefeat && !m.Dead {
			delete(x.victims, m) // its write was refused and the monster lives
		} else if !m.pendingDefeat && !e.w.criticalInstanceRuntimeReserved(x.room) {
			return fmt.Errorf("the room lost the death of monster %d", m.ID)
		}
	}
	var admitted []bool // whether each new member is a Celestial
	for k, p := range e.players {
		if !e.online(k) || p.PersistencePoisoned {
			continue
		}
		uid := p.Char.UID
		old, seen := x.known[uid]
		state := old
		state.player, state.entries = p, p.Char.NightmareTickets
		state.member = inst != nil && slices.Contains(inst.MemberIDs, p.ID)
		if !e.w.criticalPlayerReserved(p) {
			if state.debt {
				return fmt.Errorf("a member paid a Nightmare entry for an unused ticket of %s", e.names[k])
			}
			state.asked, state.leader = false, false
		}
		x.known[uid] = state
		if !seen || old.player == nil {
			continue
		}
		paid := int64(old.entries) - int64(state.entries)
		switch {
		case state.member && !(old.member && old.player == p):
			joined++
			want := int64(0)
			if isCelestial(p.Char) {
				want = 1
			}
			if paid != want {
				return fmt.Errorf("%s entered the Nightmare and paid %d entries instead of %d", e.names[k], paid, want)
			}
			admitted = append(admitted, want == 1)
			state.credit = false
			x.known[uid] = state
		case paid == 0:
			own := tickets(e.live.owned[k]) - tickets(now.owned[k])
			if old.player == p && old.asked && old.sure && !state.asked && own == 1 && used == 1 {
				return fmt.Errorf("%s used a Nightmare ticket and did not enter", e.names[k])
			}
		case paid == 1 && old.player != p && old.credit:
			// The entry was stored after the session closed.
			state.credit = false
			x.known[uid] = state
		case paid == 1 && old.player != p && old.asked && x.indebt(uid):
		default:
			return fmt.Errorf("the Nightmare entries of %s changed from %d to %d without an admission", e.names[k], old.entries, state.entries)
		}
	}
	if joined != 0 && used != 1 {
		return fmt.Errorf("%d player(s) entered the Nightmare for %d ticket(s)", joined, used)
	}
	for _, celestial := range admitted {
		switch {
		case !celestial:
			x.free++
		case present > joined:
			x.later++
			x.entered++
		default:
			x.entered++
		}
	}
	e.settled["nightmare entry"], e.settled["nightmare join"] = x.entered, x.later
	e.settled["nightmare kill"] = x.killed
	e.settled["nightmare ticket"] = x.free + x.entered
	return nil
}

// The player leaves while the ticket commits. The next sign-in shows the paid
// entry, also when the ticket waited for an earlier write of the player.
func TestEconomyNightmareTicketOfClosedSession(t *testing.T) {
	quietEconomyLog(t)
	const i = 4 // a Celestial
	for _, mode := range []struct{ waiting, replay bool }{{}, {waiting: true}, {replay: true}, {true, true}} {
		waiting := mode.waiting
		e := newEconomySimulation(t, economyConfig{seed: 1, steps: 1, instances: true})
		if err := e.run(); err != nil {
			t.Fatal(err)
		}
		e.need(i, model.Item{Index: economyNightmareSolo})
		if err := e.settle(); err != nil {
			t.Fatal(err)
		}
		slots, ready := e.need(i, model.Item{Index: economyNightmareSolo})
		if !ready {
			t.Fatal("the player has no ticket")
		}
		if waiting {
			deposit := e.packet(wire.OpDeposit, e.players[i], 16)
			deposit[12] = 100
			e.send(i, "cargo gold", deposit)
		}
		if e.w.criticalPlayerReserved(e.players[i]) != waiting {
			t.Fatalf("waiting=%t: wrong reservation", waiting)
		}
		entries, tickets := e.players[i].Char.NightmareTickets, e.liveCount().owned[i][economyNightmareSolo]
		use := e.packet(wire.OpUseItem, e.players[i], 36)
		use[12], use[16] = placeInv, byte(slots[0])
		if mode.replay { // an old packet of the slot uses the new ticket
			e.resend(i, use)
		} else {
			e.askNightmare([]int{i})
			e.send(i, "nightmare", use)
		}
		if waiting {
			if err := e.deliver(1); err != nil { // the deposit ends and the ticket starts
				t.Fatal(err)
			}
		}
		e.disconnect(i)
		if err := e.settle(); err != nil {
			t.Fatal(err)
		}
		e.enter(i)
		e.observe("relogin")
		paid, used := entries-e.players[i].Char.NightmareTickets, tickets-e.live.owned[i][economyNightmareSolo]
		if e.fault != nil || paid != 1 || used != 1 {
			t.Fatalf("%+v: paid %d entries and used %d tickets: %v", mode, paid, used, e.fault)
		}
	}
}
