package game

import (
	"encoding/binary"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

var nextDeferredSeq atomic.Uint64

type deferredCommand struct {
	command command
	since   time.Time
	blocker persistenceClass
	seq     uint64
	tradeID uint64
}

func isTradeDecisionPacket(pkt []byte) bool {
	if len(pkt) < 12 {
		return false
	}
	return wire.ParseHeader(pkt).Type == wire.OpTradeDecision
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

func (w *World) pendingServiceWrite(p *Player) *criticalPersistencePending {
	if w.criticalWrites == nil || p == nil || p.Account == nil {
		return nil
	}
	q := w.criticalWrites.queue
	pending := q.pending[q.accounts[accountSessionKey(p.Account.Name)]]
	if pending == nil || pending.background {
		return nil
	}
	return pending
}

func (w *World) bindServiceClick(p *Player, id uint16) {
	if pending := w.pendingServiceWrite(p); pending != nil && pending.serviceNPC == 0 {
		pending.serviceNPC = id
	}
}

// deferCriticalCommand retains a validated packet while its player is
// reserved, while an active trade partner is reserved or has queued trade work
// for the same active trade, or while older packets of the same session are
// still waiting. It returns false when the packet may be dispatched immediately.
func (w *World) deferCriticalCommand(cmd command) bool {
	if w.criticalWrites == nil || cmd.s == nil || cmd.pkt == nil {
		return false
	}
	queued := w.criticalDeferred[cmd.s]
	player := w.players[cmd.s]
	var (
		tradeID       uint64
		tradeOpponent *Player
		tradeBlocked  bool
	)
	if isTradeDecisionPacket(cmd.pkt) {
		tradeOpponent, tradeID = w.activeTradePair(player)
		if tradeID != 0 {
			tradeBlocked = w.criticalPlayerReserved(tradeOpponent) ||
				w.hasDeferredTrade(tradeOpponent.Session, tradeID)
		}
	}
	if len(queued) == 0 && !w.criticalPlayerReserved(player) && !tradeBlocked {
		return false
	}
	switch wire.ParseHeader(cmd.pkt).Type {
	case wire.OpUseNPC, wire.OpReqShopList, wire.OpMerchantRequestV1:
		if id, _, ok := parseUseNPCRequest(cmd.pkt); ok && id != 0 {
			if pending := w.pendingServiceWrite(player); pending != nil && pending.serviceNPC == id {
				return true
			}
		}
	}
	if player != nil && player.Char != nil && playerCurHP(player.Char) == 0 {
		switch wire.ParseHeader(cmd.pkt).Type {
		case wire.OpAction, wire.OpIllusion:
			return true
		case wire.OpActionStop:
			_, _, route, ok := w.validatedActionStopRoute(player, cmd.pkt)
			if !ok || len(route) != 0 {
				return true
			}
		}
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
	blocker := w.retentionBlocker(player)
	if !w.criticalPlayerReserved(player) && tradeOpponent != nil && w.criticalPlayerReserved(tradeOpponent) {
		blocker = w.retentionBlocker(tradeOpponent)
	}
	w.criticalDeferred[cmd.s] = append(queued, deferredCommand{
		command: cmd,
		since:   time.Now(),
		blocker: blocker,
		seq:     nextDeferredSeq.Add(1),
		tradeID: tradeID,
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

func (w *World) hasDeferredTrade(s *net.Session, tradeID uint64) bool {
	if s == nil || tradeID == 0 {
		return false
	}
	for _, item := range w.criticalDeferred[s] {
		if item.tradeID == tradeID {
			return true
		}
	}
	return false
}

func (w *World) hasEarlierDeferredTrade(s *net.Session, tradeID, beforeSeq uint64) bool {
	if s == nil || tradeID == 0 {
		return false
	}
	for _, item := range w.criticalDeferred[s] {
		if item.tradeID == tradeID && item.seq < beforeSeq {
			return true
		}
	}
	return false
}

func (w *World) dropCriticalDeferredTradeID(s *net.Session, tradeID uint64) {
	if tradeID != 0 {
		w.discardCriticalDeferred(s, func(item deferredCommand) bool { return item.tradeID == tradeID })
	}
}

type itemPlace struct{ place, slot byte }

// dropRetargetedItemPackets discards waiting packets that name an inventory
// slot which received another item from a trade. They carry no item identity,
// so they would act on an item that the player had not seen there. A discarded
// move also invalidates later packets that depend on its slots.
func (w *World) dropRetargetedItemPackets(p *Player, before [model.MaxCarry]model.Item) {
	changed := make(map[itemPlace]bool)
	for slot := range before {
		if before[slot] != p.Char.Inv[slot] {
			changed[itemPlace{placeInv, byte(slot)}] = true
		}
	}
	w.discardCriticalDeferred(p.Session, func(item deferredCommand) bool {
		places := unidentifiedItemPlaces(item.command.pkt)
		if !slices.ContainsFunc(places, func(at itemPlace) bool { return changed[at] }) {
			return false
		}
		moved := wire.ParseHeader(item.command.pkt).Type == wire.OpSwapItem
		for _, at := range places {
			changed[at] = changed[at] || moved
			if current := playerSlotOf(p, at.place, at.slot); current != nil && !p.Session.IsClosed() {
				p.Session.Send(wire.SendItem(p.ID, at.place, at.slot, *current))
			}
		}
		return true
	})
}

// unidentifiedItemPlaces returns the slots of a packet that does not prove
// which item it means. Compositions and quoted sales carry the complete item
// and are validated against it.
func unidentifiedItemPlaces(pkt []byte) []itemPlace {
	if len(pkt) < 12 {
		return nil
	}
	switch wire.ParseHeader(pkt).Type {
	case wire.OpDeleteItem, wire.OpSplitItem:
		if len(pkt) >= 16 {
			if slot := binary.LittleEndian.Uint32(pkt[12:16]); slot < model.PlayerCarrySlots {
				return []itemPlace{{placeInv, byte(slot)}}
			}
		}
	case wire.OpDropItem:
		if req, ok := parseDropItemRequest(pkt); ok {
			return []itemPlace{{req.srcType, req.srcPos}}
		}
	case wire.OpSwapItem:
		if len(pkt) == 20 {
			return []itemPlace{{pkt[12], pkt[13]}, {pkt[14], pkt[15]}}
		}
	case wire.OpUseItem:
		if req, ok := parseUseItemRequest(pkt); ok {
			return []itemPlace{{placeInv, byte(req.srcPos)}, {byte(req.dstType), byte(req.dstPos)}}
		}
	case wire.OpUsePremiumFirework:
		if req, ok := parsePremiumFireworkRequest(pkt); ok {
			return []itemPlace{{placeInv, byte(req.sourcePos)}}
		}
	}
	return nil
}

func (w *World) discardCriticalDeferred(s *net.Session, discard func(deferredCommand) bool) {
	queued := w.criticalDeferred[s]
	kept := queued[:0]
	for _, item := range queued {
		if !discard(item) {
			kept = append(kept, item)
		}
	}
	dropped := len(queued) - len(kept)
	if dropped == 0 {
		return
	}
	clear(queued[len(kept):])
	w.criticalDeferredCount -= dropped
	discardedDeferred.Add(int64(dropped))
	if len(kept) == 0 {
		delete(w.criticalDeferred, s)
	} else {
		w.criticalDeferred[s] = kept
	}
	w.observeDeferredCommands()
}

func (w *World) pruneStaleDeferredTradeHead(s *net.Session) []deferredCommand {
	queued := w.criticalDeferred[s]
	if len(queued) == 0 {
		return nil
	}
	player := w.players[s]
	dropped := 0
	for len(queued) > 0 && queued[0].tradeID != 0 {
		if player != nil && player.Trade != nil && player.Trade.id == queued[0].tradeID &&
			w.activeTradeOpponent(player) != nil {
			break
		}
		queued[0] = deferredCommand{}
		queued = queued[1:]
		dropped++
	}
	if dropped == 0 {
		return queued
	}
	w.criticalDeferredCount -= dropped
	discardedDeferred.Add(int64(dropped))
	if len(queued) == 0 {
		delete(w.criticalDeferred, s)
		return nil
	}
	w.criticalDeferred[s] = queued
	return queued
}

func (w *World) deferredHeadRunnable(s *net.Session, head deferredCommand) bool {
	player := w.players[s]
	if player == nil || w.criticalPlayerReserved(player) {
		return false
	}
	if head.tradeID != 0 {
		opponent := w.activeTradeOpponent(player)
		if opponent == nil || player.Trade.id != head.tradeID {
			return false
		}
		if w.criticalPlayerReserved(opponent) {
			return false
		}
		if w.hasEarlierDeferredTrade(opponent.Session, head.tradeID, head.seq) {
			return false
		}
		return true
	}
	if isTradeDecisionPacket(head.command.pkt) {
		if opponent, activeID := w.activeTradePair(player); opponent != nil {
			if w.criticalPlayerReserved(opponent) {
				return false
			}
			if w.hasEarlierDeferredTrade(opponent.Session, activeID, head.seq) {
				return false
			}
		}
	}
	return true
}

// resumeCriticalDeferredCommands replays waiting packets in arrival order for
// players whose reservation has been acknowledged. Active trade decisions are
// serialized across both participants by sequence number under their active
// trade identity, discarding queued work for ended trades while keeping
// unrelated pairs independent. Closed transports never replay: their packets
// cannot mutate a retained player.
func (w *World) resumeCriticalDeferredCommands(limit int) {
	w.resumeGuildRepairs()
	if w.criticalDeferredCount == 0 {
		return
	}
	defer w.observeDeferredCommands()
	for limit > 0 && w.criticalDeferredCount > 0 {
		var (
			bestSession *net.Session
			bestSeq     uint64
			hasBest     bool
		)
		for s := range w.criticalDeferred {
			if w.shuttingDown || s.IsClosed() || w.players[s] == nil {
				w.dropCriticalDeferred(s)
				continue
			}
			queued := w.pruneStaleDeferredTradeHead(s)
			if len(queued) == 0 {
				continue
			}
			if !w.deferredHeadRunnable(s, queued[0]) {
				continue
			}
			if !hasBest || queued[0].seq < bestSeq {
				bestSession = s
				bestSeq = queued[0].seq
				hasBest = true
			}
		}
		if !hasBest {
			return
		}
		queued := w.criticalDeferred[bestSession]
		retained := queued[0]
		queued[0] = deferredCommand{}
		queued = queued[1:]
		w.criticalDeferredCount--
		if len(queued) == 0 {
			delete(w.criticalDeferred, bestSession)
		} else {
			w.criticalDeferred[bestSession] = queued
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
		if w.shuttingDown || bestSession.IsClosed() {
			w.dropCriticalDeferred(bestSession)
		}
	}
}
