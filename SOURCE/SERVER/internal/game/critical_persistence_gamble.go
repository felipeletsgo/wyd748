package game

import (
	"log"
	"reflect"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func (w *World) gambleInstanceReserved() bool {
	if w == nil || w.criticalWrites == nil {
		return false
	}
	if _, ok := w.criticalWrites.queue.store.(criticalInstanceRowsStore); ok {
		return w.criticalInstanceRuntimeReserved("")
	}
	return w.criticalInstanceReserved()
}

// Prepare one account/instance proposal on World. Neither RNG, mutable actors
// nor sessions reach the worker. Shared pools and reciprocal trades remain
// retained until completion; an unknown result cannot pay out or unlock them.
func (w *World) queueGamble(p *Player, kind, bet uint32) error {
	if p == nil || p.Char == nil {
		return errCriticalPersistenceIdentity
	}
	if _, ok := validateGambleAdmission(p.Char, kind, bet, w.gambleJackpot); !ok {
		return errCriticalPersistenceIdentity
	}
	return w.queueValidatedGamble(p, kind, bet)
}

func (w *World) queueValidatedGamble(p *Player, kind, bet uint32) error {
	if p == nil || p.Account == nil || p.Char == nil || !p.InWorld || p.Session == nil ||
		p.Session.IsClosed() || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) ||
		p.Char != &p.Account.Chars[p.CharSlot] || playerCurHP(p.Char) == 0 ||
		w.criticalWrites == nil {
		return errCriticalPersistenceIdentity
	}
	if accountSessionKey(p.Account.Name) == "" || !bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	if w.gambleInstanceReserved() {
		return instanceConflict.busy()
	}
	q := w.criticalWrites.queue
	if w.shuttingDown || q.stopping {
		return errCriticalPersistenceStopping
	}
	if len(q.pending)-q.quarantined >= q.capacity {
		return errCriticalPersistenceFull
	}
	if _, certified := q.store.(criticalInstanceStore); !certified {
		if _, legacy := q.store.(instanceRuntimeTransactionStore); !legacy {
			return errCriticalPersistenceUnsupported
		}
	}
	before := accountStateSnapshot(p.Account)
	proposed := accountStateSnapshot(p.Account)
	participants := []*Player{p}
	accounts := []*model.Account{proposed}
	retainedTrade, validTrade := w.retainTradeState(p)
	if !validTrade {
		return errCriticalPersistenceIdentity
	}
	if retainedTrade.peer != nil {
		participants = append(participants, retainedTrade.peer)
		accounts = append(accounts, retainedTrade.account)
	}
	at, generation := w.now(), w.criticalInstanceGeneration
	var instanceKeys []store.InstanceParticipant
	var filter map[string]uint64
	if _, rows := q.store.(criticalInstanceRowsStore); rows {
		instanceKeys = []store.InstanceParticipant{{Channel: w.instanceRowChannel()}}
		filter = map[string]uint64{"": w.instanceDirtyRuntimes[""]}
	} else if err := w.validateInstanceStateOwnership(); err != nil {
		// Only a full snapshot can overwrite unrelated rooms.
		return err
	}
	retained := w.instanceRowsSnapshotAt(at, filter)
	instances := retained.Clone()
	poolAdd := uint64((bet / 100) * 3)
	if instances.GamblePool >= gamblePoolMax || poolAdd >= gamblePoolMax-instances.GamblePool {
		instances.GamblePool = gamblePoolMax
	} else {
		instances.GamblePool += poolAdd
	}
	outcome := w.rollGambleWithJackpot(kind, bet, instances.GambleJackpot)
	instances.GambleJackpot = gambleJackpotAfterSpin(instances.GambleJackpot, bet, outcome)
	poolDebit := uint64(outcome.prize / 1000)
	if poolDebit > instances.GamblePool {
		instances.GamblePool = 0
	} else {
		instances.GamblePool -= poolDebit
	}
	prepared := &proposed.Chars[p.CharSlot]
	gold, payout := gamblePayoutItems(uint64(goldAfterCost(prepared.Gold, bet)) + uint64(outcome.prize))
	prepared.Gold = gold
	if _, err := materializeGamblePayout(prepared, payout); err != nil {
		w.sendGambleRejection(p, "_WG_Free_More_Inventory_Slots_Before_Playing")
		return nil // Domain rejection already delivered; nothing was admitted.
	}
	checkRetained := func() error {
		if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !retainedTrade.unchanged(p) ||
			(filter == nil && w.criticalInstanceGeneration != generation) ||
			(filter != nil && filter[""] != w.instanceDirtyRuntimes[""]) ||
			!reflect.DeepEqual(w.instanceRowsSnapshotAt(at, filter), retained) {
			return errCriticalPersistenceIdentity
		}
		return nil
	}
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: accounts, instances: instances, instanceKeys: instanceKeys, economy: economy(model.EconomyReasonGamble, "gamble")}, participants, false,
		func(criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			p.Char.Gold, p.Char.Inv = prepared.Gold, prepared.Inv
			w.gambleJackpot, w.gamblePool = instances.GambleJackpot, instances.GamblePool
			if filter == nil {
				w.instanceStateDirty = false // The unchanged full aggregate was committed.
			} else {
				delete(w.instanceDirtyRuntimes, "")
			}
			return nil
		}, func(criticalPersistenceResult) error {
			p.pendingGamble = false
			if retainedTrade.trade != nil {
				w.closeTradeContext(p, "gamble")
			}
			if !p.Session.IsClosed() {
				p.Session.Send(wire.ResultGamble(p.ID, outcome.result, outcome.stops, int32(outcome.prize), w.gambleJackpot))
				p.Session.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
				p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
			}
			log.Printf("[#%d] Gamble type=%d bet=%d prize=%d jackpot=%d", p.Session.ID, kind, bet, outcome.prize, w.gambleJackpot)
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			p.pendingGamble = false
			if !p.Session.IsClosed() {
				w.sendGambleRejection(p, "_WG_Gamble_Bet_Could_Not_Completed")
			}
			log.Printf("[#%d] Gamble persistence rejected: %v", p.Session.ID, result.err)
			return nil
		})
	if err == nil {
		p.pendingGamble = true
	}
	return err
}
