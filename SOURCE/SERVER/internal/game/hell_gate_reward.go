package game

import (
	"errors"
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
	p := w.playersByCharacterUID[uid]
	if p == nil || !p.InWorld || p.Char == nil || p.Char.UID != uid || w.playersByID[p.ID] != p ||
		p.Account == nil || p.Session == nil || p.Session.IsClosed() ||
		!bindCriticalPlayer(p).current(w) || w.criticalPlayerReserved(p) || p.Trade != nil {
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
		return errCriticalPersistenceBusy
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
	for i, claim := range w.hellGateRewards {
		p := w.availableHellGateRecipient(claim.CharacterUID)
		if p == nil {
			continue
		}
		change, err := prepareHellGateExperience(w, p, claim.EXP)
		if err != nil {
			return err
		}
		publish := func() { publishHellGateExperience(w, []hellGateExperienceChange{change}) }
		next := slices.Delete(slices.Clone(w.hellGateRewards), i, i+1)
		if w.criticalWrites != nil {
			plan := &criticalInstanceDeparture{at: now, generation: w.criticalInstanceGeneration,
				before: cloneCriticalInstanceMembership(w), proposed: cloneCriticalInstanceMembership(w),
				originals: maps.Clone(w.itemInstances)}
			plan.proposed.hellGateRewards = next
			return w.queueCriticalInstanceRewardAccounts(p, []*Player{p}, map[*Player]*model.Account{p: change.account},
				plan, func() { installAccountInPlace(p.Account, change.account) }, publish, nil, nil)
		}
		if _, atomic := w.store.(instanceRuntimeTransactionStore); !atomic {
			return errors.New("store does not support atomic Hell Gate reward persistence")
		}
		before, beforeRewards := accountStateSnapshot(p.Account), w.hellGateRewards
		if !installAccountInPlace(p.Account, change.account) {
			return errCriticalPersistenceIdentity
		}
		w.hellGateRewards = next
		w.commitInstanceMutation("deferred Hell Gate EXP", []*model.Account{p.Account}, func() {
			installAccountInPlace(p.Account, before)
			w.hellGateRewards = beforeRewards
		}, publish, nil)
		return nil
	}
	return nil
}
