package game

import (
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type hellGateGrant struct {
	player *Player
	exp    uint32
}

type hellGateExperienceChange struct {
	player         *Player
	account        *model.Account
	levels         int
	cytheraChanged bool
}

func hellGateRewardMembers(w *World, inst *ItemInstance) []*Player {
	if w == nil || inst == nil {
		return nil
	}
	space := itemInstanceGameplaySpace(inst)
	if space == "" {
		return nil
	}
	members := make([]*Player, 0, len(inst.MemberIDs))
	seen := make(map[uint16]struct{}, len(inst.MemberIDs))
	for _, memberID := range inst.MemberIDs {
		if _, alreadySeen := seen[memberID]; alreadySeen {
			continue
		}
		seen[memberID] = struct{}{}
		member := w.playersByID[memberID]
		if member == nil || !member.InWorld || member.Char == nil || member.Account == nil ||
			member.Session == nil || member.Session.IsClosed() ||
			!itemInstanceHasMember(inst, member.ID) ||
			w.playerRuntimeInstanceID(member.ID) != space ||
			!bindCriticalPlayer(member).current(w) {
			continue
		}
		members = append(members, member)
	}
	return members
}

func (w *World) freezeHellGateRewards(inst *ItemInstance) {
	inst.State = hellGateRewardPending
	exp := inst.Config.HellGate.RewardEXP
	seen := make(map[string]bool, len(inst.MemberIDs))
	for _, member := range hellGateRewardMembers(w, inst) {
		uid := strings.TrimSpace(member.Char.UID)
		if uid != "" && !seen[uid] && exp != 0 {
			inst.HellGatePendingRewards = append(inst.HellGatePendingRewards,
				model.HellGateRewardClaim{CharacterUID: uid, EXP: exp})
			seen[uid] = true
		}
	}
}

func (w *World) queueHellGateRewardCheckpoint(runtimeID string, version uint64) error {
	if w.shuttingDown {
		return errCriticalPersistenceStopping
	}
	write := criticalWrite{instances: w.instanceStateSnapshot()}
	if _, keyed := w.criticalWrites.queue.store.(criticalInstanceRowsStore); keyed {
		write.instanceKeys = []store.InstanceParticipant{{Channel: w.instanceRowChannel(), RuntimeID: runtimeID}}
	}
	_, err := w.criticalWrites.submitWithRejection(write, func(result criticalPersistenceResult) error {
		if result.err == nil && w.instanceDirtyRuntimes[runtimeID] == version {
			delete(w.instanceDirtyRuntimes, runtimeID)
		}
		return result.err
	}, nil, func(criticalPersistenceResult) error {
		// No EXP was prepared. Keep the frozen result for the next attempt.
		return nil
	})
	return err
}

func (w *World) availableHellGateRecipient(uid string) *Player {
	if uid == "" {
		return nil
	}
	p := w.playersByCharacterUID[uid]
	if p == nil || !p.InWorld || p.Char == nil || p.Char.UID != uid || w.playersByID[p.ID] != p ||
		p.Account == nil || p.Session == nil || p.Session.IsClosed() ||
		!bindCriticalPlayer(p).current(w) || w.criticalPlayerReserved(p) || w.activeTradeOpponent(p) != nil {
		return nil
	}
	return p
}

func (w *World) hellGateGrants(inst *ItemInstance) ([]hellGateGrant, []model.HellGateRewardClaim) {
	if inst.State != hellGateRewardPending {
		members := hellGateRewardMembers(w, inst)
		grants := make([]hellGateGrant, 0, len(members))
		for _, member := range members {
			grants = append(grants, hellGateGrant{member, inst.Config.HellGate.RewardEXP})
		}
		return grants, nil
	}
	grants := make([]hellGateGrant, 0, len(inst.HellGatePendingRewards))
	var deferred []model.HellGateRewardClaim
	for _, claim := range inst.HellGatePendingRewards {
		p := w.availableHellGateRecipient(claim.CharacterUID)
		if p == nil {
			deferred = append(deferred, claim)
			continue
		}
		grants = append(grants, hellGateGrant{p, claim.EXP})
	}
	return grants, deferred
}

func prepareHellGateExperience(w *World, member *Player, reward uint32) (hellGateExperienceChange, error) {
	if w == nil || member == nil || member.Account == nil || member.Char == nil {
		return hellGateExperienceChange{}, errCriticalPersistenceIdentity
	}
	slot := int(member.CharSlot)
	if slot < 0 || slot >= len(member.Account.Chars) || member.Char != &member.Account.Chars[slot] {
		return hellGateExperienceChange{}, errCriticalPersistenceIdentity
	}
	if reward == 0 {
		return hellGateExperienceChange{}, errors.New("hell gate reward EXP must be positive")
	}
	proposal := accountStateSnapshot(member.Account)
	target := &proposal.Chars[slot]
	oldHP, oldMP := playerCurHP(target), playerCurMP(target)
	levels, _ := grantExp(target, reward)
	cytheraChanged := levels > 0 && updateCelestialCythera(target)
	w.recalcPlayer(target)
	// Completion grants EXP, not a resurrection or a mana refill.
	setPlayerCurHP(target, minU32(oldHP, playerMaxHP(target)))
	setPlayerCurMP(target, minU32(oldMP, playerMaxMP(target)))
	return hellGateExperienceChange{player: member, account: proposal, levels: levels, cytheraChanged: cytheraChanged}, nil
}

func publishHellGateExperience(w *World, changes []hellGateExperienceChange) {
	for _, change := range changes {
		p := change.player
		if p == nil || !p.InWorld || p.Session == nil || p.Session.IsClosed() || p.Char == nil {
			continue
		}
		w.syncPlayerVitals(p)
		w.updatePartyMember(p)
		if change.levels > 0 {
			p.Session.Send(playerScorePacket(p))
			w.syncPlayerChaos(p)
		}
		if change.cytheraChanged {
			p.Session.Send(wire.SendItem(p.ID, placeEquip, 1, p.Char.Equip[1]))
			w.refreshAppearance(p)
		}
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	}
}

func (w *World) hellGateRewardProposal(inst *ItemInstance, plan *criticalInstanceDeparture, now time.Time) error {
	if w == nil || w.criticalWrites == nil || inst == nil || plan == nil || w.shuttingDown {
		return errCriticalPersistenceIdentity
	}
	if w.criticalInstanceWholeReserved() || w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		return instanceConflict.busy()
	}
	if !hellGateVersion2(inst) {
		return errCriticalPersistenceIdentity
	}
	cfg, ok := hellGateInstance(inst)
	if !ok || (cfg.RewardEXP == 0 && inst.State != hellGateRewardPending) {
		return errors.New("hell gate reward EXP is not configured")
	}
	id := itemInstanceGameplaySpace(inst)
	if id == "" || w.itemInstances[id] != inst || inst.RewardGranted || !inst.ExitAt.IsZero() {
		return errCriticalPersistenceIdentity
	}
	proposed := plan.proposed.itemInstances[id]
	if proposed == nil || !proposed.RewardGranted || !proposed.ExitAt.Equal(now.Add(10*time.Second)) ||
		!proposed.ExitDeadline.Equal(proposed.ExitAt) {
		return errCriticalPersistenceIdentity
	}
	grants, deferred := w.hellGateGrants(inst)
	if len(deferred) > 0 && w.criticalInstanceRuntimeReserved("") {
		return instanceConflict.busy()
	}
	proposed.HellGatePendingRewards = nil
	plan.proposed.hellGateRewards = append(plan.proposed.hellGateRewards, deferred...)
	members := make([]*Player, 0, len(grants))
	changes := make([]hellGateExperienceChange, 0, len(grants))
	accountChanges := make(map[*Player]*model.Account, len(grants))
	seenAccounts := make(map[*model.Account]struct{}, len(grants))
	for _, grant := range grants {
		member := grant.player
		change, err := prepareHellGateExperience(w, member, grant.exp)
		if err != nil {
			return err
		}
		if _, duplicate := seenAccounts[member.Account]; duplicate {
			return errCriticalPersistenceIdentity
		}
		seenAccounts[member.Account] = struct{}{}
		members = append(members, member)
		changes = append(changes, change)
		accountChanges[member] = change.account
	}
	check := func() error {
		if w.shutdownErr != nil {
			return errCriticalPersistenceStopping
		}
		return plan.check(w)
	}
	if len(changes) == 0 {
		if err := check(); err != nil {
			return err
		}
		_, err := w.criticalWrites.submitWithRejection(criticalWrite{instances: plan.snapshot(), instanceKeys: plan.writeKeys(w)},
			func(result criticalPersistenceResult) error {
				if result.err != nil {
					return result.err
				}
				if err := check(); err != nil {
					return err
				}
				plan.install(w)
				return nil
			}, nil, func(criticalPersistenceResult) error { return check() })
		return err
	}
	apply := func() {
		for _, change := range changes {
			installAccountInPlace(change.player.Account, change.account)
		}
	}
	publish := func() { publishHellGateExperience(w, changes) }
	return w.queueCriticalInstanceRewardAccounts(members[0], members, accountChanges, plan, apply, publish, nil, nil)
}

