package game

import (
	"time"

	"wydgo/internal/model"
)

// queueTimedItemExpiry removes expired instances in a private account. The
// account fence also covers inactive characters and Cargo until actor delivery.
func (w *World) queueTimedItemExpiry(p *Player, now time.Time) error {
	if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
		return errCriticalPersistenceIdentity
	}
	removals := findExpiredTimedAccountItems(p.Account, now)
	if len(removals) == 0 {
		return nil
	}
	proposed := accountStateSnapshot(p.Account)
	applyTimedItemRemovals(proposed, removals)
	// A rejection keeps the items; the next sweep proposes their expiry again.
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{proposed}, economy: economy(model.EconomyReasonItemExpiry, "timed item")}, []*Player{p}, false,
		func(criticalPersistenceResult) error {
			// Do not replace the live account or unrelated score/position fields.
			applyTimedItemRemovals(p.Account, removals)
			return nil
		}, func(criticalPersistenceResult) error {
			w.publishTimedItemExpiry(p, removals)
			return nil
		}, w.rejectDetachedProposal("", "", nil))
	return err
}
