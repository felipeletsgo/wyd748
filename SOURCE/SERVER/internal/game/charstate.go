package game

import (
	"errors"
	"log"
	"time"

	"wydgo/internal/model"
)

// charStateStore reads session buffs and currencies.
type charStateStore interface {
	LoadCharState(characterUID string) (*model.CharState, error)
}

type playerStateStore interface {
	SavePlayerState(guilds *model.GuildRegistry, account *model.Account,
		characterUID string, state *model.CharState) error
}

// buildCharState snapshots unexpired affects and nonzero player currencies.
func buildCharState(p *Player, now time.Time) *model.CharState {
	state := &model.CharState{Version: model.CharStateVersion}
	if p.Char != nil {
		var slots [len(p.Char.Affects)]int
		count := 0
		for i := range p.Char.Affects {
			a := &p.Char.Affects[i]
			if a.Type != 0 && a.ChallengeID == 0 && a.ExpiresAt.After(now) {
				slots[count] = i
				count++
			}
		}
		if count > 0 {
			state.Affects = make([]model.PersistedAffect, 0, count)
			state.SavedUnixNano = now.UnixNano()
		}
		for _, i := range slots[:count] {
			a := &p.Char.Affects[i]
			nextTickUnix := int64(0)
			var nextTickNanos int32
			if a.FinalTickAtExpiry {
				nextTickUnix = a.NextTick.Unix()
				if nextTickUnix > 0 {
					nextTickNanos = int32(a.NextTick.Nanosecond())
				}
			}
			state.Affects = append(state.Affects, model.PersistedAffect{
				Type: a.Type, ClientType: a.ClientType, Value: a.Value, Level: a.Level,
				OwnerID: a.OwnerID, OwnerCharacterUID: a.OwnerCharacterUID,
				// The sidecar links absolute expiry to the consumed item's UID.
				SourceItemUID: a.SourceItemUID, SourceItemIndex: a.SourceItemIndex,
				ExpiresUnix: a.ExpiresAt.Unix(), ExpiresNanos: int32(a.ExpiresAt.Nanosecond()), NextTickNanos: nextTickNanos,
				FinalTickAtExpiry: a.FinalTickAtExpiry,
				NextTickUnix:      nextTickUnix,
			})
		}
	}
	for name, value := range p.SpecialCoins {
		if value == 0 {
			continue
		}
		if state.SpecialCoins == nil {
			state.SpecialCoins = make(map[string]uint32, len(p.SpecialCoins))
		}
		state.SpecialCoins[name] = value
	}
	return state
}

// buildAutosaveCharState is the periodic form of buildCharState.
func buildAutosaveCharState(p *Player, now time.Time) *model.CharState {
	state := buildCharState(p, now)
	if state.SavedUnixNano != 0 {
		state.SavedUnixNano = now.Truncate(autosavePauseStep).UnixNano()
	}
	return state
}

