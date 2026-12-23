package game

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// economyRecovery keeps what one lost COMMIT acknowledgement can explain. The
// packet waits with it: a committed outcome must give its result exactly once.
type economyRecovery struct {
	intents []economyIntent
	held    economyHoldingState // offers before the lost acknowledgement
	players []int
}

func economyXID(serial int, committed bool) string {
	if committed {
		return fmt.Sprintf("%d committed", serial)
	}
	return fmt.Sprintf("%d aborted", serial)
}

// errEconomyContained ends a run whose next step is a restart.
var errEconomyContained = errors.New("an instance write has no known outcome")

// noteQuarantines keeps the packets that can explain each new quarantine.
func (e *economySimulation) noteQuarantines() {
	for id := range e.w.criticalQuarantineXID {
		if e.recoveries[id] != nil {
			continue
		}
		recovery := &economyRecovery{intents: slices.Clone(e.intents), held: e.previous}
		for _, key := range e.w.criticalWrites.queue.pending[id].keys {
			for i, name := range e.names {
				if accountSessionKey(name) == key {
					recovery.players = append(recovery.players, i)
				}
			}
		}
		sort.Ints(recovery.players)
		e.recoveries[id] = recovery
	}
}

// recover does what the periodic check does after PostgreSQL gives the final
// status: it releases the accounts, and their owners log in again. A write with
// a shared object stays contained until a restart.
func (e *economySimulation) recover(i int) error {
	id := e.w.criticalWrites.queue.failedAccounts[accountSessionKey(e.names[i])]
	recovery, xid := e.recoveries[id], e.w.criticalQuarantineXID[id]
	if recovery == nil || xid == "" {
		return nil
	}
	if err := e.settle(); err != nil {
		return err
	}
	if e.roomsContained() {
		return nil // a contained room also holds the disconnects
	}
	_, status, _ := strings.Cut(xid, " ")
	if !e.w.releaseVerifiedQuarantine(id, status) {
		return nil
	}
	for _, member := range recovery.players {
		if p := e.players[member]; e.w.players[p.Session] == p {
			p.Session.Close()
			e.w.handle(command{s: p.Session})
		}
	}
	e.w.resumeCriticalDisconnects(8)
	if err := e.settle(); err != nil {
		return err
	}
	for _, member := range recovery.players {
		if e.quarantined(member) {
			return nil // another quarantine still holds this account
		}
		if p := e.players[member]; e.w.players[p.Session] == p {
			if e.roomsContained() {
				return errEconomyContained // the disconnect itself lost its answer
			}
			return fmt.Errorf("%s stayed attached after its recovery", e.names[member])
		}
	}
	for _, member := range recovery.players {
		e.enter(member)
	}
	e.recovered[status]++
	if err := e.quizClaims(); err != nil {
		return fmt.Errorf("recovery of %s: %w", e.names[i], err)
	}
	if status == "aborted" {
		// The account returned to its last stored state.
		now := e.liveCount()
		e.book(now.since(e.live))
		e.live, e.held = now, e.holdings()
		return nil
	}
	current := e.intents
	e.intents = recovery.intents
	e.held.trades, e.held.shops = recovery.held.trades, recovery.held.shops
	e.observe("a recovered write")
	e.intents = current
	return nil
}
