package game

import (
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// killRewardPlan is an unpublished mutation. The World may aggregate several
// plans (multi-target skills/DoT), persist all affected accounts once, and only
// then emit death/reward packets.
type killRewardPlan struct {
	killer             *Player
	mob                *Mob
	calculatedDamage   uint32
	appliedDamage      uint32
	shares             []partyExpShare
	accounts           []*model.Account
	snapshots          []killPlayerSnapshot
	progressByPlayer   map[*Player]clientExperienceState
	leveledUp          map[*Player]bool
	holdPenaltyChanged map[*Player]bool
	cytheraChanged     map[*Player]bool
	mountUpdates       []mountHuntUpdate
	mysticLandProgress bool
	drops              []plannedDrop
	gold               uint32
	coinCredited       bool
	killerLevels       int
	killerReward       uint32
	bossState          *bossSpawnState
	generator          *generState
	mobHPBeforeDeath   uint32
	lifeDrained        bool
	diedAt             time.Time
	room               *ItemInstance
	runeTrack          runeTrackKill
}

type clientExperienceState struct {
	exp  uint32
	hold uint32
}

type killPlayerSnapshot struct {
	player *Player
	char   model.Char
}

func (w *World) killMobState(p *Player, m *Mob, calculatedDamage, appliedDamage uint32) {
	w.killMobStateAt(p, m, calculatedDamage, appliedDamage, w.now())
}

func (w *World) killMobStateAt(p *Player, m *Mob, calculatedDamage, appliedDamage uint32, now time.Time) {
	if p == nil || p.Char == nil {
		w.killMobWithoutPlayerAt(m, now)
		return
	}
	plan := w.planMobKillAt(p, m, calculatedDamage, appliedDamage, now)
	if plan == nil {
		return
	}
	w.commitKillRewardBatch(p, []*killRewardPlan{plan}, plan.accounts, "mob death")
}

func (w *World) killMobWithoutPlayer(m *Mob) {
	w.killMobWithoutPlayerAt(m, w.now())
}

func (w *World) killMobWithoutPlayerAt(m *Mob, now time.Time) {
	if m == nil || m.Dead || w.criticalGuildMobReserved(m) || !w.mobCombatOpenAt(m, now) {
		return
	}
	if isThornWall(m) || isCombatSummon(m) {
		w.destroyPlayerSummon(m, 0)
		return
	}
	if w.criticalWrites != nil && isKefraBoss(m) && !w.kefraDefeated() {
		if err := w.queueKefraDeathWithoutPlayer(m); err != nil && !w.criticalGuildReserved() {
			m.HP = max(1, m.HP)
			log.Printf("Kefra death admission: %v", err)
		}
		return
	}
	m.Dead = true
	w.publishMobDeath(m, 0, nil)
	w.notifyBossAddDied(m.ID)
	w.finishBossMobKilled(m, false)
	delete(w.poisonDeadlines, m)
	w.UnregisterBoss(m.ID)
	w.onRuneTrackKill(nil, m, now)
	w.onItemInstanceMobKilled(m, now)
	w.onKefraKilled(nil, m)
	if g := w.mobGenerator(m); g != nil && g.current > 0 {
		g.current--
		w.scheduleGeneratorRespawn(g, m, now)
	}
	w.removeMobInstance(m)
	w.onCrystalMobKilled(m, false, now)
	w.respawnKefraGuard(m)
}

func (w *World) planMobKill(p *Player, m *Mob, calculatedDamage, appliedDamage uint32) *killRewardPlan {
	return w.planMobKillAt(p, m, calculatedDamage, appliedDamage, w.now())
}

func (w *World) planMobKillAt(p *Player, m *Mob, calculatedDamage, appliedDamage uint32, now time.Time) *killRewardPlan {
	if p == nil || p.Char == nil || m == nil || m.Dead || m.Def == nil || !w.mobCombatOpenAt(m, now) {
		return nil
	}
	if m.noatumActor != 0 {
		w.defeatNoatumActor(p, m, appliedDamage)
		return nil
	}
	if m.GuildWarTower {
		w.captureWarTower(p, m, appliedDamage)
		return nil // isolated guild transaction: no ordinary EXP, loot or quest progress
	}
	if isThornWall(m) || isCombatSummon(m) {
		w.destroyPlayerSummon(m, p.ID)
		return nil // a player summon: no EXP, loot, quest or instance progress
	}
	baseReward := scaledMobExperience(m.Def.ExpReward, w.gameplay)
	baseReward = w.nightmareExperience(m, baseReward)
	shares := w.partyKillRewardShares(p, m, baseReward, w.gameplay.PartyEXPBonusPercent)
	plan := &killRewardPlan{
		killer: p, mob: m, calculatedDamage: calculatedDamage, appliedDamage: appliedDamage, diedAt: now,
		shares: shares, accounts: uniqueKillAccounts(p, shares),
		progressByPlayer:   make(map[*Player]clientExperienceState, len(shares)),
		leveledUp:          make(map[*Player]bool, len(shares)),
		holdPenaltyChanged: make(map[*Player]bool, len(shares)),
		cytheraChanged:     make(map[*Player]bool, len(shares)),
	}
	if inst := w.instanceForMob(m); isDurablePrivateWaterInstance(inst) || isMagicChamberInstance(inst) {
		plan.room = inst
	}
	plan.mobHPBeforeDeath = m.HP
	plan.runeTrack = w.captureRuneTrackKill(p, m, plan.diedAt)
	if plan.mobHPBeforeDeath == 0 {
		// Normal callers reach this function after applying the lethal hit. Keep
		// the exact amount removed so a failed durable commit can restore the
		// encounter instead of advancing an instance without its reward state.
		plan.mobHPBeforeDeath = appliedDamage
	}
	seen := make(map[*Player]struct{}, len(shares)+1)
	for _, player := range append([]*Player{p}, playersFromShares(shares)...) {
		if player == nil || player.Char == nil {
			continue
		}
		if _, duplicate := seen[player]; duplicate {
			continue
		}
		seen[player] = struct{}{}
		plan.snapshots = append(plan.snapshots, killPlayerSnapshot{
			player: player, char: cloneCharacterState(player.Char),
		})
	}

	m.Dead = true
	m.pendingDefeat = true
	plan.mysticLandProgress = w.advanceMysticLand(p, m)
	for _, share := range shares {
		receiver := share.player
		oldHP, oldMP := playerCurHP(receiver.Char), playerCurMP(receiver.Char)
		wasHoldPenalized := heldExperiencePenaltyActive(receiver.Char)
		combatReward := w.mobKillExperienceForReceiver(p.Char, receiver.Char, share.reward)
		levels, appliedEXP := grantCombatExp(receiver.Char, combatReward)
		if levels > 0 && updateCelestialCythera(receiver.Char) {
			plan.cytheraChanged[receiver] = true
		}
		w.recalcPlayer(receiver.Char)
		if oldHP > 0 {
			setPlayerCurHP(receiver.Char, minU32(oldHP, playerMaxHP(receiver.Char)))
		}
		if oldMP > 0 {
			setPlayerCurMP(receiver.Char, minU32(oldMP, playerMaxMP(receiver.Char)))
		}
		plan.progressByPlayer[receiver] = clientExperienceState{
			exp: receiver.Char.Exp, hold: receiver.Char.Hold,
		}
		plan.leveledUp[receiver] = levels > 0
		plan.holdPenaltyChanged[receiver] = wasHoldPenalized != heldExperiencePenaltyActive(receiver.Char)
		plan.mountUpdates = append(plan.mountUpdates, w.applyMountHuntExp(receiver, m))
		if receiver == p {
			plan.killerLevels, plan.killerReward = levels, appliedEXP
		}
	}
	if p.Party != nil {
		for _, member := range p.Party.Members {
			if member != nil && member.Char != nil {
				plan.progressByPlayer[member] = clientExperienceState{
					exp: member.Char.Exp, hold: member.Char.Hold,
				}
			}
		}
	}
	// Include the heal in the existing kill snapshot and durable proposal.
	plan.lifeDrained = applyHuntressLifeDrain(p.Char, m)
	plan.bossState = w.bossSpawnStateForMob(m.ID)
	// Leveling-instance kills are EXP-only, including events and boss loot.
	// Skip planning entirely: planners can mutate inventory or reserve event drops.
	if m.crystalRole == crystalNone && !expOnlyInstance(w.instanceForMob(m)) {
		beforeCoins := p.Char.Gold
		plan.drops = append(plan.drops, w.planMobDrops(p, m)...)
		plan.coinCredited = p.Char.Gold != beforeCoins
		plan.drops = append(plan.drops, w.planGlobalDrop(p, m)...)
		plan.gold = w.rollMobGold(p, m)
		if plan.bossState != nil {
			plan.drops = append(plan.drops, w.planBossDrops(p, m, plan.bossState)...)
		}
	}
	if g := w.mobGenerator(m); g != nil && g.current > 0 {
		plan.generator = g
	}
	return plan
}

// mobGenerator returns the generator entry of a world mob. Mobs spawned by
// spawnGroup carry it; the index lookup remains only for mobs built without it.
func (w *World) mobGenerator(m *Mob) *generState {
	if m == nil || m.InstanceID != "" {
		return nil
	}
	if m.generator != nil {
		return m.generator
	}
	if m.GenerIndex < 0 {
		return nil
	}
	if slot, ok := w.generatorByIndex[m.GenerIndex]; ok && slot >= 0 && slot < len(w.generators) {
		return &w.generators[slot]
	}
	return nil
}

func playersFromShares(shares []partyExpShare) []*Player {
	players := make([]*Player, 0, len(shares))
	for _, share := range shares {
		players = append(players, share.player)
	}
	return players
}

func (w *World) bossSpawnStateForMob(id uint16) *bossSpawnState {
	for _, state := range w.bossSpawns {
		if state != nil && state.mobID == id {
			return state
		}
	}
	return nil
}

func uniqueAccounts(accounts ...*model.Account) []*model.Account {
	result := make([]*model.Account, 0, len(accounts))
	seen := make(map[*model.Account]struct{}, len(accounts))
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if _, duplicate := seen[account]; duplicate {
			continue
		}
		seen[account] = struct{}{}
		result = append(result, account)
	}
	return result
}

