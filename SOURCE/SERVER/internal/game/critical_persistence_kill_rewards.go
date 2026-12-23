package game

import (
	"log"
	"reflect"
	"slices"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// killRewardParticipants maps every account in a kill batch to its live,
// authenticated player. Persistence ownership is per account, so a batch that
// names an account without a current player cannot be admitted.
func (w *World) killRewardParticipants(plans []*killRewardPlan, accounts []*model.Account) ([]*Player, bool) {
	candidates := make(map[*model.Account]*Player, len(accounts))
	add := func(player *Player) {
		if player != nil && player.Account != nil && candidates[player.Account] == nil {
			candidates[player.Account] = player
		}
	}
	for _, plan := range plans {
		if plan == nil {
			continue
		}
		add(plan.killer)
		for _, share := range plan.shares {
			add(share.player)
		}
		for _, snapshot := range plan.snapshots {
			add(snapshot.player)
		}
	}
	participants := make([]*Player, 0, len(accounts))
	for _, account := range accounts {
		player := candidates[account]
		if player == nil {
			for _, live := range w.players {
				if live != nil && live.Account == account {
					player = live
					break
				}
			}
		}
		if player == nil || player.Char == nil {
			return nil, false
		}
		participants = append(participants, player)
	}
	return participants, true
}

// kefraDefeatProposal applies a player Kefra defeat to a detached registry.
// The live registry changes only after the combined transaction commits.
func (w *World) kefraDefeatProposal(plans []*killRewardPlan) (*killRewardPlan, *criticalGuildPlan, uint16) {
	if w.guilds == nil || w.kefraDefeated() {
		return nil, nil, 0
	}
	for _, plan := range plans {
		if plan == nil || !isKefraBoss(plan.mob) {
			continue
		}
		registry := w.guilds
		retained, proposed := w.criticalGuildSnapshot(), w.criticalGuildSnapshot()
		state := model.KefraState{Defeated: true, DefeatedAt: w.now()}
		var guildID uint16
		var killerName string
		if plan.killer != nil && plan.killer.Char != nil {
			killerName = plan.killer.Char.Name
			if guild, _ := w.guildOf(plan.killer.Char); guild != nil {
				guildID = guild.ID
				state.Guild = guild.ID
				if detached := proposed.FindByID(guild.ID); detached != nil {
					if err := detached.AddFame(kefraGuildFame); err != nil {
						log.Printf("kefra: guild %d fame not credited: %v", guild.ID, err)
					}
				}
			}
		}
		proposed.Wars.Kefra = state
		proposed = proposed.Clone()
		guildPlan := newCriticalGuildPlan(registry, retained, proposed, w.criticalGuildRowsSupported())
		if guildID != 0 {
			guildPlan.readGuild(guildID)
		} else if killerName != "" {
			guildPlan.requireNoGuild(killerName)
		}
		return plan, guildPlan, guildID
	}
	return nil, nil, 0
}

// resurrectPendingKillMobs reverses unpublished deaths after a kill batch was
// not admitted or its transaction was certified as rejected.
func (w *World) resurrectPendingKillMobs(plans []*killRewardPlan) {
	for i := len(plans) - 1; i >= 0; i-- {
		plan := plans[i]
		if plan == nil {
			continue
		}
		for _, drop := range plan.drops {
			w.settleGlobalDrop(drop.globalDrop, false)
		}
		m := plan.mob
		if m == nil {
			continue
		}
		m.pendingDefeat = false
		if event := w.corruptedCrystal; event != nil && m.crystalRole != crystalNone {
			if _, retired := event.retired[m]; retired {
				delete(event.retired, m)
				w.publishMobRemoval(m)
				w.removeMobInstance(m)
				continue
			}
		}
		if m.colosseumRetiring {
			w.retireColosseumMob(m)
			continue
		}
		if m.bossAddRetiring {
			w.despawnBossAdd(m)
			continue
		}
		m.Dead = false
		m.HP = plan.mobHPBeforeDeath
		w.schedulePoison(m)
		if boss := w.bossFor(m.ID); boss != nil {
			boss.pendingKill = false
		}
		if m.Def != nil && m.Def.Score != nil {
			if m.HP > m.Def.Score.MaxHP {
				m.HP = m.Def.Score.MaxHP
			}
			w.sendToMobViewProtocol(m, func(*Player) []byte {
				return wire.MobHpMp(m.ID, m.HP, m.Def.Score.MaxHP, m.Def.Score.MaxMP, m.Def.Score.MaxMP)
			})
			w.publishRegisteredMobSpawn(m)
		}
	}
}

// restoreKillCharacters returns every planned receiver to its pre-kill
// character. Plans snapshot before their own mutation, so reverse order ends
// at the earliest image even when one player appears in several plans.
func restoreKillCharacters(plans []*killRewardPlan) {
	for i := len(plans) - 1; i >= 0; i-- {
		if plans[i] == nil {
			continue
		}
		for _, snapshot := range plans[i].snapshots {
			if snapshot.player != nil && snapshot.player.Char != nil {
				*snapshot.player.Char = cloneCharacterState(&snapshot.char)
			}
		}
	}
}

// queueCriticalKillRewards persists a planned kill batch without blocking
// World. planMobKill has already mutated live receivers; this function takes
// those post-kill accounts as the detached proposal, restores live state, and
// keeps each mob dead but unpublished. Rewards, deaths, drops, generator and
// boss/instance progression become visible only after acknowledgement.
func (w *World) queueCriticalKillRewards(p *Player, plans []*killRewardPlan, accounts []*model.Account,
	operation string, pvp *pvpKillMutation) bool {
	participants, ok := w.killRewardParticipants(plans, accounts)
	var proposals []*model.Account
	if ok {
		proposals = make([]*model.Account, len(participants))
		for i, participant := range participants {
			proposals[i] = accountStateSnapshot(participant.Account)
		}
	}
	kefraPlan, guildPlan, kefraGuildID := w.kefraDefeatProposal(plans)
	restoreKillCharacters(plans)
	if pvp != nil {
		// The action stages PvP deaths before planning mob rewards. Restore the
		// overlapping caster in reverse order.
		w.restoreCriticalPreimages(pvp.images)
	}
	reject := func(err error) bool {
		w.resurrectPendingKillMobs(plans)
		if pvp != nil {
			pvp.reject()
		}
		log.Printf("persist %s: admission rejected: %v", operation, err)
		return false
	}
	if !ok {
		return reject(errCriticalPersistenceIdentity)
	}
	if pvp != nil {
		for _, image := range pvp.images {
			if conflict := w.criticalTradeConflict(image.player); conflict != noConflict {
				return reject(conflict.busy())
			}
		}
	}
	before := make([]*model.Account, len(participants))
	for i, participant := range participants {
		before[i] = accountStateSnapshot(participant.Account)
	}
	// Commit one-shot progress with its account rewards. The restored instance
	// must not reopen a Water clear, Nightmare boss or rewarded Magic wave.
	at, instanceGeneration := w.now(), w.criticalInstanceGeneration
	var instanceBefore, instanceProposal *model.InstanceStateSnapshot
	var retainedRooms, instanceKeys []store.InstanceParticipant
	var outcomeRooms map[string]*ItemInstance
	var outcomeTimes map[string]time.Time
	retainOutcome := func(id string, inst *ItemInstance, hitAt time.Time) {
		if outcomeRooms == nil {
			outcomeRooms = make(map[string]*ItemInstance)
			outcomeTimes = make(map[string]time.Time)
		}
		outcomeRooms[id] = inst
		outcomeTimes[id] = laterInstanceTime(outcomeTimes[id], hitAt)
	}
	var waterClears map[string]time.Time
	var activeClocks map[string]model.PrivateInstanceClock
	var spentMagicWaves map[string]bool
	var waterKills map[*ItemInstance]int
	var outcomeKeys []store.InstanceParticipant
	var outcomeFilter map[string]uint64
	for _, plan := range plans {
		if plan == nil || plan.mob == nil {
			continue
		}
		inst := w.instanceForMob(plan.mob)
		room := plan.room
		if room == nil {
			room = plan.runeTrack.room
		}
		if room != nil {
			key := store.InstanceParticipant{Channel: w.instanceRowChannel(), RuntimeID: room.RuntimeID}
			if !slices.Contains(retainedRooms, key) {
				retainedRooms = append(retainedRooms, key)
			}
		}
		if plan.room != nil && plan.room.PrivateClock.OperationID != "" {
			if _, present := w.instanceRuntimeSnapshotAt(plan.room.RuntimeID, plan.room, plan.diedAt); present {
				switch {
				case isMagicChamberInstance(plan.room):
					if spentMagicWaves == nil {
						spentMagicWaves = make(map[string]bool)
					}
					spentMagicWaves[plan.room.RuntimeID] = true
					retainOutcome(plan.room.RuntimeID, plan.room, plan.diedAt)
				case plan.room.clockUnrecorded:
					if activeClocks == nil {
						activeClocks = make(map[string]model.PrivateInstanceClock)
					}
					activeClocks[plan.room.RuntimeID] = plan.room.PrivateClock
					retainOutcome(plan.room.RuntimeID, plan.room, plan.diedAt)
				}
			}
		}
		if isDurablePrivateWaterInstance(plan.room) {
			if waterKills == nil {
				waterKills = make(map[*ItemInstance]int)
			}
			waterKills[plan.room]++
		}
		if !scheduledNightmare(inst) || inst.NightmareBossID != plan.mob.ID || !inst.NightmareBossSpawned {
			continue
		}
		runtimeID := itemInstanceGameplaySpace(inst)
		_, tracked := inst.MobIDs[plan.mob.ID]
		if runtimeID == "" || plan.mob.InstanceID != runtimeID || !tracked ||
			w.itemInstances[runtimeID] != inst || !w.mobCombatOpenAt(plan.mob, plan.diedAt) {
			return reject(errCriticalPersistenceIdentity)
		}
		if existing, seen := outcomeRooms[runtimeID]; seen {
			if existing != inst {
				return reject(errCriticalPersistenceIdentity)
			}
			continue
		}
		retainOutcome(runtimeID, inst, plan.diedAt)
		key := store.InstanceParticipant{Channel: w.instanceRowChannel(), RuntimeID: runtimeID}
		if !slices.Contains(outcomeKeys, key) {
			outcomeKeys = append(outcomeKeys, key)
		}
	}
	for _, plan := range plans {
		if plan == nil || plan.room == nil {
			continue
		}
		inst := plan.room
		count := waterKills[inst]
		if count == 0 || count != inst.Remaining || count != len(inst.MobIDs) || !instanceCompletesOnClear(inst) {
			continue
		}
		stages := instanceStages(&inst.Config)
		if inst.CurrentStage < 0 || inst.CurrentStage != len(stages)-1 ||
			len(stages[inst.CurrentStage].CompletionSpawns) != 0 && !inst.BossSpawned {
			continue
		}
		if _, exists := w.instanceRuntimeSnapshotAt(inst.RuntimeID, inst, plan.diedAt); !exists {
			continue
		}
		if waterClears == nil {
			waterClears = make(map[string]time.Time)
		}
		waterClears[inst.RuntimeID] = laterInstanceTime(waterClears[inst.RuntimeID], plan.diedAt)
		retainOutcome(inst.RuntimeID, inst, plan.diedAt)
	}
	if len(outcomeRooms) > 0 {
		if guildPlan == nil && w.criticalWrites != nil {
			if _, rows := w.criticalWrites.queue.store.(criticalInstanceRowsStore); rows {
				outcomeFilter = make(map[string]uint64, len(outcomeRooms))
				for runtimeID := range outcomeRooms {
					outcomeFilter[runtimeID] = 1
				}
				instanceKeys = slices.Clone(outcomeKeys)
				for _, key := range retainedRooms {
					if !slices.Contains(instanceKeys, key) {
						instanceKeys = append(instanceKeys, key)
					}
					outcomeFilter[key.RuntimeID] = 1
				}
			}
		}
		instanceBefore = w.instanceRowsSnapshotForActions(at, outcomeFilter, outcomeTimes)
		instanceProposal = instanceBefore.Clone()
		marked := make(map[string]struct{}, len(outcomeRooms))
		for index := range instanceProposal.Instances {
			saved := &instanceProposal.Instances[index]
			if _, ok := outcomeRooms[saved.RuntimeID]; ok {
				if clear, water := waterClears[saved.RuntimeID]; water {
					saved.ClearedAt = clear
				} else if scheduledNightmare(outcomeRooms[saved.RuntimeID]) {
					saved.NightmareBossKilled = true
				}
				marked[saved.RuntimeID] = struct{}{}
			}
		}
		if len(marked) != len(outcomeRooms) {
			return reject(errCriticalPersistenceIdentity)
		}
		instanceProposal.Instances = slices.DeleteFunc(instanceProposal.Instances, func(saved model.InstanceRuntimeState) bool {
			return spentMagicWaves[saved.RuntimeID]
		})
	}
	check := func() error {
		if instanceProposal != nil {
			if (outcomeFilter == nil && w.criticalInstanceGeneration != instanceGeneration) ||
				!reflect.DeepEqual(w.instanceRowsSnapshotForActions(at, outcomeFilter, outcomeTimes), instanceBefore) {
				return errCriticalPersistenceIdentity
			}
			for runtimeID, inst := range outcomeRooms {
				if w.itemInstances[runtimeID] != inst {
					return errCriticalPersistenceIdentity
				}
			}
		}
		for i, participant := range participants {
			if !reflect.DeepEqual(accountStateSnapshot(participant.Account), before[i]) {
				return errCriticalPersistenceIdentity
			}
		}
		if guildPlan != nil && !guildPlan.unchanged(w) {
			return errCriticalPersistenceIdentity
		}
		for _, plan := range plans {
			if plan != nil && plan.mob != nil && (!plan.mob.Dead || w.mobsByID[plan.mob.ID] != plan.mob) {
				return errCriticalPersistenceIdentity
			}
			if plan != nil && plan.room != nil {
				if w.instanceForMob(plan.mob) != plan.room {
					return errCriticalPersistenceIdentity
				}
				if _, tracked := plan.room.MobIDs[plan.mob.ID]; !tracked {
					return errCriticalPersistenceIdentity
				}
			}
			if plan != nil && plan.runeTrack.room != nil {
				room := plan.runeTrack.room
				if w.itemInstances[room.RuntimeID] != room || room.RuneTrack == nil ||
					room.RuneTrack.Generators[plan.mob.ID] != plan.runeTrack.label {
					return errCriticalPersistenceIdentity
				}
			}
		}
		return nil
	}
	var guildProposal *model.GuildRegistry
	var guildKeys []store.GuildParticipant
	if guildPlan != nil {
		guildProposal, guildKeys = guildPlan.proposed, guildPlan.keys()
	}
	write := criticalWrite{accounts: proposals, guilds: guildProposal, guildKeys: guildKeys, instances: instanceProposal, instanceKeys: instanceKeys,
		economy: economy(model.EconomyReasonKill, operation)}
	if pvp != nil && len(plans) == 0 {
		write.economy.Reason = model.EconomyReasonPvP
	}
	if instanceProposal == nil {
		// The room is process-local. Retain its entities without writing an
		// instance row alongside the accounts. Nightmare writes its own row.
		write.instanceKeys = retainedRooms
	}
	id, err := w.submitCriticalSharedWriteWithRejection(write, participants,
		func(criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			for i, participant := range participants {
				participant.Account.Chars[participant.CharSlot] = proposals[i].Chars[participant.CharSlot]
			}
			if guildPlan != nil {
				guildPlan.install(w)
			}
			for id, clock := range activeClocks {
				if room := outcomeRooms[id]; room.PrivateClock == clock {
					room.clockUnrecorded = false
				}
			}
			for id := range spentMagicWaves {
				room := outcomeRooms[id]
				room.PrivateClock = model.PrivateInstanceClock{}
				room.clockUnrecorded = false
			}
			return nil
		}, func(criticalPersistenceResult) error {
			if pvp != nil {
				pvp.publish()
			}
			var noSpaceNotified map[*Player]struct{}
			if len(plans) > 1 {
				noSpaceNotified = make(map[*Player]struct{})
			}
			for _, plan := range plans {
				w.finalizeKillRewardWithDropNotice(plan, true, len(plans) == 1, noSpaceNotified)
				w.respawnKefraGuard(plan.mob)
			}
			if kefraPlan != nil {
				w.announceKefraDefeat(kefraPlan.killer, w.guilds.FindByID(kefraGuildID))
			}
			if len(plans) > 1 {
				w.publishKillBatchPlayerState(plans)
			}
			if len(plans) > 1 && p != nil && p.Session != nil {
				w.gameplayLogf("batch", "[#%d] multi-target batch saved (%d deaths, %d account(s))",
					p.Session.ID, len(plans), len(participants))
			}
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			w.resurrectPendingKillMobs(plans)
			if pvp != nil {
				pvp.reject()
			}
			log.Printf("persist %s: certified rejection: %v", operation, result.err)
			return nil
		})
	if err != nil {
		return reject(err)
	}
	continuation := w.criticalWrites.continuations[id]
	for _, plan := range plans {
		if boss := w.bossFor(plan.mob.ID); boss != nil {
			boss.pendingKill = true
		}
		for _, drop := range plan.drops {
			if drop.globalDrop != nil {
				continuation.globalDrops = append(continuation.globalDrops, drop.globalDrop)
			}
		}
	}
	return true
}
