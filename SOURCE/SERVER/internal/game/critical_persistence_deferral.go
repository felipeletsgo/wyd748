package game

import (
	"log"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/wire"
)

type deferredCommand struct {
	command command
	since   time.Time
	blocker persistenceClass
}

const (
	// criticalDeferredCommandLimit bounds one session's backlog behind its own
	// persistence reservation. It equals two seconds of the default inbound
	// packet limit; a longer stall closes the transport instead of growing RAM.
	criticalDeferredCommandLimit = 512
	// criticalDeferredReplayLimit bounds the work one resume pass performs on
	// the actor between other completions, commands and ticks.
	criticalDeferredReplayLimit = 64
)

// deferCriticalCommand retains a validated packet while its player is
// reserved, or while older packets of the same session are still waiting.
// It returns false when the packet may be dispatched immediately.
func (w *World) deferCriticalCommand(cmd command) bool {
	if w.criticalWrites == nil || cmd.s == nil || cmd.pkt == nil {
		return false
	}
	queued := w.criticalDeferred[cmd.s]
	player := w.players[cmd.s]
	if len(queued) == 0 && !w.criticalPlayerReserved(player) {
		return false
	}
	// A player must already be dead to request recovery. An unpublished
	// PvP death must not make an earlier restart or self-resurrection valid.
	if player != nil && player.Char != nil && playerCurHP(player.Char) > 0 {
		switch wire.ParseHeader(cmd.pkt).Type {
		case wire.OpRestart:
			return true
		case wire.OpAttackOne, wire.OpAttackMulti, wire.OpAttackTwo:
			if specialSkillLearned(player.Char, 99) && parseAttackSkill(cmd.pkt).Skill == 99 {
				return true
			}
		}
	}
	if len(queued) >= criticalDeferredCommandLimit {
		log.Printf("[#%d] persistence backlog exceeded %d packets; closing session",
			cmd.s.ID, criticalDeferredCommandLimit)
		w.dropCriticalDeferred(cmd.s)
		cmd.s.CloseWithCause(net.CloseCausePersistence, nil)
		return true
	}
	if w.criticalDeferred == nil {
		w.criticalDeferred = make(map[*net.Session][]deferredCommand)
	}
	w.criticalDeferred[cmd.s] = append(queued, deferredCommand{
		command: cmd, since: time.Now(), blocker: w.retentionBlocker(player),
	})
	w.criticalDeferredCount++
	w.observeDeferredCommands()
	return true
}

func (w *World) dropCriticalDeferred(s *net.Session) {
	queued := w.criticalDeferred[s]
	if queued == nil {
		return
	}
	w.criticalDeferredCount -= len(queued)
	discardedDeferred.Add(int64(len(queued)))
	clear(queued)
	delete(w.criticalDeferred, s)
	w.observeDeferredCommands()
}

// resumeCriticalDeferredCommands replays waiting packets in arrival order for
// players whose reservation has been acknowledged. A replayed packet may start
// a new reservation; the rest of that session's backlog then waits again.
// Closed transports never replay: their packets cannot mutate a retained player.
func (w *World) resumeCriticalDeferredCommands(limit int) {
	if w.criticalDeferredCount == 0 {
		return
	}
	for s, queued := range w.criticalDeferred {
		if w.shuttingDown || s.IsClosed() || w.players[s] == nil {
			w.dropCriticalDeferred(s)
			continue
		}
		for len(queued) > 0 {
			if limit <= 0 {
				return
			}
			if w.criticalPlayerReserved(w.players[s]) {
				break
			}
			retained := queued[0]
			queued[0] = deferredCommand{}
			queued = queued[1:]
			w.criticalDeferredCount--
			if len(queued) == 0 {
				delete(w.criticalDeferred, s)
			} else {
				w.criticalDeferred[s] = queued
			}
			cmd := retained.command
			cmd.replayDeferred = true
			limit--
			replayAt := time.Now()
			metric := &retentionLatency[retentionClass(cmd.pkt)][retained.blocker]
			metric.held.record(replayAt.Sub(retained.since))
			if !cmd.queuedAt.IsZero() {
				metric.arrivalToReplay.record(replayAt.Sub(cmd.queuedAt))
			}
			w.safeHandle(cmd)
			// The handler may close the session or enter maintenance.
			queued = w.criticalDeferred[s]
			if w.shuttingDown || s.IsClosed() {
				w.dropCriticalDeferred(s)
				break
			}
		}
	}
	w.observeDeferredCommands()
}
