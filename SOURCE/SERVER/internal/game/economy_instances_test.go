package game

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// The instance profile clears a Water room, completes an Uxmal room and pays
// Rune Track claims while the same accounts trade, disconnect and lose acknowledgements.
// Big Cube and Hell Gate rooms pay experience at the same time, and parties
// enter a shared Nightmare room.
const (
	economyScroll     = uint16(3173)
	economyNextScroll = uint16(3174)
	economyRune       = uint16(5112)
	economyRuneGold   = uint32(3_000_000)
	economyRoomRune   = uint16(5113)
	economyRoomTicket = uint16(5134)
)

func TestEconomyInstancesSimulation(t *testing.T) {
	runEconomySeeds(t, economyConfig{instances: true}, 4)
}

func (s *economyStore) SaveCriticalInstanceRows(_ *model.InstanceStateSnapshot, _ []store.InstanceParticipant,
	accounts ...*model.Account) error {
	return s.commit(accounts...)
}

func (e *economySimulation) addInstances() {
	rule := instanceTestRule()
	room := rule.Instance
	room.X, room.Y, room.SpawnX, room.SpawnY = 1249, 3684, 1249, 3684 // Mystic Water Room 1
	room.ExitX, room.ExitY = economyBaseX, economyBaseY
	e.w.volatiles.Items = maps.Clone(e.w.volatiles.Items)
	e.w.volatiles.Items[economyScroll] = rule
	room.Spawns = []model.VolatileInstanceSpawn{{NPC: "WTM_DarkElf", Count: 1}}
	e.rooms = map[*Mob]bool{}
	e.holds = map[string]economyRoomHold{}
	uxmal := uxmalTestConfig()
	uxmal.ExitX, uxmal.ExitY = economyBaseX, economyBaseY
	uxmal.Uxmal.Runes[0] = []uint16{economyRoomRune}
	e.w.uxmal = &uxmal
	e.addExperienceRooms()
	e.addNightmare()
}

// tickInstances runs the parts of the World tick that pay and close rooms.
func (e *economySimulation) tickInstances() {
	now := e.clock.Now()
	e.expectRoomPay(now)
	if !e.w.criticalInstanceWholeReserved() {
		e.w.tickItemInstances(now)
		if err := e.w.deliverDeferredHellGateExperience(now); err != nil &&
			!errors.Is(err, errCriticalPersistenceBusy) && !errors.Is(err, errCriticalPersistenceFull) && e.fault == nil {
			e.fault = fmt.Errorf("deferred Hell Gate reward: %w", err)
		}
	}
	e.w.deliverRuneTrackRewards(now)
	e.observe("the instance tick")
}

func (e *economySimulation) visit(i, j int) string {
	p := e.players[i]
	if e.rng.Intn(3) == 0 {
		e.runeRoom(i, j)
		return "rune room"
	}
	switch e.rng.Intn(8) {
	case 0:
		e.openCube(i, j, e.rng.Intn(economyPlayers))
		return "cube"
	case 1:
		e.openHell(i, j, e.rng.Intn(economyPlayers))
		return "hell gate"
	case 2, 3:
		e.enterNightmare(i, j)
		return "nightmare"
	case 4:
		if e.selectCharacter(i) {
			return "selection"
		}
	}
	if e.rng.Intn(3) == 0 {
		e.claimRunes(i)
		return "runes"
	}
	for _, id := range slices.Sorted(maps.Keys(e.w.itemInstances)) {
		inst := e.w.itemInstances[id]
		if inst.LeaderID == p.ID && inst.ExitAt.IsZero() && inst != e.exp.cube && inst != e.exp.hell && inst.RuntimeID != e.nightmare.room {
			e.clearRoom(i, inst)
			return "clear room"
		}
	}
	if slots, ready := e.need(i, model.Item{Index: economyScroll}); ready {
		b := e.packet(wire.OpUseItem, p, 36)
		b[12], b[16] = placeInv, byte(slots[0])
		e.twice(i, "scroll", b)
	}
	return "scroll"
}

// clearRoom kills the last monster. The room then owes one scroll. A second
// completion before and after the write must not give another one.
func (e *economySimulation) clearRoom(i int, inst *ItemInstance) {
	for id := range inst.MobIDs {
		if m := e.w.mobsByID[id]; m != nil {
			if !e.rooms[m] {
				e.rooms[m] = true
				e.cleared++
				e.intents = append(e.intents, economyIntent{player: -1, action: "room reward", kept: true, match: func(delta economyDelta) bool {
					return delta.equal(economyDelta{items: map[uint16]int64{economyNextScroll: 1}})
				}})
			}
			e.expectLoot("room monster", m.Def.Carry, m)
			m.HP = 0
			e.w.killMobState(e.players[i], m, 100, 100)
			e.w.killMobState(e.players[i], m, 100, 100)
		}
	}
	e.tickInstances()
	if inst.Remaining == 0 {
		e.w.completeItemInstance(inst, e.clock.Now())
	}
	if e.rng.Intn(4) == 0 {
		e.disconnect(i)
	}
	e.observe("a cleared room")
}

