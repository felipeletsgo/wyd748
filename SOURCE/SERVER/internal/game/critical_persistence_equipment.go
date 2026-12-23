package game

import (
	"errors"
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

var errEquipmentSwapEligibility = errors.New("equipment move rejected")

// queueEquipmentSwap plans every persisted item value on World. The worker
// cannot activate deadlines, choose mount state or reconcile live followers.
func (w *World) queueEquipmentSwap(p *Player, st, sp, dt, dp byte, targetID uint16) error {
	if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] ||
		(st != placeEquip && dt != placeEquip) || st == placeStorage || dt == placeStorage {
		return errCriticalPersistenceIdentity
	}
	src, dst := playerSlotOf(p, st, sp), playerSlotOf(p, dt, dp)
	if src == nil || dst == nil {
		return errCriticalPersistenceIdentity
	}
	proposed := accountStateSnapshot(p.Account)
	planned := &Player{Account: proposed, Char: &proposed.Chars[p.CharSlot]}
	plannedSrc, plannedDst := playerSlotOf(planned, st, sp), playerSlotOf(planned, dt, dp)
	*plannedSrc, *plannedDst = *plannedDst, *plannedSrc
	if (st == placeEquip && !w.canEquip(planned.Char, *plannedSrc, sp)) ||
		(dt == placeEquip && !w.canEquip(planned.Char, *plannedDst, dp)) {
		return errEquipmentSwapEligibility
	}
	now := w.now()
	horseActivated := false
	for _, target := range []struct {
		typ, pos byte
		item     *model.Item
	}{{st, sp, plannedSrc}, {dt, dp, plannedDst}} {
		if target.typ != placeEquip {
			pauseUnequippedFairy(target.item, now)
		}
		if target.typ == placeEquip {
			activated, err := w.activateTimedItem(target.item, target.pos, now)
			if err != nil {
				return err
			}
			horseActivated = horseActivated || activated && target.pos == mountSlot && hasNativeHorseBinding(w.items[target.item.Index])
		}
	}
	// A fairy/armor move can also initialize a legacy zero-state equipped mount.
	// Preserve that existing effect, but include its exact random state in the
	// same detached save rather than changing it only after the commit.
	mountInitialized := false
	if mount, _ := equippedMount(planned.Char); mount != nil {
		mountInitialized = w.initFreshMount(mount)
	}
	sourceItem, destinationItem := *plannedSrc, *plannedDst
	promoted := w.promoteOffhandWeapon(planned.Char)
	mainWeapon, offhandWeapon := planned.Char.Equip[6], planned.Char.Equip[7]
	mountItem := planned.Char.Equip[mountSlot]
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{proposed}, economy: economy(model.EconomyReasonSession, "equipment move")}, []*Player{p}, false,
		func(criticalPersistenceResult) error {
			*src, *dst = sourceItem, destinationItem
			if promoted {
				p.Char.Equip[6], p.Char.Equip[7] = mainWeapon, offhandWeapon
			}
			if mountInitialized {
				p.Char.Equip[mountSlot] = mountItem
			}
			return nil
		}, func(criticalPersistenceResult) error {
			if (st == placeEquip && sp == mountSlot) || (dt == placeEquip && dp == mountSlot) {
				// A closed transport may retain a disconnect-intent fence. Clear
				// this committed clock directly; ordinary clock helpers stay guarded.
				p.EggIncubationUID = ""
				p.NextEggIncubationTick = time.Time{}
				if st != dt || sp != dp {
					p.NextMountTick = time.Time{}
				}
			}
			if p.Session.IsClosed() {
				w.recalcPlayer(p.Char) // Final lifecycle saves see committed score.
				return nil
			}
			p.Session.Send(wire.SwapItem(p.ID, st, sp, dt, dp, targetID))
			for _, target := range []struct {
				typ, pos byte
				item     model.Item
			}{{st, sp, *src}, {dt, dp, *dst}} {
				if isFairyIndex(target.item.Index) || horseActivated && target.typ == placeEquip && target.pos == mountSlot {
					p.Session.Send(wire.SendItem(p.ID, target.typ, target.pos, target.item))
				}
			}
			if promoted {
				p.Session.Send(wire.SendItem(p.ID, placeEquip, 6, p.Char.Equip[6]))
				p.Session.Send(wire.SendItem(p.ID, placeEquip, 7, p.Char.Equip[7]))
			}
			w.recalcPlayer(p.Char)
			p.Session.Send(playerScorePacket(p))
			p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
			w.syncPlayerVitalsToObservers(p)
			w.syncCriaPet(p)
			w.refreshAppearance(p)
			log.Printf("[#%d] SWAP ok %d/%d <-> %d/%d", p.Session.ID, st, sp, dt, dp)
			return nil
		}, w.rejectDetachedProposal("equipment move", "Save failed. The inventory was not changed.", func(p *Player) {
			resendSlots(p, st, sp, dt, dp)
		}, p))
	return err
}
