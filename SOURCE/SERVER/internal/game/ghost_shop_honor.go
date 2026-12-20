package game

import (
	"log"
	"sync"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Owner rule: a character with an active ghost (offline) shop earns one honor
// point for every ten minutes the shop stays open, announced by a letter.
// WYD 7.48 and the 7.59 server have no equivalent; this is a WYD-Go mechanic.
const (
	honorCounter           = "honor"
	ghostShopHonorInterval = 10 * time.Minute
	ghostShopHonorLetter   = "!You received 1 honor."
	ghostShopHonorSender   = "Honor"
)

type ghostShopHonorMeta struct {
	closing       bool
	closingCutoff time.Time
	closeReason   string
	closeCallback func()
	closeInFlight bool
	invalidLogged bool
}

var (
	ghostShopHonorMetaMu sync.Mutex
	ghostShopHonorMetas  = make(map[*GhostShop]*ghostShopHonorMeta)
)

func legacyGhostShopClosingCutoff(shop *GhostShop) (time.Time, bool) {
	if shop == nil {
		return time.Time{}, false
	}
	ghostShopHonorMetaMu.Lock()
	meta := ghostShopHonorMetas[shop]
	var cutoff time.Time
	ok := meta != nil && meta.closing
	if ok {
		cutoff = meta.closingCutoff
	}
	ghostShopHonorMetaMu.Unlock()
	return cutoff, ok
}

func (w *World) ghostShopHonorMetaFor(shop *GhostShop, create bool) *ghostShopHonorMeta {
	if w == nil || shop == nil {
		return nil
	}
	if meta := w.ghostShopHonorState[shop]; meta != nil {
		return meta
	}
	if !create {
		return nil
	}
	if w.ghostShopHonorState == nil {
		w.ghostShopHonorState = make(map[*GhostShop]*ghostShopHonorMeta)
	}
	meta := &ghostShopHonorMeta{}
	w.ghostShopHonorState[shop] = meta
	return meta
}

func (w *World) clearGhostShopHonorState(shop *GhostShop) {
	if shop == nil {
		return
	}
	if w != nil {
		delete(w.ghostShopHonorState, shop)
	}
	clearGhostShopHonorMeta(shop)
}

func (w *World) ghostShopClosing(shop *GhostShop) bool {
	if shop == nil {
		return false
	}
	if meta := w.ghostShopHonorMetaFor(shop, false); meta != nil && meta.closing {
		return true
	}
	return isGhostShopClosing(shop)
}

func (w *World) freezeGhostShopClose(shop *GhostShop, now time.Time, reason string, onClosed func()) *ghostShopHonorMeta {
	meta := w.ghostShopHonorMetaFor(shop, true)
	if meta == nil {
		return nil
	}
	if !meta.closing {
		meta.closing = true
		if cutoff, ok := legacyGhostShopClosingCutoff(shop); ok {
			meta.closingCutoff = cutoff
		} else {
			meta.closingCutoff = now
		}
	}
	if meta.closeReason == "" && reason != "" {
		meta.closeReason = reason
	}
	if meta.closeCallback == nil && onClosed != nil {
		meta.closeCallback = onClosed
	}
	return meta
}

func (w *World) markWorldInvalidGhostShopHonorLogged(shop *GhostShop) bool {
	meta := w.ghostShopHonorMetaFor(shop, true)
	if meta == nil || meta.invalidLogged {
		return false
	}
	meta.invalidLogged = true
	return true
}

func (w *World) clearWorldInvalidGhostShopHonorFlag(shop *GhostShop) {
	meta := w.ghostShopHonorMetaFor(shop, false)
	if meta == nil {
		return
	}
	meta.invalidLogged = false
	if !meta.closing {
		delete(w.ghostShopHonorState, shop)
	}
}

func clearGhostShopHonorMeta(shop *GhostShop) {
	if shop == nil {
		return
	}
	ghostShopHonorMetaMu.Lock()
	delete(ghostShopHonorMetas, shop)
	ghostShopHonorMetaMu.Unlock()
}

func freezeGhostShopClosingCutoff(shop *GhostShop, now time.Time) time.Time {
	ghostShopHonorMetaMu.Lock()
	defer ghostShopHonorMetaMu.Unlock()
	meta := ghostShopHonorMetas[shop]
	if meta == nil {
		meta = &ghostShopHonorMeta{}
		ghostShopHonorMetas[shop] = meta
	}
	if !meta.closing {
		meta.closing = true
		meta.closingCutoff = now
	}
	return meta.closingCutoff
}

func isGhostShopClosing(shop *GhostShop) bool {
	if shop == nil {
		return false
	}
	ghostShopHonorMetaMu.Lock()
	meta := ghostShopHonorMetas[shop]
	closing := meta != nil && meta.closing
	ghostShopHonorMetaMu.Unlock()
	return closing
}

func markInvalidGhostShopHonorLogged(shop *GhostShop) bool {
	ghostShopHonorMetaMu.Lock()
	defer ghostShopHonorMetaMu.Unlock()
	meta := ghostShopHonorMetas[shop]
	if meta == nil {
		meta = &ghostShopHonorMeta{}
		ghostShopHonorMetas[shop] = meta
	}
	if meta.invalidLogged {
		return false
	}
	meta.invalidLogged = true
	return true
}

func clearInvalidGhostShopHonorFlag(shop *GhostShop) {
	if shop == nil {
		return
	}
	ghostShopHonorMetaMu.Lock()
	if meta := ghostShopHonorMetas[shop]; meta != nil {
		meta.invalidLogged = false
		if !meta.closing {
			delete(ghostShopHonorMetas, shop)
		}
	}
	ghostShopHonorMetaMu.Unlock()
}

// ghostShopHonorCapacity returns remaining capacity up to model.MaxQuestCounter
// and flags any invalid balance already above the cap.
func ghostShopHonorCapacity(balance uint32) (capacity uint32, invalid bool) {
	if balance > model.MaxQuestCounter {
		return 0, true
	}
	return model.MaxQuestCounter - balance, false
}

func ghostShopDueIntervals(next, cutoff time.Time) uint64 {
	if cutoff.Before(next) {
		return 0
	}
	return uint64(cutoff.Sub(next)/ghostShopHonorInterval) + 1
}

func advanceGhostShopHonorSchedule(next, cutoff time.Time) time.Time {
	due := ghostShopDueIntervals(next, cutoff)
	if due == 0 {
		return next
	}
	const maxSteps = uint64((1<<63 - 1) / int64(ghostShopHonorInterval))
	if due > maxSteps {
		return cutoff.Add(ghostShopHonorInterval)
	}
	return next.Add(time.Duration(due) * ghostShopHonorInterval)
}

func (w *World) flagInvalidGhostShopHonor(shop *GhostShop, owner *Player, balance uint32) {
	if !w.markWorldInvalidGhostShopHonorLogged(shop) {
		return
	}
	var sessionID interface{} = 0
	if owner != nil && owner.Session != nil {
		sessionID = owner.Session.ID
	}
	name := ""
	if owner != nil && owner.Char != nil {
		name = owner.Char.Name
	}
	log.Printf("[#%d] GHOST SHOP honor invalid overcap balance owner=%s total=%d max=%d; preserving without grant",
		sessionID, name, balance, model.MaxQuestCounter)
}

func (w *World) publishGhostShopHonorGain(owner *Player, gained, total uint32) {
	if owner == nil || gained == 0 {
		return
	}
	var sessionID interface{} = 0
	if owner.Session != nil {
		sessionID = owner.Session.ID
		if !owner.Session.IsClosed() {
			for i := uint32(0); i < gained; i++ {
				owner.Session.Send(wire.MessageWhisper(0, w.tr(ghostShopHonorSender), w.tr(ghostShopHonorLetter), 0))
			}
		}
	}
	if owner.Char != nil {
		log.Printf("[#%d] GHOST SHOP honor +%d owner=%s total=%d", sessionID, gained, owner.Char.Name, total)
	}
}

// tickGhostShopHonor keeps its schedule outside GhostShop, so a held shop
// persistence never sees the shop snapshot change.
func (w *World) tickGhostShopHonor(now time.Time) {
	for shop, next := range w.ghostShopHonorAt {
		shop, next := shop, next
		if w.ghostShops[shop.ID] != shop {
			delete(w.ghostShopHonorAt, shop)
			w.clearGhostShopHonorState(shop)
			continue
		}
		if w.ghostShopClosing(shop) {
			meta := w.ghostShopHonorMetaFor(shop, false)
			if meta == nil || meta.closeInFlight {
				continue
			}
			owner := w.playerByID(shop.OwnerID)
			if owner == nil || owner.GhostShop != shop || owner.PersistencePoisoned || w.criticalPlayerReserved(owner) {
				continue
			}
			w.settleGhostShopHonorForClose(owner, shop, meta.closeReason, nil)
			continue
		}
		if now.Before(next) {
			continue
		}
		owner := w.playerByID(shop.OwnerID)
		if owner == nil || owner.GhostShop != shop || owner.Account == nil || owner.Char == nil || owner.Session == nil {
			continue
		}
		if owner.PersistencePoisoned || w.criticalPlayerReserved(owner) {
			continue // retried on the next tick
		}
		balance := counterBalance(owner, honorCounter)
		capacity, invalid := ghostShopHonorCapacity(balance)
		if invalid {
			w.flagInvalidGhostShopHonor(shop, owner, balance)
			w.ghostShopHonorAt[shop] = advanceGhostShopHonorSchedule(next, now)
			continue
		}
		w.clearWorldInvalidGhostShopHonorFlag(shop)
		if capacity == 0 {
			w.ghostShopHonorAt[shop] = advanceGhostShopHonorSchedule(next, now)
			continue
		}
		// Honor lives in the character sidecar, not the account. Never admit a
		// credit on a backend that cannot save that sidecar atomically.
		if w.criticalWrites != nil && !w.criticalStoreHasSidecars() {
			continue
		}
		beforeBalance := balance
		images := criticalPreimages(owner)
		grantCounters(owner, map[string]uint32{honorCounter: 1})
		publish := func() {
			if w.ghostShops[shop.ID] == shop && owner.GhostShop == shop {
				w.ghostShopHonorAt[shop] = next.Add(ghostShopHonorInterval)
			}
			afterBalance := counterBalance(owner, honorCounter)
			if afterBalance <= beforeBalance {
				return
			}
			w.publishGhostShopHonorGain(owner, afterBalance-beforeBalance, afterBalance)
		}
		if w.criticalWrites != nil {
			if err := w.queueCriticalLiveMutation("ghost_shop_honor", images, publish,
				criticalLiveMutationOptions{sidecar: true}); err != nil {
				log.Printf("[#%d] GHOST SHOP honor admission failed: %v", owner.Session.ID, err)
			}
			continue
		}
		if err := w.saveAccountAndCharStateResult(owner); err != nil {
			w.restoreCriticalPreimages(images)
			log.Printf("[#%d] GHOST SHOP honor persistence failed owner=%s: %v",
				owner.Session.ID, owner.Char.Name, err)
			continue
		}
		publish()
	}
}

func (w *World) settleGhostShopHonorForClose(owner *Player, shop *GhostShop, reason string, onClosed func()) {
	if existing := w.ghostShopHonorMetaFor(shop, false); existing != nil && existing.closeInFlight {
		if existing.closeReason == "" && reason != "" {
			existing.closeReason = reason
		}
		if existing.closeCallback == nil && onClosed != nil {
			existing.closeCallback = onClosed
		}
		return
	}
	next, scheduled := w.ghostShopHonorAt[shop]
	if !scheduled {
		cb := onClosed
		closeReason := reason
		if meta := w.ghostShopHonorMetaFor(shop, false); meta != nil {
			if meta.closeCallback != nil {
				cb = meta.closeCallback
				meta.closeCallback = nil
			}
			if meta.closeReason != "" {
				closeReason = meta.closeReason
			}
		}
		w.finalizeCloseGhostShop(owner, shop, closeReason)
		if cb != nil {
			cb()
		}
		return
	}
	meta := w.freezeGhostShopClose(shop, w.now(), reason, onClosed)
	cutoff := meta.closingCutoff
	finish := func() {
		cb := meta.closeCallback
		closeReason := meta.closeReason
		if closeReason == "" {
			closeReason = reason
		}
		meta.closeCallback = nil
		meta.closeInFlight = false
		w.finalizeCloseGhostShop(owner, shop, closeReason)
		if cb != nil {
			cb()
		}
	}
	dueIntervals := ghostShopDueIntervals(next, cutoff)
	if dueIntervals == 0 || owner.Account == nil || owner.Char == nil {
		finish()
		return
	}
	balance := counterBalance(owner, honorCounter)
	capacity, invalid := ghostShopHonorCapacity(balance)
	if invalid {
		w.flagInvalidGhostShopHonor(shop, owner, balance)
		w.ghostShopHonorAt[shop] = advanceGhostShopHonorSchedule(next, cutoff)
		finish()
		return
	}
	w.clearWorldInvalidGhostShopHonorFlag(shop)
	if capacity == 0 {
		w.ghostShopHonorAt[shop] = advanceGhostShopHonorSchedule(next, cutoff)
		finish()
		return
	}
	// Honor lives in the character sidecar, not the account. Only settle
	// closing honor when the backend can persist that sidecar atomically.
	if w.criticalWrites != nil && !w.criticalStoreHasSidecars() {
		finish()
		return
	}
	if w.criticalPlayerReserved(owner) {
		return
	}
	grant := dueIntervals
	if grant > uint64(capacity) {
		grant = uint64(capacity)
	}
	beforeBalance := balance
	images := criticalPreimages(owner)
	grantCounters(owner, map[string]uint32{honorCounter: uint32(grant)})
	publish := func() {
		if owner.GhostShop != shop || (w.ghostShops[shop.ID] != nil && w.ghostShops[shop.ID] != shop) {
			if m := w.ghostShopHonorMetaFor(shop, false); m != nil {
				m.closeInFlight = false
			}
			return
		}
		w.ghostShopHonorAt[shop] = advanceGhostShopHonorSchedule(next, cutoff)
		afterBalance := counterBalance(owner, honorCounter)
		if afterBalance > beforeBalance {
			w.publishGhostShopHonorGain(owner, afterBalance-beforeBalance, afterBalance)
		}
		finish()
	}
	if w.criticalWrites != nil {
		meta.closeInFlight = true
		reject := func() {
			if m := w.ghostShopHonorMetaFor(shop, false); m != nil {
				m.closeInFlight = false
			}
		}
		if err := w.queueCriticalLiveMutation("ghost_shop_honor", images, publish,
			criticalLiveMutationOptions{sidecar: true, reject: reject}); err != nil {
			meta.closeInFlight = false
			var sessionID interface{} = 0
			if owner.Session != nil {
				sessionID = owner.Session.ID
			}
			log.Printf("[#%d] GHOST SHOP closing honor admission failed: %v", sessionID, err)
		}
		return
	}
	if err := w.saveAccountAndCharStateResult(owner); err != nil {
		w.restoreCriticalPreimages(images)
		var sessionID interface{} = 0
		if owner.Session != nil {
			sessionID = owner.Session.ID
		}
		log.Printf("[#%d] GHOST SHOP closing honor persistence failed owner=%s: %v",
			sessionID, owner.Char.Name, err)
		return
	}
	publish()
}

// prepareGhostShopDisconnectHonor freezes the listing cutoff and includes any
// due honor in the detached final disconnect sidecar state. The returned hook
// applies the live counter and retires the interval only after acknowledgement.
func (w *World) prepareGhostShopDisconnectHonor(owner *Player, state *model.CharState) func() {
	if owner == nil || owner.GhostShop == nil || owner.Account == nil || owner.Char == nil || state == nil {
		return nil
	}
	shop := owner.GhostShop
	next, scheduled := w.ghostShopHonorAt[shop]
	if !scheduled {
		return nil
	}
	meta := w.freezeGhostShopClose(shop, w.now(), "disconnect", nil)
	dueIntervals := ghostShopDueIntervals(next, meta.closingCutoff)
	if dueIntervals == 0 {
		return nil
	}
	advanced := advanceGhostShopHonorSchedule(next, meta.closingCutoff)
	balance := counterBalance(owner, honorCounter)
	capacity, invalid := ghostShopHonorCapacity(balance)
	if invalid {
		w.flagInvalidGhostShopHonor(shop, owner, balance)
		return func() {
			if owner.GhostShop == shop {
				w.ghostShopHonorAt[shop] = advanced
			}
		}
	}
	w.clearWorldInvalidGhostShopHonorFlag(shop)
	if capacity == 0 {
		return func() {
			if owner.GhostShop == shop {
				w.ghostShopHonorAt[shop] = advanced
			}
		}
	}
	grant := dueIntervals
	if grant > uint64(capacity) {
		grant = uint64(capacity)
	}
	if state.SpecialCoins == nil {
		state.SpecialCoins = make(map[string]uint32, 1)
	}
	state.SpecialCoins[honorCounter] = balance + uint32(grant)
	gained := uint32(grant)
	return func() {
		if owner.GhostShop != shop {
			return
		}
		grantCounters(owner, map[string]uint32{honorCounter: gained})
		w.ghostShopHonorAt[shop] = advanced
	}
}
