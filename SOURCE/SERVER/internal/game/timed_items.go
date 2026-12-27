package game

import (
	"errors"
	"fmt"
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Effect 111 is the native EF_NOTRADE; premium costumes and mounts carry it with
// their EF_WDAY/EF_HOUR/EF_MIN lifetime, and the catalog now loads it by name.
const premiumTimedMarker = "EF_NOTRADE"

var errTimedItemExpired = errors.New("timed item expired")

// timedItemDuration returns the data-driven lifetime for an equipped item.
// Fairies use their native WDAY/HOUR/MIN duration. Premium costumes and mounts
// are explicitly marked by effect 111 and use the same catalog fields; costumes
// live in model.CostumeSlot under the WYD-Go costume-slot extension.
func timedItemDuration(def model.ItemDef, index uint16, slot byte) time.Duration {
	if slot != fairySlot && slot != mountSlot && slot != model.CostumeSlot {
		return 0
	}
	if isFairyIndex(index) {
		if slot != fairySlot {
			return 0
		}
	} else if staticAbility(def, premiumTimedMarker) != 1 {
		return 0
	}
	days := staticAbility(def, "EF_WDAY")
	hours := staticAbility(def, "EF_HOUR")
	minutes := staticAbility(def, "EF_MIN")
	if days < 0 || hours < 0 || hours > 23 || minutes < 0 || minutes > 59 {
		return 0
	}
	return time.Duration(days*24*60+hours*60+minutes) * time.Minute
}

func (w *World) timedItemDuration(item model.Item, slot byte) time.Duration {
	if w == nil || item.Index == 0 {
		return 0
	}
	def, ok := w.items[item.Index]
	if !ok {
		return 0
	}
	if duration := timedItemDuration(def, item.Index, slot); duration > 0 {
		return duration
	}
	// Timed horses 3980..3989 encode their lifetime only in the name; the
	// mount catalog carries it for marked (EF_NOTRADE) rows.
	if slot == mountSlot && staticAbility(def, premiumTimedMarker) == 1 {
		if stats, ok := w.mounts.PremiumStats(item.Index); ok {
			return time.Duration(stats.DurationDays) * 24 * time.Hour
		}
	}
	return 0
}

// activateTimedItem binds the first-equip timestamp to the server-side item
// instance. ActivatedUnix/ExpiresUnix follow the UID through inventory, Cargo,
// trade and relogin and are never read from the 7.48 wire.
func (w *World) activateTimedItem(item *model.Item, slot byte, now time.Time) (bool, error) {
	if item == nil || w.timedItemDuration(*item, slot) <= 0 {
		return false, nil
	}
	if item.ExpiresUnix != 0 {
		if item.ActivatedUnix <= 0 || item.ExpiresUnix < item.ActivatedUnix {
			return false, errors.New("invalid timed item metadata")
		}
		if isFairyIndex(item.Index) && item.PausedUnix != 0 {
			if item.PausedUnix < item.ActivatedUnix || item.PausedUnix >= item.ExpiresUnix {
				return false, errors.New("invalid paused fairy metadata")
			}
			// Every logout pauses the equipped fairy, so a clock that steps back
			// must not refuse the character. It only adds no offline time.
			item.ExpiresUnix += max(now.Unix()-item.PausedUnix, 0)
			item.PausedUnix = 0
			return true, nil
		}
		if item.ExpiresUnix <= now.Unix() {
			return false, errTimedItemExpired
		}
		return false, nil
	}
	if item.UID == "" {
		return false, errors.New("timed item has no server UID")
	}
	duration := w.timedItemDuration(*item, slot)
	if slot == fairySlot && isFairyIndex(item.Index) && item.HasNoTradeEffect() {
		for i := 0; i < len(item.Eff); i += 2 {
			if item.Eff[i] == model.EffectWDay && item.Eff[i+1] > 0 {
				duration = time.Duration(item.Eff[i+1]) * 24 * time.Hour
				item.Eff[i], item.Eff[i+1] = 0, 0
				break
			}
		}
	}
	activated := now.UTC().Unix()
	item.ActivatedUnix = activated
	item.ExpiresUnix = time.Unix(activated, 0).UTC().Add(duration).Unix()
	return true, nil
}

// Fairies spend lifetime only while equipped in play. This server-only timestamp
// follows the UID through inventory, Cargo, trade and relogin; premium mounts
// and costumes retain their absolute-deadline contract.
func pauseFairy(item *model.Item, now time.Time) bool {
	if item == nil || !isFairyIndex(item.Index) || item.PausedUnix != 0 || item.ActivatedUnix <= 0 {
		return false
	}
	// An autosave rounds now down, possibly to before a first activation.
	paused := max(now.Unix(), item.ActivatedUnix)
	if item.ExpiresUnix <= paused {
		return false
	}
	item.PausedUnix = paused
	return true
}

// Remove the invalid EF_SANC added by old training rewards. Preserve all
// other effects and the authoritative lifetime on the item instance.
func (w *World) clearTimedItemRefinement(item *model.Item) bool {
	effect, _ := item.RefinementEffect()
	if effect != 43 || (!isFairyIndex(item.Index) && !hasNativeHorseBinding(w.items[item.Index])) {
		return false
	}
	for i := 0; i < len(item.Eff); i += 2 {
		if item.Eff[i] == 43 {
			item.Eff[i], item.Eff[i+1] = 0, 0
		}
	}
	return true
}

type timedItemRemoval struct {
	charIndex int
	place     byte
	slot      byte
}

type timedAccountItemsSnapshot struct {
	equip [][model.MaxEquipSlots]model.Item
	inv   [][model.MaxCarry]model.Item
	cargo [model.MaxCargo]model.Item
}

func snapshotTimedAccountItems(account *model.Account) timedAccountItemsSnapshot {
	snapshot := timedAccountItemsSnapshot{}
	if account == nil {
		return snapshot
	}
	snapshot.equip = make([][model.MaxEquipSlots]model.Item, len(account.Chars))
	snapshot.inv = make([][model.MaxCarry]model.Item, len(account.Chars))
	for i := range account.Chars {
		snapshot.equip[i] = account.Chars[i].Equip
		snapshot.inv[i] = account.Chars[i].Inv
	}
	snapshot.cargo = account.Cargo
	return snapshot
}

func restoreTimedAccountItems(account *model.Account, snapshot timedAccountItemsSnapshot) {
	if account == nil || len(snapshot.equip) != len(account.Chars) || len(snapshot.inv) != len(account.Chars) {
		return
	}
	for i := range account.Chars {
		account.Chars[i].Equip = snapshot.equip[i]
		account.Chars[i].Inv = snapshot.inv[i]
	}
	account.Cargo = snapshot.cargo
}

// expireTimedAccountItems consumes every expired UID in the live account,
// except paused fairies carried or stored in Cargo. The caller
// owns the save/rollback boundary and must not publish these removals first.
func expireTimedAccountItems(account *model.Account, now time.Time) []timedItemRemoval {
	removals := findExpiredTimedAccountItems(account, now)
	applyTimedItemRemovals(account, removals)
	return removals
}

func findExpiredTimedAccountItems(account *model.Account, now time.Time) []timedItemRemoval {
	if account == nil {
		return nil
	}
	unix := now.Unix()
	expired := func(item model.Item) bool {
		return item.Index != 0 && item.PausedUnix == 0 && item.ExpiresUnix > 0 && item.ExpiresUnix <= unix
	}
	var removals []timedItemRemoval
	for charIndex := range account.Chars {
		ch := &account.Chars[charIndex]
		for slot := range ch.Equip {
			if expired(ch.Equip[slot]) {
				removals = append(removals, timedItemRemoval{charIndex: charIndex, place: placeEquip, slot: byte(slot)})
			}
		}
		for slot := range ch.Inv {
			if expired(ch.Inv[slot]) {
				removals = append(removals, timedItemRemoval{charIndex: charIndex, place: placeInv, slot: byte(slot)})
			}
		}
	}
	for slot := range account.Cargo {
		if expired(account.Cargo[slot]) {
			removals = append(removals, timedItemRemoval{charIndex: -1, place: placeStorage, slot: byte(slot)})
		}
	}
	return removals
}

func applyTimedItemRemovals(account *model.Account, removals []timedItemRemoval) {
	for _, removal := range removals {
		switch removal.place {
		case placeStorage:
			account.Cargo[removal.slot] = model.Item{}
		case placeEquip:
			account.Chars[removal.charIndex].Equip[removal.slot] = model.Item{}
		case placeInv:
			account.Chars[removal.charIndex].Inv[removal.slot] = model.Item{}
		}
	}
}

func (w *World) prepareTimedEquipmentForEnter(p *Player, now time.Time) error {
	if w == nil || p == nil || p.Char == nil || p.Account == nil {
		return nil
	}
	if conflict := w.criticalPlayerConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	snapshot := snapshotTimedAccountItems(p.Account)
	changed, err := w.planTimedEquipmentForEnter(p, now)
	if err != nil {
		restoreTimedAccountItems(p.Account, snapshot)
		return err
	}
	if !changed {
		return nil
	}
	// This synchronous API cannot confirm a queued save. Staged entry uses the
	// detached planner and its identity-bound continuation instead.
	if w.criticalWrites != nil {
		restoreTimedAccountItems(p.Account, snapshot)
		return errCriticalPersistenceUnsupported
	}
	if err := w.saveAccount(p.Account); err != nil {
		restoreTimedAccountItems(p.Account, snapshot)
		return fmt.Errorf("persist timed equipment: %w", err)
	}
	return nil
}

// planTimedEquipmentForEnter operates on the caller's supplied private state.
// The synchronous legacy wrapper restores it on error; staged entry never
// exposes the proposal until its durable write is acknowledged.
func (w *World) planTimedEquipmentForEnter(p *Player, now time.Time) (bool, error) {
	changed := len(expireTimedAccountItems(p.Account, now)) != 0
	// Migrate still-live carried fairies from the former wall-clock policy.
	// Already expired items are not resurrected and no unknown past usage is refunded.
	for i := range p.Account.Chars {
		ch := &p.Account.Chars[i]
		for slot := range ch.Equip {
			changed = w.clearTimedItemRefinement(&ch.Equip[slot]) || changed
		}
		if ch != p.Char {
			changed = pauseOfflineLifetimes(ch, now) || changed
		}
		for slot := range ch.Inv {
			changed = w.clearTimedItemRefinement(&ch.Inv[slot]) || changed
			changed = pauseFairy(&ch.Inv[slot], now) || changed
		}
	}
	for slot := range p.Account.Cargo {
		changed = w.clearTimedItemRefinement(&p.Account.Cargo[slot]) || changed
		changed = pauseFairy(&p.Account.Cargo[slot], now) || changed
	}
	// Costumes equipped in slot 13 by older builds move to the costume slot
	// before activation, persisted with the same entry write.
	if model.MigrateCostumeSlot(p.Char, w.items) {
		changed = true
	}
	for _, slot := range []byte{model.CostumeSlot, fairySlot, mountSlot} {
		item := &p.Char.Equip[slot]
		if w.timedItemDuration(*item, slot) <= 0 {
			continue
		}
		activated, err := w.activateTimedItem(item, slot, now)
		if err != nil {
			return false, err
		}
		changed = changed || activated
	}
	return changed, nil
}

const timedItemSweepInterval = time.Minute

func timedMountDeadline(ch *model.Char) int64 {
	item := ch.Equip[mountSlot]
	if item.Index == 0 || item.PausedUnix != 0 || item.ExpiresUnix <= 0 {
		return 0
	}
	return item.ExpiresUnix
}

func nextEquipmentDeadline(ch *model.Char, after int64) int64 {
	var next int64
	for _, item := range ch.Equip {
		if item.Index != 0 && item.PausedUnix == 0 && item.ExpiresUnix > after && (next == 0 || item.ExpiresUnix < next) {
			next = item.ExpiresUnix
		}
	}
	return next
}

func (w *World) trackTimedMount(p *Player) {
	if p.expiredMountDeadline != timedMountDeadline(p.Char) {
		p.expiredMountDeadline = 0
	}
	w.trackEquipmentAfter(p, w.now().Unix())
}

func (w *World) trackEquipmentAfter(p *Player, after int64) {
	deadline := nextEquipmentDeadline(p.Char, after)
	if deadline == 0 {
		delete(w.mountDeadlines, p)
		return
	}
	if w.mountDeadlines == nil {
		w.mountDeadlines = make(map[*Player]int64)
	}
	w.mountDeadlines[p] = deadline
	if w.nextMountDeadline == 0 || deadline < w.nextMountDeadline {
		w.nextMountDeadline = deadline
	}
}

func (w *World) expireTimedMountBonuses(now time.Time) {
	if w.shuttingDown || w.nextMountDeadline == 0 || now.Unix() < w.nextMountDeadline {
		return
	}
	w.nextMountDeadline = 0
	for p, deadline := range w.mountDeadlines {
		if deadline > now.Unix() {
			if w.nextMountDeadline == 0 || deadline < w.nextMountDeadline {
				w.nextMountDeadline = deadline
			}
			continue
		}
		delete(w.mountDeadlines, p)
		if !p.InWorld || p.Char == nil || p.PersistencePoisoned {
			continue
		}
		mount := timedMountDeadline(p.Char)
		mountDue := mount != 0 && mount <= now.Unix() && mount != p.expiredMountDeadline
		if mountDue {
			w.applyDuePlayerMovement(p, time.Unix(mount, 0))
			p.expiredMountDeadline = mount
		}
		if w.criticalPlayerReserved(p) {
			// Gameplay stays fenced. Publish a detached score while the pending
			// write still owns the live account and its rejection checks.
			projected := cloneCharacterState(p.Char)
			w.recalcExtendedPlayer(&projected)
			p.expiredMountScore = projected.RuntimeScore
			w.trackEquipmentAfter(p, now.Unix())
		} else {
			w.recalcPlayer(p.Char)
		}
		if mountDue && p.MovePublished {
			w.publishPlayerStop(p)
			if p.Session != nil && !p.Session.IsClosed() {
				p.Session.Send(wire.ActionRouteCorrection(p.ID, p.X, p.Y))
			}
		}
		if p.Session != nil && !p.Session.IsClosed() {
			p.Session.Send(playerScorePacket(p))
		}
		w.refreshAppearance(p)
	}
}

func (w *World) finishTimedMountExpiry(p *Player) {
	if p.expiredMountScore != nil && p.InWorld && p.Char != nil && !w.criticalPlayerReserved(p) {
		w.recalcPlayer(p.Char)
	}
}

// tickTimedItems removes expired UID instances with persist-before-publish.
// A failed save restores every location, so an item can never disappear only
// from RAM while its UID remains alive in PostgreSQL.
func (w *World) tickTimedItems(now time.Time) {
	if !w.nextTimedItemSweep.IsZero() && now.Before(w.nextTimedItemSweep) {
		return
	}
	w.nextTimedItemSweep = now.Add(timedItemSweepInterval)
	seenAccounts := make(map[*model.Account]struct{}, len(w.players))
	for _, p := range w.players {
		if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || w.criticalPlayerReserved(p) {
			continue
		}
		if _, done := seenAccounts[p.Account]; done {
			continue
		}
		seenAccounts[p.Account] = struct{}{}
		// Refresh the presentation-only remaining time without changing the UID
		// or submitting an account write. Expiration keeps its durable path.
		for slot, item := range p.Char.Equip {
			if item.HasRelativeExpiryDisplay() && item.ExpiresUnix > now.Unix() && item.PausedUnix == 0 {
				p.Session.Send(wire.SendItem(p.ID, placeEquip, byte(slot), item))
			}
		}
		if w.criticalWrites != nil {
			if err := w.queueTimedItemExpiry(p, now); err != nil {
				log.Printf("[#%d] failed to submit timed item expiry: %v", p.ID, err)
			}
			continue
		}
		removals := findExpiredTimedAccountItems(p.Account, now)
		if len(removals) == 0 {
			continue
		}
		snapshot := snapshotTimedAccountItems(p.Account)
		applyTimedItemRemovals(p.Account, removals)
		if err := w.saveAccount(p.Account); err != nil {
			restoreTimedAccountItems(p.Account, snapshot)
			log.Printf("[#%d] failed to expire timed equipment: %v", p.ID, err)
			continue
		}
		w.publishTimedItemExpiry(p, removals)
	}
}

// publishTimedItemExpiry runs only after durable removal, on World. The staged
// caller invokes it after acknowledgement so guarded follower helpers can run.
func (w *World) publishTimedItemExpiry(p *Player, removals []timedItemRemoval) {
	activeEquipChanged := false
	for _, removal := range removals {
		activeEquipChanged = activeEquipChanged ||
			removal.charIndex == p.CharSlot && removal.place == placeEquip
	}
	if p.Session != nil && !p.Session.IsClosed() {
		for _, removal := range removals {
			if removal.charIndex == p.CharSlot || removal.place == placeStorage {
				p.Session.Send(wire.SendItem(p.ID, removal.place, removal.slot, model.Item{}))
			}
		}
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_One_Or_More_Timed_Items_Have")))
	}
	if !activeEquipChanged {
		return
	}
	w.recalcPlayer(p.Char)
	if p.Session != nil && p.Session.IsClosed() {
		return // Final lifecycle persistence sees committed items and score.
	}
	if p.Session != nil {
		p.Session.Send(playerScorePacket(p))
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	}
	w.syncPlayerVitalsToObservers(p)
	w.syncCriaPet(p)
	w.refreshAppearance(p)
}