// queueCriticalHellGateExperience prepares the configured EXP grant, honoring
// normal grantExp caps, and the ten-second exit grace as one detached
// account/instance transaction.
func (w *World) queueCriticalHellGateExperience(inst *ItemInstance, plan *criticalInstanceDeparture, now time.Time) error {
	return w.hellGateRewardProposal(inst, plan, now)
}

// grantHellGateExperience settles the reward through the synchronous adapter.
func (w *World) grantHellGateExperience(inst *ItemInstance, now time.Time) bool {
	if w == nil || w.criticalWrites != nil || inst == nil || w.shuttingDown || !hellGateVersion2(inst) {
		return false
	}
	if inst.RewardGranted {
		return true
	}
	cfg, ok := hellGateInstance(inst)
	if !ok || (cfg.RewardEXP == 0 && inst.State != hellGateRewardPending) {
		return false
	}
	id := itemInstanceGameplaySpace(inst)
	if id == "" || w.itemInstances[id] != inst || !inst.ExitAt.IsZero() {
		return false
	}
	grants, deferred := w.hellGateGrants(inst)
	changes := make([]hellGateExperienceChange, 0, len(grants))
	accounts := make([]*model.Account, 0, len(grants))
	seenAccounts := make(map[*model.Account]struct{}, len(grants))
	for _, grant := range grants {
		member := grant.player
		change, err := prepareHellGateExperience(w, member, grant.exp)
		if err != nil {
			return false
		}
		if _, duplicate := seenAccounts[member.Account]; duplicate {
			return false
		}
		seenAccounts[member.Account] = struct{}{}
		changes = append(changes, change)
		accounts = append(accounts, member.Account)
	}
	beforeAccounts := make(map[*model.Account]*model.Account, len(accounts))
	for _, account := range accounts {
		beforeAccounts[account] = accountStateSnapshot(account)
	}
	wasGranted, beforeExit, beforeDeadline := inst.RewardGranted, inst.ExitAt, inst.ExitDeadline
	beforePending, beforeRewards := inst.HellGatePendingRewards, w.hellGateRewards
	rollback := func() {
		for account, snapshot := range beforeAccounts {
			installAccountInPlace(account, snapshot)
		}
		inst.RewardGranted, inst.ExitAt, inst.ExitDeadline = wasGranted, beforeExit, beforeDeadline
		inst.HellGatePendingRewards, w.hellGateRewards = beforePending, beforeRewards
	}
	for _, change := range changes {
		if !installAccountInPlace(change.player.Account, change.account) {
			rollback()
			return false
		}
	}
	inst.RewardGranted = true
	inst.HellGatePendingRewards = nil
	w.hellGateRewards = append(w.hellGateRewards, deferred...)
	inst.ExitAt = now.Add(10 * time.Second)
	inst.ExitDeadline = inst.ExitAt
	return w.commitInstanceMutation("Hell Gate EXP reward", accounts, rollback,
		func() { publishHellGateExperience(w, changes) }, nil)
}