func killPlanAccounts(plans []*killRewardPlan, supplied []*model.Account) []*model.Account {
	accounts := append([]*model.Account(nil), supplied...)
	for _, plan := range plans {
		if plan != nil {
			accounts = append(accounts, plan.accounts...)
		}
	}
	return uniqueAccounts(accounts...)
}

func (w *World) commitKillRewardBatch(p *Player, plans []*killRewardPlan,
	accounts []*model.Account, operation string) bool {
	return w.commitCombatKillBatch(p, plans, accounts, operation, nil)
}

func (w *World) commitCombatKillBatch(p *Player, plans []*killRewardPlan,
	accounts []*model.Account, operation string, pvp *pvpKillMutation) bool {
	if len(plans) == 0 {
		w.commitPvPKillMutation(pvp)
		return true
	}
	if pvp != nil {
		accounts = append(accounts, pvp.accounts...)
	}
	accounts = killPlanAccounts(plans, accounts)
	if w.criticalWrites != nil {
		return w.queueCriticalKillRewards(p, plans, accounts, operation, pvp)
	}
	// A Kefra kill commits his defeat and the guild fame in the same
	// transaction as the kill rewards: either all of it is durable or the kill
	// rolls back and Kefra comes back to life.
	kefraPlan, kefraGuild, undoKefra := w.stageKefraKill(plans)
	var err error
	if undoKefra != nil {
		err = w.saveGuildState(accounts...)
	} else {
		err = w.saveAccountsAtomic(accounts...)
	}
	if err != nil {
		if undoKefra != nil {
			undoKefra()
		}
		for i := len(plans) - 1; i >= 0; i-- {
			if plans[i] != nil {
				for _, drop := range plans[i].drops {
					w.settleGlobalDrop(drop.globalDrop, false)
				}
			}
			plans[i].rollback()
		}
		if pvp != nil {
			w.restoreCriticalPreimages(pvp.images)
			pvp.reject()
		}
		for _, plan := range plans {
			if plan == nil || plan.mob == nil || plan.mob.Def == nil || plan.mob.Def.Score == nil {
				continue
			}
			m := plan.mob
			w.sendToMobViewProtocol(m, func(observer *Player) []byte {
				// Persistence rollback resurrects the mob, so each observer must
				// receive the HP ABI negotiated by its own login packet.
				return wire.MobHpMp(m.ID, m.HP, m.Def.Score.MaxHP,
					m.Def.Score.MaxMP, m.Def.Score.MaxMP)
			})
		}
		log.Printf("persist %s: %v", operation, err)
		w.poisonAccountsAfterPersistenceFailure(accounts, operation, err)
		return false
	}
	if pvp != nil {
		pvp.publish()
	}
	var noSpaceNotified map[*Player]struct{}
	if len(plans) > 1 {
		noSpaceNotified = make(map[*Player]struct{})
	}
	for _, plan := range plans {
		// CNFMobKill/loot remain one packet per mob, but the character state is
		// an aggregate update. Sending UpdateEtc + party + appearance once per
		// target made a 13-target AoE fan out dozens of redundant packets to
		// every member of a four-player party.
		w.finalizeKillRewardWithDropNotice(plan, true, len(plans) == 1, noSpaceNotified)
		w.respawnKefraGuard(plan.mob)
	}
	if kefraPlan != nil {
		w.announceKefraDefeat(kefraPlan.killer, kefraGuild)
	}
	if len(plans) > 1 {
		w.publishKillBatchPlayerState(plans)
	}
	if len(plans) > 1 && p != nil && p.Session != nil {
		w.gameplayLogf("batch", "[#%d] multi-target batch saved (%d deaths, %d account(s))",
			p.Session.ID, len(plans), len(accounts))
	}
	return true
}