// runeRoom completes an Uxmal room of two players. The room pays one rune to
// each member and the next ticket to the leader. An unpaid room stays open and
// pays at the next attempt. A paid room has no other permitted payment.
func (e *economySimulation) runeRoom(i, j int) {
	inst := e.runes
	if inst == nil || e.w.itemInstances[inst.RuntimeID] != inst {
		if e.w.criticalInstanceWholeReserved() {
			return // a real entry also refuses to open a room now
		}
		for _, k := range []int{i, j} {
			if i == j || !e.online(k) || e.w.criticalPlayerReserved(e.players[k]) || e.w.playerRuntimeInstanceID(e.players[k].ID) != "" {
				return
			}
		}
		e.runeRooms++
		inst = &ItemInstance{Config: *e.w.uxmal, RuntimeID: fmt.Sprintf("uxmal:0:%d", e.runeRooms), LeaderID: e.players[i].ID,
			MemberIDs: []uint16{e.players[i].ID, e.players[j].ID}, HardDeadline: e.clock.Now().Add(15 * time.Minute)}
		e.w.itemInstances[inst.RuntimeID] = inst
		e.w.rebuildPlayerInstanceIndex()
		e.runes, e.runesPaid = inst, e.settled["rune room"]
	}
	for range 2 {
		members := int64(len(inst.MemberIDs))
		if !e.w.grantUxmalRewards(inst, e.clock.Now()) || e.settled["rune room"] > e.runesPaid {
			break
		}
		if slices.ContainsFunc(e.intents, func(intent economyIntent) bool { return intent.action == "rune room" }) {
			break // the repetition adds no second debt
		}
		var takers []int
		shares := map[int]map[uint16]int64{}
		for k, p := range e.players {
			if p != nil && slices.Contains(inst.MemberIDs, p.ID) {
				takers = append(takers, k)
				shares[k] = map[uint16]int64{economyRoomRune: 1}
				if p.ID == inst.LeaderID {
					shares[k][economyRoomTicket] = 1
				}
			}
		}
		want := economyDelta{items: map[uint16]int64{economyRoomRune: members, economyRoomTicket: 1}}
		e.intents = append(e.intents, economyIntent{player: -1, action: "rune room", kept: true, takers: takers, shares: shares, match: want.equal,
			over: func() bool { return !e.w.criticalInstanceRuntimeReserved(inst.RuntimeID) }})
	}
	e.observe("a completed rune room")
}

// claimRunes adds what a finished Rune Track run owes to one character. The
// claim waits until the player can receive it.
func (e *economySimulation) claimRunes(i int) {
	p := e.players[i]
	if len(e.w.runeTrackRewards[p.Char.UID]) > 2 {
		return
	}
	if e.w.runeTrackRewards == nil {
		e.w.runeTrackRewards = map[string][]*runeTrackReward{}
	}
	reward := &runeTrackReward{items: [2]model.Item{{Index: economyRune}, {Index: economyNextScroll}}, gold: economyRuneGold}
	e.w.runeTrackRewards[p.Char.UID] = append(e.w.runeTrackRewards[p.Char.UID], reward)
	e.intents = append(e.intents, economyIntent{player: -1, action: "rune reward", kept: true, match: func(delta economyDelta) bool {
		return delta.gold >= 0 && delta.gold <= int64(economyRuneGold) &&
			economyDelta{items: delta.items}.equal(economyDelta{items: map[uint16]int64{economyRune: 1, economyNextScroll: 1}})
	}})
}

// economyInstanceActions gives the required changes in 4000 steps.
var economyInstanceActions = map[string]int{"room reward": 5, "rune reward": 50, "rune room": 5,
	"cube experience": 10, "hell experience": 10, "nightmare ticket": 5, "nightmare kill": 2, "selection": 5, "nightmare entry": 1}

func (e *economySimulation) instanceActivity() error {
	for action, least := range economyInstanceActions {
		if e.settled[action] < max(1, least*e.cfg.steps/4000) {
			return fmt.Errorf("instance %q changed the economy %d time(s), cleared=%d: %v", action, e.settled[action], e.cleared, e.settled)
		}
	}
	return nil
}

// roomsContained reports an instance write without a known outcome. The rooms
// that it holds, and the disconnects of their members, wait for a restart.
func (e *economySimulation) roomsContained() bool {
	for id := range e.w.criticalQuarantine {
		if pending := e.w.criticalWrites.queue.pending[id]; pending != nil && pending.instances {
			return true
		}
	}
	return false
}
