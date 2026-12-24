package game

import (
	"errors"
	"fmt"
	"log"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

var errCriticalPersistenceIdentity = errors.New("critical persistence: participant identity changed")

// Nonzero size ensures distinct allocations have distinct pointer identities.
// A reset drops the token; no numeric generation can wrap back to an old one.
type criticalPlayerLifecycle struct{ marker byte }

// These bindings never leave the World goroutine. Workers receive only the
// coordinator's detached snapshots, not sessions, players or these tokens.
type criticalPlayerBinding struct {
	player     *Player
	session    *net.Session
	account    *model.Account
	accountKey string
	character  *model.Char
	uid        string
	slot       int
	id         uint16
	inWorld    bool
	lifecycle  *criticalPlayerLifecycle
}

// submitCriticalWrite is the identity-bound admission path for gameplay
// producers. The low-level owner.submit is not a lifecycle-safe producer API.
// Proposed account copies may differ from live state but must match exactly one
// authenticated participant per account. No rejection installs a lifecycle token.
func (w *World) submitCriticalWrite(write criticalWrite, participants []*Player, apply func(criticalPersistenceResult) error) (uint64, error) {
	return w.submitCriticalWriteBound(write, participants, false, apply)
}

// Only a retained physical disconnect may admit a closed transport. Gameplay
// producers must continue to reject closed sessions through the public wrapper.
func (w *World) submitCriticalWriteBound(write criticalWrite, participants []*Player, disconnect bool, apply func(criticalPersistenceResult) error) (uint64, error) {
	return w.submitCriticalWritePhased(write, participants, disconnect, apply, nil)
}

// Both phases are actor-owned and bound to the same authenticated identities.
// afterAck runs before completion delivery yields to any lifecycle consumer.
func (w *World) submitCriticalWritePhased(write criticalWrite, participants []*Player, disconnect bool, apply, afterAck func(criticalPersistenceResult) error) (uint64, error) {
	return w.submitCriticalWriteWithRejection(write, participants, disconnect, apply, afterAck, nil)
}

// Shared gameplay objects must retain their reservations if settlement fails,
// even when the transaction only writes accounts. Never recover these writes
// by discarding account sessions alone.
func (w *World) submitCriticalSharedWriteWithRejection(write criticalWrite, participants []*Player, apply, afterAck, reject func(criticalPersistenceResult) error) (uint64, error) {
	id, err := w.submitCriticalWriteWithRejection(write, participants, false, apply, afterAck, reject)
	if err == nil {
		w.criticalWrites.continuations[id].sharedWorld = true
	}
	return id, err
}

// Rejection recovery shares the success path's identity/lifecycle bindings.
// Each opting-in producer must additionally validate its retained economic and
// shared contexts before settling failure effects under the reservation.
func (w *World) submitCriticalWriteWithRejection(write criticalWrite, participants []*Player, disconnect bool, apply, afterAck, reject func(criticalPersistenceResult) error) (uint64, error) {
	if w.shuttingDown {
		return 0, errCriticalPersistenceStopping
	}
	if w.criticalWrites == nil || apply == nil || len(participants) == 0 ||
		len(participants) != len(write.accounts) || len(participants) > write.accountLimit() {
		return 0, errors.New("critical persistence: missing owner, continuation or participant set")
	}
	bindings := make([]criticalPlayerBinding, len(participants))
	seen := make(map[*Player]bool, len(participants))
	for i, player := range participants {
		if player == nil || player.Session == nil ||
			player.Account == nil || player.PersistencePoisoned || seen[player] || write.accounts[i] == nil {
			return 0, errCriticalPersistenceIdentity
		}
		if disconnect {
			retained := w.criticalDisconnects[player.Session]
			if !player.Session.IsClosed() || retained == nil || retained.player != player || retained.saved {
				return 0, errCriticalPersistenceIdentity
			}
		} else if player.Session.IsClosed() {
			return 0, errCriticalPersistenceIdentity
		}
		seen[player] = true
		binding := bindCriticalPlayer(player)
		if binding.accountKey == "" || binding.accountKey != accountSessionKey(write.accounts[i].Name) || !binding.current(w) {
			return 0, errCriticalPersistenceIdentity
		}
		if binding.lifecycle == nil {
			binding.lifecycle = &criticalPlayerLifecycle{}
		}
		bindings[i] = binding
	}
	write.economy = w.bindEconomy(write.economy, bindings)
	checkIdentity := func() error {
		// No accepted job may settle after World entered maintenance.
		if w.shutdownErr != nil {
			return errors.New("critical persistence: maintenance prevents publication")
		}
		for _, binding := range bindings {
			if !binding.current(w) {
				return fmt.Errorf("%w: account %q", errCriticalPersistenceIdentity, binding.accountKey)
			}
		}
		return nil
	}
	// Recompute elapsed modifiers without consuming a pending final tick.
	refreshScores := func() {
		for _, binding := range bindings {
			p := binding.player
			if p == nil || !p.InWorld || p.Char == nil || p.PersistencePoisoned {
				continue
			}
			channel := w.playerWorld(p)
			if channel == nil {
				continue
			}
			now := channel.now()
			due := p.expiredMountScore != nil
			if deadline := channel.mountDeadlines[p]; deadline != 0 && deadline <= now.Unix() {
				due = true
			}
			for _, effect := range p.Char.Affects {
				if effect.Type != 0 && !effect.ExpiresAt.IsZero() && !effect.ExpiresAt.After(now) {
					due = true
					break
				}
			}
			if due {
				channel.recalcPlayer(p.Char)
				if p.Session != nil && !p.Session.IsClosed() {
					channel.syncPlayerScoreAndVitals(p)
				}
			}
		}
	}
	checkSuccess := func(result criticalPersistenceResult) error {
		// An unknown durable outcome is not permission to publish or roll back.
		if result.err != nil {
			return result.err
		}
		return checkIdentity()
	}
	publish := func(result criticalPersistenceResult) error {
		if afterAck != nil {
			if err := checkSuccess(result); err != nil {
				return err
			}
		}
		refreshScores()
		if afterAck != nil {
			return afterAck(result)
		}
		return nil
	}
	var rejectBound func(criticalPersistenceResult) error
	if reject != nil {
		rejectBound = func(result criticalPersistenceResult) error {
			if store.IsUnsentWrite(result.err) && !errors.Is(result.err, errCriticalPersistenceIndeterminate) {
				if w.shutdownErr != nil {
					return errors.New("critical persistence: maintenance prevents publication")
				}
				if w.criticalWrites == nil || !w.criticalWrites.queue.holdsUnsentParkedTokens(result.id) {
					return fmt.Errorf("%w: unsent rejection tokens", errCriticalPersistenceIdentity)
				}
				for _, binding := range bindings {
					if !binding.currentIdentity(w, true) {
						return fmt.Errorf("%w: account %q", errCriticalPersistenceIdentity, binding.accountKey)
					}
				}
				return reject(result)
			}
			if err := checkIdentity(); err != nil {
				return err
			}
			if err := reject(result); err != nil {
				return err
			}
			refreshScores()
			return nil
		}
	}
	id, err := w.criticalWrites.submitWithRejection(write, func(result criticalPersistenceResult) error {
		if err := checkSuccess(result); err != nil {
			return err
		}
		if err := apply(result); err != nil {
			return err
		}
		for _, binding := range bindings {
			if binding.player != nil {
				refreshArchMortalLevel(binding.player.Account)
			}
		}
		return nil
	}, publish, rejectBound)
	if err != nil {
		return 0, err
	}
	for _, binding := range bindings {
		binding.player.criticalLifecycle = binding.lifecycle
	}
	w.criticalWrites.continuations[id].bindings = bindings
	return id, nil
}

func bindCriticalPlayer(player *Player) criticalPlayerBinding {
	binding := criticalPlayerBinding{
		player: player, session: player.Session, account: player.Account,
		accountKey: accountSessionKey(player.Account.Name), character: player.Char,
		slot: player.CharSlot, id: player.ID, inWorld: player.InWorld,
		lifecycle: player.criticalLifecycle,
	}
	if player.Char != nil {
		binding.uid = player.Char.UID
	}
	return binding
}

func (q *criticalPersistence) holdsUnsentParkedTokens(id uint64) bool {
	if q == nil || id == 0 {
		return false
	}
	pending := q.pending[id]
	if pending == nil || !pending.waited || pending.quarantined {
		return false
	}
	for _, key := range pending.keys {
		if q.accounts[key] != id {
			return false
		}
	}
	for _, uid := range pending.uids {
		if q.characters[uid] != id {
			return false
		}
	}
	if pending.instances && len(pending.instanceKeys) == 0 {
		if q.instances != id {
			return false
		}
	}
	for _, name := range pending.instanceKeys {
		if q.instanceKeys[name] != id {
			return false
		}
	}
	if pending.guilds && len(pending.guildKeys) == 0 {
		if q.guilds != id {
			return false
		}
	}
	for _, name := range pending.guildKeys {
		if q.guildKeys[name] != id {
			return false
		}
	}
	return true
}

func (binding criticalPlayerBinding) current(w *World) bool {
	return binding.currentIdentity(w, false)
}

// Only confirmed-commit disconnect cleanup may validate poisoned RAM. It must
// still retain every session, account, character and index identity; this does
// not authorize a new account write or gameplay continuation.
func (binding criticalPlayerBinding) currentIdentity(w *World, allowPoisoned bool) bool {
	p := binding.player
	if w.cluster != nil {
		w = w.playerWorld(p)
		if w == nil {
			return false
		}
	}
	if w.players[binding.session] != p || p.Session != binding.session ||
		p.Account != binding.account || accountSessionKey(p.Account.Name) != binding.accountKey ||
		w.accountSessions[binding.accountKey] != binding.session || p.PersistencePoisoned && !allowPoisoned ||
		p.Char != binding.character || p.CharSlot != binding.slot || p.ID != binding.id ||
		p.InWorld != binding.inWorld || p.criticalLifecycle != binding.lifecycle {
		return false
	}
	if p.Char == nil {
		return !p.InWorld && p.ID == 0 && p.CharSlot == -1
	}
	return p.Char.UID == binding.uid && p.CharSlot >= 0 && p.CharSlot < len(p.Account.Chars) &&
		p.Char == &p.Account.Chars[p.CharSlot] && (!p.InWorld || (p.ID != 0 &&
		w.playersByID[p.ID] == p && (binding.uid == "" || w.playersByCharacterUID[binding.uid] == p)))
}

type criticalDisconnect struct {
	player              *Player
	saved               bool
	committedRecovery   bool
	instancesDetached   bool
	instancesSaved      bool
	instanceRowsPending bool
	admissionErr        error
	retry               criticalRetry
}

// Transport/authentication accounting can be released immediately; account,
// character and spatial ownership cannot. Repeated disconnects retain one entry.
func (w *World) deferCriticalDisconnect(s *net.Session) bool {
	p := w.players[s]
	if p == nil || (w.criticalWrites == nil || p.Account == nil || p.PersistencePoisoned) && !w.criticalPlayerReserved(p) &&
		!w.criticalMemberRoomReserved(p.ID) {
		return false
	}
	s.Close()
	if p.GhostShop != nil {
		w.freezeGhostShopClose(p.GhostShop, w.now(), "disconnect", nil)
	}
	if w.criticalDisconnects == nil {
		w.criticalDisconnects = make(map[*net.Session]*criticalDisconnect)
	}
	if w.criticalDisconnects[s] == nil {
		w.criticalDisconnects[s] = &criticalDisconnect{player: p}
	}
	return true
}

// Account ownership survives the final save and any membership write of this
// session. Release it only after the actor acknowledges both writes.
func (w *World) resumeCriticalDisconnects(limit int) {
	if w.shuttingDown {
		return
	}
	for session, retained := range w.criticalDisconnects {
		if limit <= 0 {
			return
		}
		player := retained.player
		if w.players[session] != player {
			// Never clean up a replacement using an old disconnect's identity.
			delete(w.criticalDisconnects, session)
			continue
		}
		if w.criticalPlayerWriteReserved(player) || retained.admissionErr != nil || retained.retry.waiting(w.now()) {
			continue
		}
		if player.PersistencePoisoned && !retained.saved {
			// Isolated RAM is discarded: the database is authoritative and no
			// final snapshot may overwrite what actually committed. Its write
			// has a known result here, so the room cleanup may use its identity.
			retained.saved, retained.committedRecovery = true, true
		}
		limit--
		if retained.saved {
			if !retained.instancesSaved {
				w.resumeCriticalDisconnectInstances(retained)
				if !retained.instancesSaved {
					continue
				}
			}
			if player.Trade != nil {
				opponent := w.playerByID(player.Trade.OpponentID)
				if opponent != nil && opponent.Trade != nil && opponent.Trade.OpponentID == player.ID &&
					w.criticalPlayerWriteReserved(opponent) {
					// A pending reciprocal operation retains both identities and
					// trade pointers. Disconnect intent alone is not an in-flight
					// write and must not deadlock simultaneous final cleanup.
					continue
				}
			}
			w.closeTradeContext(player, "disconnect")
			w.finishDisconnectAfterInstances(session, player)
			delete(w.criticalDisconnects, session)
			continue
		}
		var applyGhostShopHonor func()
		write := criticalWrite{accounts: []*model.Account{accountPersistenceSnapshot(player.Account)}, economy: economy(model.EconomyReasonSession, "disconnect")}
		if player.InWorld && player.Char != nil {
			_, atomic := w.criticalWrites.queue.store.(playerStateStore)
			if !atomic {
				_, atomic = w.criticalWrites.queue.store.(playerStateBatchStore)
			}
			if atomic {
				state := buildCharState(player, w.now())
				applyGhostShopHonor = w.prepareGhostShopDisconnectHonor(player, state)
				write.character = &criticalCharacterState{uid: player.Char.UID, state: state}
			} else if _, sidecar := w.criticalWrites.queue.store.(charStateStore); sidecar {
				// Never replace an atomic aggregate with two independent writes.
				retained.admissionErr = errCriticalPersistenceUnsupported
				log.Printf("[#%d] final disconnect admission failed; retaining ownership: %v", session.ID, retained.admissionErr)
				continue
			}
		}
		_, err := w.submitCriticalWriteWithRejection(write, []*Player{player}, true, func(criticalPersistenceResult) error {
			if w.criticalDisconnects[session] != retained {
				return errCriticalPersistenceIdentity
			}
			if applyGhostShopHonor != nil {
				applyGhostShopHonor()
			}
			retained.saved = true
			retained.settleRetry("final save")
			return nil
		}, nil, func(result criticalPersistenceResult) error {
			if w.criticalDisconnects[session] != retained {
				return errCriticalPersistenceIdentity
			}
			if store.IsAccountLeaseLost(result.err) {
				// Another owner has loaded the account. Its durable state is
				// authoritative and this snapshot can never be accepted.
				player.PersistencePoisoned = true
				retained.saved, retained.committedRecovery = true, true
				log.Printf("CRITICAL: [#%d] final save for %q lost its account lease; discarding this session's state: %v",
					session.ID, player.Account.Name, result.err)
				return nil
			}
			retained.rejectRetry(w.now(), "final save", result.err)
			return nil
		})
		if err != nil && !errors.Is(err, errCriticalPersistenceFull) && !errors.Is(err, errCriticalPersistenceBusy) {
			// A rejected request has no unknown commit to reconcile. Keep it
			// fenced, log once, and allow explicit shutdown's terminal snapshot.
			retained.admissionErr = err
			log.Printf("[#%d] final disconnect admission failed; retaining ownership: %v", session.ID, err)
		}
	}
}

func (w *World) resumeCriticalDisconnectInstances(retained *criticalDisconnect) {
	p := retained.player
	if retained.instanceRowsPending {
		return
	}
	if retained.instancesDetached {
		w.flushInstanceStateIfDirty()
		return
	}
	member := false
	if p.ID != 0 {
		for id, inst := range w.itemInstances {
			if itemInstanceHasMember(inst, p.ID) {
				if w.criticalInstanceRuntimeReserved(id) {
					return
				}
				member = true
			}
		}
	}
	if !member {
		delete(w.playerInstance, p.ID)
		retained.instancesSaved = true
		return
	}
	if _, keyed := w.criticalWrites.queue.store.(criticalInstanceRowsStore); keyed {
		if err := w.queueDisconnectInstanceRows(retained); err != nil &&
			!errors.Is(err, errCriticalPersistenceFull) && !errors.Is(err, errCriticalPersistenceBusy) {
			retained.admissionErr = err
			log.Printf("[#%d] disconnect membership admission failed; retaining ownership: %v", p.Session.ID, err)
		}
		return
	}
	if w.criticalInstanceReserved() {
		return
	}
	w.detachPlayerFromItemInstances(p.ID, w.now())
	retained.instancesDetached = true
	w.flushInstanceStateIfDirty()
}

func (w *World) queueDisconnectInstanceRows(retained *criticalDisconnect) error {
	p, session := retained.player, retained.player.Session
	plan := w.planCriticalInstanceDeparture(p.ID, true)
	keys := plan.keyed(w)
	if len(keys) == 0 {
		return errCriticalPersistenceIdentity
	}
	captured := make(map[string]uint64, len(keys))
	for _, key := range keys {
		if version, dirty := w.instanceDirtyRuntimes[key.RuntimeID]; dirty {
			captured[key.RuntimeID] = version
		}
	}
	binding := bindCriticalPlayer(p)
	_, err := w.criticalWrites.submitWithRejection(
		criticalWrite{instances: plan.snapshot(), instanceKeys: keys},
		func(result criticalPersistenceResult) error {
			if result.err != nil {
				return result.err
			}
			if w.shutdownErr != nil || w.criticalDisconnects[session] != retained ||
				!binding.currentIdentity(w, retained.committedRecovery) {
				return errCriticalPersistenceIdentity
			}
			if err := plan.check(w); err != nil {
				return err
			}
			plan.install(w)
			w.clearInstanceDirt(captured)
			retained.instanceRowsPending = false
			retained.instancesSaved = true
			retained.settleRetry("instance membership")
			return nil
		}, nil, func(result criticalPersistenceResult) error {
			// A certified abort leaves membership untouched and allows other
			// writers to use the row. Plan the departure again later.
			retained.instanceRowsPending = false
			retained.rejectRetry(w.now(), "instance membership", result.err)
			return nil
		})
	retained.instanceRowsPending = err == nil
	return err
}