// Deliver one deferred claim to its character on the owning channel. The
// account update and receipt removal share a transaction.
func (w *World) deliverDeferredHellGateExperience(now time.Time) error {
	if len(w.hellGateRewards) == 0 || w.shuttingDown || w.criticalInstanceRuntimeReserved("") {
		return nil
	}
	for offset := range w.hellGateRewards {
		i := (w.hellGateTurn + offset) % len(w.hellGateRewards)
		claim := w.hellGateRewards[i]
		p := w.availableHellGateRecipient(claim.CharacterUID)
		if p == nil || p.hellGateRetry.waiting(claim.CharacterUID, now) {
			continue
		}
		w.hellGateTurn = (i + 1) % len(w.hellGateRewards)
		// Rotation selects a recipient. Pay their oldest pending claim first.
		claimIndex := i
		if earlier := slices.IndexFunc(w.hellGateRewards[:i], func(candidate model.HellGateRewardClaim) bool {
			return candidate.CharacterUID == claim.CharacterUID
		}); earlier >= 0 {
			claimIndex = earlier
			claim = w.hellGateRewards[earlier]
		}
		postpone := func() { p.hellGateRetry.postpone(claim.CharacterUID, w.now()) }
		change, err := prepareHellGateExperience(w, p, claim.EXP)
		if err != nil {
			postpone()
			return err
		}
		publish := func() {
			// Removal shifts the entry after i down one position.
			w.hellGateTurn = i
			p.hellGateRetry = claimRetry{}
			publishHellGateExperience(w, []hellGateExperienceChange{change})
		}
		next := slices.Delete(slices.Clone(w.hellGateRewards), claimIndex, claimIndex+1)
		if w.criticalWrites != nil {
			plan := &criticalInstanceDeparture{at: now, generation: w.criticalInstanceGeneration,
				before: cloneCriticalInstanceMembership(w), proposed: cloneCriticalInstanceMembership(w),
				originals: maps.Clone(w.itemInstances)}
			plan.proposed.hellGateRewards = next
			committed := false
			err := w.queueCriticalInstanceRewardAccounts(p, []*Player{p}, map[*Player]*model.Account{p: change.account},
				plan, func() { installAccountInPlace(p.Account, change.account); committed = true }, publish, func() {
					if !committed {
						postpone()
					}
				}, nil)
			if err != nil {
				postpone()
			}
			return err
		}
		if _, atomic := w.store.(instanceRuntimeTransactionStore); !atomic {
			return errors.New("store does not support atomic Hell Gate reward persistence")
		}
		before, beforeRewards := accountStateSnapshot(p.Account), w.hellGateRewards
		if !installAccountInPlace(p.Account, change.account) {
			return errCriticalPersistenceIdentity
		}
		w.hellGateRewards = next
		if !w.commitInstanceMutation("deferred Hell Gate EXP", []*model.Account{p.Account}, func() {
			installAccountInPlace(p.Account, before)
			w.hellGateRewards = beforeRewards
		}, publish, nil) {
			postpone()
		}
		return nil
	}
	return nil
}