// applyCharState restores currencies and unexpired affects. Ordinary affects
// resume with the lifetime they had when the state was saved.
func (w *World) applyCharState(p *Player, state *model.CharState, now time.Time) {
	if p == nil || p.Char == nil || state == nil {
		return
	}
	var offline time.Duration
	if state.SavedUnixNano > 0 {
		offline = max(now.Sub(time.Unix(0, state.SavedUnixNano)), 0)
	}
	slot := 0
	soulSlot := -1
	for _, pa := range state.Affects {
		expiry := time.Unix(pa.ExpiresUnix, int64(pa.ExpiresNanos))
		nextTick := time.Unix(pa.NextTickUnix, int64(pa.NextTickNanos))
		if !w.calendarBuff(pa.SourceItemIndex) {
			expiry, nextTick = expiry.Add(offline), nextTick.Add(offline)
		}
		if pa.Type == 0 || !expiry.After(now) {
			continue
		}
		// A player-owned affect without a stable character identity belongs to
		// an older sidecar format. Restoring it by recycled OwnerID could bind a
		// debuff to another character, so discard it rather than resurrecting a
		// stale effect. OwnerID-only affects with no source are still valid
		// server buffs (OwnerID=0) and remain loadable.
		if pa.OwnerID != 0 && pa.OwnerCharacterUID == "" {
			continue
		}
		destination := soulSlot
		if pa.Type != affectSoulLimit || soulSlot < 0 {
			for slot < len(p.Char.Affects) && p.Char.Affects[slot].Type != 0 {
				slot++
			}
			if slot >= len(p.Char.Affects) {
				continue
			}
			destination = slot
			slot++
			if pa.Type == affectSoulLimit {
				soulSlot = destination
			}
		} else if p.Char.Affects[destination].ExpiresAt.After(expiry) {
			continue
		}
		// Older sidecars may contain raw Critical Armor type 50. Restore its
		// semantics and visual together: score type 31 and native visual slot 24.
		if pa.Type == 50 {
			pa.Type = 31
			if pa.ClientType == 0 || pa.ClientType == 50 {
				pa.ClientType = 24
			}
		}
		clientType := pa.ClientType
		if clientType == 0 {
			clientType = pa.Type
		}
		// Older saves published the face transformation in the client's stun
		// slot 40; restore it in the Transformation slot so a relogin does not
		// freeze the character.
		if pa.Type == affectFaceTransform {
			clientType = affectFaceTransformClientType
		}
		p.Char.Affects[destination] = model.Affect{
			Type: pa.Type, ClientType: clientType, Value: pa.Value, Level: pa.Level,
			OwnerID: pa.OwnerID, OwnerCharacterUID: pa.OwnerCharacterUID,
			// Reconnect preserves the economic origin; optional empty fields
			// keep older sidecars compatible.
			SourceItemUID: pa.SourceItemUID, SourceItemIndex: pa.SourceItemIndex,
			ExpiresAt: expiry,
			NextTick:  now.Add(8 * time.Second),
		}
		if pa.Type == 20 && pa.FinalTickAtExpiry && pa.NextTickUnix > 0 && !nextTick.After(expiry) {
			p.Char.Affects[destination].FinalTickAtExpiry = true
			p.Char.Affects[destination].NextTick = nextTick
		}
	}
	// Replace, never merge: selection reuses Player. Merging could duplicate
	// the previous character's currencies into the next character's autosave.
	p.SpecialCoins = nil
	if len(state.SpecialCoins) > 0 {
		p.SpecialCoins = make(map[string]uint32, len(state.SpecialCoins))
		for name, value := range state.SpecialCoins {
			p.SpecialCoins[name] = value
		}
	}
}

// installCharState replaces the session sidecar with a successfully read one.
// A nil state means the character has no stored buffs or counters.
func (w *World) installCharState(p *Player, state *model.CharState) {
	p.Char.Affects = [16]model.Affect{}
	p.SpecialCoins = nil
	if state != nil {
		w.applyCharState(p, state, w.now())
	}
}

// prepareAccountAndCharStateSave checks ownership and detaches the snapshot on
// the actor. The returned write touches no live state and may run elsewhere.
func (w *World) prepareAccountAndCharStateSave(account *model.Account, uid string, state *model.CharState) (func() error, error) {
	if account == nil {
		return nil, nil
	}
	if conflict := w.criticalAccountStateConflict(account); conflict != noConflict {
		return nil, conflict.busy()
	}
	if w.criticalCharacterReserved(uid) {
		return nil, characterConflict.busy()
	}
	snapshot := w.durableAccount(account)
	w.stampDirectEconomy(snapshot, uid, economy(model.EconomyReasonSession, "final save"))
	if transactional, ok := w.store.(playerStateStore); ok {
		return func() error { return transactional.SavePlayerState(nil, snapshot, uid, state) }, nil
	}
	return func() error { return w.store.SaveAccount(snapshot) }, nil
}

// saveCharacterSoon queues the account and its sidecar before the next autosave
// slice.
func (w *World) saveCharacterSoon(p *Player) {
	if p == nil || p.Char == nil || p.PersistencePoisoned {
		return
	}
	// A busy or full queue is fine: the next autosave carries the same state.
	if err := w.queueAccountAutoSave(p, w.now()); err != nil && !errors.Is(err, errCriticalPersistenceBusy) &&
		!errors.Is(err, errCriticalPersistenceFull) && !errors.Is(err, errCriticalPersistenceIdentity) {
		log.Printf("[#%d] queue character state save for %q failed: %v", p.Session.ID, p.Char.Name, err)
	}
}