func (plan *killRewardPlan) rollback() {
	if plan == nil {
		return
	}
	for _, snapshot := range plan.snapshots {
		if snapshot.player != nil && snapshot.player.Char != nil {
			*snapshot.player.Char = cloneCharacterState(&snapshot.char)
		}
	}
	if plan.mob != nil {
		plan.mob.pendingDefeat = false
		plan.mob.Dead = false
		plan.mob.HP = plan.mobHPBeforeDeath
		if plan.mob.Def != nil && plan.mob.Def.Score != nil &&
			plan.mob.HP > plan.mob.Def.Score.MaxHP {
			plan.mob.HP = plan.mob.Def.Score.MaxHP
		}
	}
}

func (w *World) finalizeKillReward(plan *killRewardPlan, rewardCommitted bool) {
	w.finalizeKillRewardWithState(plan, rewardCommitted, true)
}

func (w *World) finalizeKillRewardWithState(plan *killRewardPlan, rewardCommitted, publishState bool) {
	w.finalizeKillRewardWithDropNotice(plan, rewardCommitted, publishState, nil)
}

func (w *World) finalizeKillRewardWithDropNotice(plan *killRewardPlan, rewardCommitted, publishState bool, noSpaceNotified map[*Player]struct{}) {
	if plan == nil || plan.mob == nil {
		return
	}
	p, m := plan.killer, plan.mob
	m.pendingDefeat = false
	progressByPlayer := plan.progressByPlayer
	if !rewardCommitted {
		progressByPlayer = make(map[*Player]clientExperienceState, len(plan.progressByPlayer))
		for player := range plan.progressByPlayer {
			if player != nil && player.Char != nil {
				progressByPlayer[player] = clientExperienceState{
					exp: player.Char.Exp, hold: player.Char.Hold,
				}
			}
		}
	}
	w.publishMobDeath(m, p.ID, progressByPlayer)
	if rewardCommitted {
		if plan.lifeDrained && publishState {
			w.syncPlayerVitals(p)
			w.updatePartyMember(p)
		}
		if plan.mysticLandProgress {
			w.circleServiceMessage(p, mysticLandReadyMessage)
		}
		var sentEtc map[*Player]struct{}
		if publishState {
			sentEtc = make(map[*Player]struct{}, len(plan.shares)+1)
		}
		for _, share := range plan.shares {
			receiver := share.player
			if !publishState || receiver == nil || receiver.Char == nil || receiver.Session == nil {
				continue
			}
			if _, duplicate := sentEtc[receiver]; duplicate {
				continue
			}
			sentEtc[receiver] = struct{}{}
			receiver.Session.Send(wire.UpdateEtc(receiver.ID, *receiver.Char))
			if plan.leveledUp[receiver] || plan.holdPenaltyChanged[receiver] {
				receiver.Session.Send(playerScorePacket(receiver))
			}
			if plan.leveledUp[receiver] {
				w.syncPlayerChaos(receiver)
			}
			if plan.cytheraChanged[receiver] {
				receiver.Session.Send(wire.SendItem(receiver.ID, placeEquip, 1, receiver.Char.Equip[1]))
				w.refreshAppearance(receiver)
			}
			w.updatePartyMember(receiver)
		}
		if publishState && (plan.gold > 0 || plan.coinCredited) && p != nil && p.Char != nil && p.Session != nil {
			if _, sent := sentEtc[p]; !sent {
				p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
			}
		}
		for _, update := range plan.mountUpdates {
			w.publishMountHuntUpdate(update)
		}
		w.publishPlannedDropsWithNoSpaceNotice(plan.drops, noSpaceNotified)
		if plan.gold > 0 && p != nil && p.Session != nil {
			w.gameplayLogf("gold", "[#%d] DROP gold +%d (total=%d) from %q",
				p.Session.ID, plan.gold, p.Char.Gold, m.Def.Name)
		}
	}
	if plan.generator != nil && plan.generator.current > 0 {
		plan.generator.current--
		w.scheduleGeneratorRespawn(plan.generator, m, plan.diedAt)
	}
	w.notifyBossAddDied(m.ID)
	w.finishBossMobKilled(m, rewardCommitted)
	delete(w.poisonDeadlines, m)
	w.UnregisterBoss(m.ID)
	w.applyRuneTrackKill(plan.runeTrack, m, w.now())
	if rewardCommitted && (plan.room == nil || w.instanceForMob(m) == plan.room) {
		at := w.now()
		if instanceHasCombatCutoff(w.instanceForMob(m)) {
			at = plan.diedAt
		}
		w.onItemInstanceMobKilled(m, at)
	}
	w.removeMobInstance(m)
	w.onCrystalMobKilled(m, rewardCommitted, w.now())
	if p != nil && p.Session != nil {
		reward, levels := plan.killerReward, plan.killerLevels
		if !rewardCommitted {
			reward, levels = 0, 0
		}
		w.gameplayLogf("kill", "[#%d] KILLED mob id=%d %q (calculated_damage=%d applied=%d target_hp=%d exp=+%d/%d members level=%d +%d)",
			p.Session.ID, m.ID, m.Def.Name, plan.calculatedDamage, plan.appliedDamage,
			m.Def.Score.MaxHP, reward, len(plan.shares), playerLevel(p.Char), levels)
	}
}