type channelInstancePlan struct {
	world    *World
	plan     *criticalInstanceDeparture
	captured map[string]uint64
}

// hellGateClaimRetirement holds row-scoped plans that retire frozen and
// deferred Hell Gate claims and Rune Track claims for one deleted character
// UID in the same transaction as character deletion.
type hellGateClaimRetirement struct {
	uid   string
	plans []channelInstancePlan
	keys  []store.InstanceParticipant
}

func instanceKeysMatchChannel(keys []store.InstanceParticipant, channel byte) bool {
	for _, key := range keys {
		if key.Channel != channel {
			return false
		}
	}
	return true
}

func filterHellGateClaimsByUID(claims []model.HellGateRewardClaim, uid string) ([]model.HellGateRewardClaim, bool) {
	removed := false
	for _, claim := range claims {
		if strings.TrimSpace(claim.CharacterUID) == uid {
			removed = true
			break
		}
	}
	if !removed {
		return claims, false
	}
	kept := make([]model.HellGateRewardClaim, 0, len(claims))
	for _, claim := range claims {
		if strings.TrimSpace(claim.CharacterUID) != uid {
			kept = append(kept, claim)
		}
	}
	if len(kept) == 0 {
		kept = nil
	}
	return kept, true
}

func (w *World) planHellGateClaimRetirement(characterUID string) (*hellGateClaimRetirement, error) {
	uid := strings.TrimSpace(characterUID)
	if w == nil || uid == "" {
		return nil, nil
	}
	var retirement *hellGateClaimRetirement
	for _, cw := range w.channelWorlds() {
		if cw == nil {
			continue
		}
		var frozenRuntimes []string
		for id, inst := range cw.itemInstances {
			if inst == nil || len(inst.HellGatePendingRewards) == 0 {
				continue
			}
			for _, claim := range inst.HellGatePendingRewards {
				if strings.TrimSpace(claim.CharacterUID) == uid {
					frozenRuntimes = append(frozenRuntimes, id)
					break
				}
			}
		}
		hasDeferred := len(cw.runeTrackRewards[uid]) != 0
		for _, claim := range cw.hellGateRewards {
			if strings.TrimSpace(claim.CharacterUID) == uid {
				hasDeferred = true
				break
			}
		}
		if len(frozenRuntimes) == 0 && !hasDeferred {
			continue
		}
		if cw.criticalInstanceWholeReserved() {
			return nil, instanceConflict.busy()
		}
		for _, id := range frozenRuntimes {
			if cw.criticalInstanceRuntimeReserved(id) {
				return nil, instanceConflict.busy()
			}
		}
		if hasDeferred && cw.criticalInstanceRuntimeReserved("") {
			return nil, instanceConflict.busy()
		}
		plan := &criticalInstanceDeparture{
			at: cw.now(), generation: cw.criticalInstanceGeneration,
			before: cloneCriticalInstanceMembership(cw), proposed: cloneCriticalInstanceMembership(cw),
			originals: maps.Clone(cw.itemInstances),
		}
		for _, id := range frozenRuntimes {
			if inst := plan.proposed.itemInstances[id]; inst != nil {
				inst.HellGatePendingRewards, _ = filterHellGateClaimsByUID(inst.HellGatePendingRewards, uid)
			}
		}
		if hasDeferred {
			plan.proposed.hellGateRewards, _ = filterHellGateClaimsByUID(plan.proposed.hellGateRewards, uid)
			delete(plan.proposed.runeTrackRewards, uid)
		}
		keys := plan.writeKeys(cw)
		if len(keys) == 0 {
			continue
		}
		captured := make(map[string]uint64, len(keys))
		for _, key := range keys {
			if version, dirty := cw.instanceDirtyRuntimes[key.RuntimeID]; dirty {
				captured[key.RuntimeID] = version
			}
		}
		if retirement == nil {
			retirement = &hellGateClaimRetirement{uid: uid}
		}
		retirement.plans = append(retirement.plans, channelInstancePlan{world: cw, plan: plan, captured: captured})
		retirement.keys = append(retirement.keys, keys...)
	}
	if retirement == nil {
		return nil, nil
	}
	slices.SortFunc(retirement.keys, func(a, b store.InstanceParticipant) int {
		if a.Channel != b.Channel {
			return int(a.Channel) - int(b.Channel)
		}
		return strings.Compare(a.RuntimeID, b.RuntimeID)
	})
	return retirement, nil
}

