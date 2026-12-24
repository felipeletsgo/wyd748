package game

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// economyRoomHold is the state of a room when a write reserved it. No other
// action can change the room until that write ends. The server compares the
// room only after the COMMIT and then isolates the account, so this check
// reports the action that made the change.
type economyRoomHold struct {
	write   uint64
	live    *ItemInstance
	image   *ItemInstance
	players []uint16
	pending map[string]struct{}
	leader  string
}

func (e *economySimulation) holdRoom(id string, write uint64) economyRoomHold {
	hold := economyRoomHold{write: write, live: e.w.itemInstances[id], image: cloneCriticalItemInstance(e.w.itemInstances[id]),
		pending: maps.Clone(e.w.pendingInstanceMembers[id]), leader: e.w.pendingInstanceLeaders[id]}
	for player, room := range e.w.playerInstance {
		if room == id {
			hold.players = append(hold.players, player)
		}
	}
	slices.Sort(hold.players)
	return hold
}

func (e *economySimulation) checkReservedRooms() error {
	q, reserved := e.w.criticalWrites.queue, map[string]uint64{}
	for id := range e.w.itemInstances {
		if write := q.instanceKeys[instanceRowKey(store.InstanceParticipant{Channel: e.w.instanceRowChannel(), RuntimeID: id})]; write != 0 {
			reserved[id] = write
		}
	}
	for id, old := range e.holds {
		write, held := reserved[id]
		if pending := q.pending[old.write]; !held && pending != nil {
			// A character logout with an unknown outcome releases its rooms, but
			// it must not change them. The member stays until the outcome is known.
			if !pending.quarantined || !pending.leavesRooms {
				return fmt.Errorf("the reserved room %s was removed", id)
			}
			if now := e.holdRoom(id, old.write); !reflect.DeepEqual(now, old) {
				return fmt.Errorf("the released room %s changed: %s", id, old.difference(now))
			}
			e.settled["released room"]++
		}
		if held && write == old.write {
			if now := e.holdRoom(id, write); !reflect.DeepEqual(now, old) {
				return fmt.Errorf("the reserved room %s changed: %s", id, old.difference(now))
			}
		}
		if !held || write != old.write {
			delete(e.holds, id)
		}
	}
	for id, write := range reserved {
		if _, known := e.holds[id]; !known {
			e.holds[id] = e.holdRoom(id, write)
			e.settled["reserved room"]++
		}
	}
	return nil
}

func (old economyRoomHold) difference(now economyRoomHold) string {
	var changes []string
	if old.live != now.live {
		changes = append(changes, "identity")
	}
	a, b := reflect.ValueOf(*old.image), reflect.ValueOf(*now.image)
	for i := range a.NumField() {
		if x, y := fmt.Sprintf("%+v", a.Field(i)), fmt.Sprintf("%+v", b.Field(i)); x != y && a.Type().Field(i).Name != "Config" { // it holds pointers
			changes = append(changes, fmt.Sprintf("%s %s -> %s", a.Type().Field(i).Name, x, y))
		}
	}
	return strings.Join(append(changes, fmt.Sprintf("players %v -> %v, pending %v -> %v, leader %q -> %q",
		old.players, now.players, old.pending, now.pending, old.leader, now.leader)), "; ")
}

// selectCharacter returns the player to the character selection from a room.
func (e *economySimulation) selectCharacter(i int) bool {
	if e.w.playerRuntimeInstanceID(e.players[i].ID) == "" {
		return false
	}
	e.send(i, "selection", e.packet(wire.OpCharacterLogout, e.players[i], 12))
	if !e.online(i) || e.w.criticalPlayerReserved(e.players[i]) {
		e.settled["selection"]++
	}
	return true
}