// publishKillBatchPlayerState sends one final aggregate state per character
// after a multi-target kill commit.  The per-mob death packets are still
// emitted by finalizeKillRewardWithState, so the client keeps every corpse,
// EXP confirmation and damage animation; only redundant score/party redraws
// are coalesced.
func (w *World) publishKillBatchPlayerState(plans []*killRewardPlan) {
	type state struct {
		player       *Player
		scoreChanged bool
		leveledUp    bool
		cythera      bool
		partyMember  bool
	}
	states := make(map[*Player]*state)
	healed := make(map[*Player]bool)
	for _, plan := range plans {
		if plan == nil {
			continue
		}
		if plan.lifeDrained && !healed[plan.killer] {
			w.syncPlayerVitals(plan.killer)
			w.updatePartyMember(plan.killer)
			healed[plan.killer] = true
		}
		for _, share := range plan.shares {
			receiver := share.player
			if receiver == nil || receiver.Char == nil || receiver.Session == nil {
				continue
			}
			current := states[receiver]
			if current == nil {
				current = &state{player: receiver}
				states[receiver] = current
			}
			current.partyMember = true
			current.scoreChanged = current.scoreChanged ||
				plan.leveledUp[receiver] || plan.holdPenaltyChanged[receiver]
			current.cythera = current.cythera || plan.cytheraChanged[receiver]
			current.leveledUp = current.leveledUp || plan.leveledUp[receiver]
		}
		if (plan.gold > 0 || plan.coinCredited) && plan.killer != nil && plan.killer.Char != nil && plan.killer.Session != nil {
			if states[plan.killer] == nil {
				states[plan.killer] = &state{player: plan.killer}
			}
		}
	}
	for _, current := range states {
		receiver := current.player
		receiver.Session.Send(wire.UpdateEtc(receiver.ID, *receiver.Char))
		if current.scoreChanged {
			receiver.Session.Send(playerScorePacket(receiver))
		}
		if current.leveledUp {
			w.syncPlayerChaos(receiver)
		}
		if current.cythera {
			receiver.Session.Send(wire.SendItem(receiver.ID, placeEquip, 1, receiver.Char.Equip[1]))
			w.refreshAppearance(receiver)
		}
		if current.partyMember {
			w.updatePartyMember(receiver)
		}
	}
}