func (r *hellGateClaimRetirement) check() error {
	if r == nil {
		return nil
	}
	for _, entry := range r.plans {
		if err := entry.plan.check(entry.world); err != nil {
			return err
		}
	}
	return nil
}

func (r *hellGateClaimRetirement) install() {
	if r == nil {
		return
	}
	for _, entry := range r.plans {
		entry.plan.install(entry.world)
		delete(entry.world.runeTrackRewards, r.uid)
		entry.world.clearInstanceDirt(entry.captured)
	}
}

func (r *hellGateClaimRetirement) snapshot(w *World) *model.InstanceStateSnapshot {
	if r == nil || len(r.plans) == 0 {
		return nil
	}
	if w == nil || w.cluster == nil || (len(r.plans) == 1 && r.plans[0].world == w) {
		return r.plans[0].plan.snapshot()
	}
	root := model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	if w.cluster.instances != nil {
		root = *w.cluster.instances
	}
	channels := maps.Clone(root.Channels)
	for _, entry := range r.plans {
		ch := entry.world.instanceRowChannel()
		local := entry.plan.snapshot()
		if ch == 1 {
			root = *local
		} else {
			if channels == nil {
				channels = make(map[byte]*model.InstanceStateSnapshot)
			}
			channels[ch] = local
		}
	}
	root.Channels = channels
	return &root
}

func (w *World) commitSyncCharacterDeletionWithInstances(account *model.Account, uid string, retirement *hellGateClaimRetirement) error {
	if err := w.syncPersistenceAllowed("character deletion and Hell Gate claims"); err != nil {
		return err
	}
	if conflict := w.criticalAccountStateConflict(account); conflict != noConflict {
		return conflict.busy()
	}
	if uid != "" && w.criticalCharacterReserved(uid) {
		return characterConflict.busy()
	}
	for _, entry := range retirement.plans {
		if entry.world.criticalInstanceWholeReserved() {
			return instanceConflict.busy()
		}
		for _, key := range retirement.keys {
			if key.Channel == entry.world.instanceRowChannel() &&
				entry.world.criticalInstanceRuntimeReserved(key.RuntimeID) {
				return instanceConflict.busy()
			}
		}
	}
	snapshot := retirement.snapshot(w)
	if w.cluster == nil || (len(retirement.plans) == 1 && retirement.plans[0].world == w) {
		snapshot = w.persistedChannelInstances(snapshot)
	} else {
		snapshot = snapshot.Clone()
	}
	accSnapshot := accountPersistenceSnapshot(account)
	w.stampDirectEconomy(accSnapshot, uid, economyOf("character deletion"))
	keyedCommit := false
	switch backend := w.store.(type) {
	case criticalGameStateRowsStore:
		if err := backend.SaveCriticalGameStateRows(nil, nil, snapshot, retirement.keys, uid, nil, accSnapshot); err != nil {
			return err
		}
		keyedCommit = true
	case criticalGameStateStore:
		if err := backend.SaveCriticalGameState(nil, snapshot, uid, nil, accSnapshot); err != nil {
			return err
		}
	case criticalInstanceRowsStore:
		if _, hasSidecar := w.store.(charStateStore); hasSidecar && uid != "" {
			return errors.New("store does not support atomic character deletion with Hell Gate claims and character state")
		}
		if err := backend.SaveCriticalInstanceRows(snapshot, retirement.keys, accSnapshot); err != nil {
			return err
		}
		keyedCommit = true
	case criticalInstanceStore:
		if _, hasSidecar := w.store.(charStateStore); hasSidecar && uid != "" {
			return errors.New("store does not support atomic character deletion with Hell Gate claims and character state")
		}
		if err := backend.SaveCriticalInstanceState(snapshot, accSnapshot); err != nil {
			return err
		}
	case instanceRuntimeTransactionStore:
		if err := backend.SaveGameStateWithInstanceState(nil, snapshot, accSnapshot); err != nil {
			return err
		}
		if stateStore, ok := w.store.(charStateStore); ok && uid != "" {
			if err := stateStore.SaveCharState(uid, nil); err != nil {
				log.Printf("failed to clear deleted character %q charstate: %v", uid, err)
			}
		}
	default:
		return errors.New("store does not support atomic character deletion with Hell Gate claims")
	}
	if keyedCommit {
		w.mergeCommittedChannelInstances(snapshot, retirement.keys)
	} else {
		w.committedChannelInstances(snapshot)
	}
	retirement.install()
	refreshArchMortalLevel(account)
	return nil
}
