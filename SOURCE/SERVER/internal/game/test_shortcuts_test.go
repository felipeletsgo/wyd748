package game

import (
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

func setAffect(ch *model.Char, affectType byte, value, level, durationUnits int) bool {
	return setAffectAt(ch, affectType, value, level, durationUnits, time.Now())
}

// activePlayerAffect returns the active affect of the requested type, or nil.
// It mirrors activeMobAffect for mobs.
func activePlayerAffect(ch *model.Char, affectType byte) *model.Affect {
	return activePlayerAffectAt(ch, affectType, time.Now())
}

// accumulateAffect adds time to an existing affect (or creates one), with a cap.
// It follows the WYD 7.48 roast chicken and EXP chest pattern: Affect.Time += X
// up to a limit, rejecting further use at the cap. addUnits and maxUnits are
// eight-second units. It returns false without consumption when already capped.
func accumulateAffect(ch *model.Char, affectType byte, value, level, addUnits, maxUnits int) bool {
	return accumulateAffectAt(ch, affectType, value, level, addUnits, maxUnits, time.Now())
}

func (w *World) applySupportSkill(p *Player, req skillCastRequest, skill model.SkillDef, mastery int) []supportSkillResult {
	return w.applySupportSkillToTargets(p, w.supportTargets(p, req, skill), skill, mastery)
}

func setPlayerOwnedMobAffect(m *Mob, owner *Player, affectType byte, value, level, durationUnits int) bool {
	return setPlayerOwnedMobAffectAt(m, owner, affectType, value, level, durationUnits, time.Now())
}

func activeMobAffect(m *Mob, affectType byte) *model.Affect {
	return activeMobAffectAt(m, affectType, time.Now())
}

func effectiveMobDefense(m *Mob) int {
	return effectiveMobDefenseAt(m, time.Now())
}

func effectiveMobAttack(m *Mob) int {
	return effectiveMobAttackAt(m, time.Now())
}

func effectiveMobAttackRun(m *Mob) byte {
	return effectiveMobAttackRunAt(m, time.Now())
}

func effectiveMobResistances(m *Mob) model.ElementalResists {
	return effectiveMobResistancesAt(m, time.Now())
}

func mobPublicExtended(m *Mob) *model.Score {
	return mobPublicExtendedAt(m, time.Now())
}

// bossSkillDamage uses the magical core, target defense and elemental
// resistance instead of the ordinary physical melee path.
func bossSkillDamage(m *Mob, target *Player, skill model.SkillDef) uint32 {
	return bossSkillDamageWithRNG(m, target, skill, realRNG{}.Intn, time.Now())
}

func (w *World) bossSkillDamage(m *Mob, target *Player, skill model.SkillDef) uint32 {
	return bossSkillDamageWithRNG(m, target, skill, w.intn, w.now())
}

// onBossMobKilled reacts to the death of a configured boss: it announces it,
// schedules the respawn and returns the state. It returns nil if the mob was not a boss.
func (w *World) onBossMobKilled(m *Mob) *bossSpawnState {
	return w.finishBossMobKilled(m, true)
}

// rollBossDrops gives the special drops to the killer. It is INDEPENDENT of the
// native carry (cleared in bossDefFrom): the table comes from the .lua and each
// row has its own percentage chance, instead of WYD's per-slot rand()%rate.
//
// It reuses addToInv/spawnDrop, the same path as an ordinary drop: a full
// inventory makes the item fall to the ground instead of disappearing.
func (w *World) rollBossDrops(p *Player, mob *Mob, state *bossSpawnState) {
	w.publishPlannedDrops(w.planBossDrops(p, mob, state))
	settleWrites(w)
}

// onPutoutSeal ports _MSG_PutoutSeal. The extracted character is created in a
// free account slot and keeps face/cape and Celestial progression, but loses
// equipment, carry, gold and guild as in the native DBSrv.
func (w *World) onPutoutSeal(s *net.Session, pkt []byte) {
	w.extractSelectedSeal(s, pkt, sealSelection{})
	settleWrites(w)
}

// moveOutOfArena ports sub_566230 for one player: the dead get 1 HP, their
// corpse leaves every observer's view and they are teleported, through the
// critical persistence coordinator when it is active.
func (w *World) moveOutOfArena(p *Player, x, y uint16) bool {
	return settled(w, w.moveOutOfArenaWithAck(p, x, y, nil))
}

// applyCouragePvEDamage adds Courage's fixed bonus only to a valid monster hit.
// It does not modify Score or affect PvP; the bonus belongs to each resolved
// authoritative PvE hit.
func applyCouragePvEDamage(ch *model.Char, damage int, magical bool) int {
	return applyCouragePvEDamageAt(ch, damage, magical, time.Now())
}

func hitDamage(dam, ac, combat int) int {
	return hitDamageWithRNG(dam, ac, combat, realRNG{}.Intn)
}

func playerHitsMobWithRNG(atk *Player, m *Mob, intn func(int) int) uint32 {
	return playerHitsMobAt(atk, m, intn, time.Now())
}

func playerHitsMobAt(atk *Player, m *Mob, intn func(int) int, now time.Time) uint32 {
	return playerPhysicalHitMobAt(atk, m, 0, intn, now).Damage
}

func playerHitsMob(atk *Player, m *Mob) uint32 {
	return playerHitsMobWithRNG(atk, m, realRNG{}.Intn)
}

func (w *World) playerHitsMob(atk *Player, m *Mob) uint32 {
	return playerPhysicalHitMobAt(atk, m, w.weaponCriticalDamage(atk), w.intn, w.now()).Damage
}

// playerHitsPlayer uses PvE's server-owned hit/critical progression with twice
// the target character's authoritative defense, and its evasion (TMSRVIN 7.59).
// directPvPDamage then reduces the result.
func playerHitsPlayerWithRNG(atk, target *Player, intn func(int) int) uint32 {
	return playerPhysicalHitPlayerWithRNG(atk, target, 0, intn).Damage
}

func playerHitsPlayer(atk, target *Player) uint32 {
	return playerHitsPlayerWithRNG(atk, target, realRNG{}.Intn)
}

func (w *World) playerHitsPlayer(atk, target *Player) uint32 {
	return playerPhysicalHitPlayerWithRNG(atk, target, w.weaponCriticalDamage(atk), w.intn).Damage
}

// mobHitsPlayer resolves physical mob-to-player damage.
func mobHitsPlayerWithRNG(m *Mob, def *model.Char, intn func(int) int) uint32 {
	return mobHitsPlayerAt(m, def, intn, time.Now())
}

func mobHitsPlayerAt(m *Mob, def *model.Char, intn func(int) int, now time.Time) uint32 {
	return mobPhysicalHitPlayerAt(m, def, intn, now).Damage
}

func mobHitsPlayer(m *Mob, def *model.Char) uint32 {
	return mobHitsPlayerWithRNG(m, def, realRNG{}.Intn)
}

func (w *World) mobHitsPlayer(m *Mob, def *model.Char) uint32 {
	return mobHitsPlayerAt(m, def, w.intn, w.now())
}

func combatEvasionPercent(defenderDex, defenderEvasionPoints,
	attackerAccuracyPoints int, attackerConcentration bool) int {
	return clampInt(100-combatAccuracyPercent(defenderDex,
		attackerAccuracyPoints, defenderEvasionPoints, attackerConcentration),
		0, combatMaximumEvasionPercent)
}

func (w *World) criticalPlayerInputReserved(p *Player) bool {
	return w.criticalPlayerInputConflict(p) != noConflict
}

func (w *World) criticalAccountStateReserved(account *model.Account) bool {
	return w.criticalAccountStateConflict(account) != noConflict
}

// Prepare one account/instance proposal on World. Neither RNG, mutable actors
// nor sessions reach the worker. Shared pools and reciprocal trades remain
// retained until completion; an unknown result cannot pay out or unlock them.
func (w *World) queueGamble(p *Player, kind, bet uint32) error {
	if p == nil || p.Char == nil {
		return errCriticalPersistenceIdentity
	}
	if _, ok := validateGambleAdmission(p.Char, kind, bet, w.gambleJackpot); !ok {
		return errCriticalPersistenceIdentity
	}
	return w.queueValidatedGamble(p, kind, bet)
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

// submit registers the continuation before the actor can consume its result.
// Workers never receive this callback. Rejection does not invoke it.
func (owner *criticalPersistenceOwner) submit(write criticalWrite, apply func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitPhased(write, apply, nil)
}

func (owner *criticalPersistenceOwner) submitPhased(write criticalWrite, apply, afterAck func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitWithRejection(write, apply, afterAck, nil)
}

func (w *World) rollMobDrops(p *Player, m *Mob) {
	w.publishPlannedDrops(w.planMobDrops(p, m))
	settleWrites(w)
}

// expWithDoubleBuff doubles the reward while the supplied character has an
// active experience box (affect 39). Individual rewards use the receiver;
// mob kills use the killer so every eligible party member shares the bonus.
// Saturation prevents uint32 overflow.
func expWithDoubleBuff(ch *model.Char, reward uint32) uint32 {
	return expWithDoubleBuffAt(ch, reward, time.Now())
}

// playerCanInteractWithMob is the single combat/skill boundary for hostile
// mobs. A public monster is targetable only from the public world; an event
// monster is targetable only by a member of that exact runtime. NPCs are
// excluded; another player's combat summon follows playerCanAttackSummon.
func (w *World) playerCanInteractWithMob(p *Player, m *Mob) bool {
	return w.playerCanInteractWithMobAt(p, m, w.now())
}

func acceptClientAttack(p *Player, pkt []byte, now time.Time) bool {
	clock, ok := validateClientAttackClock(p, pkt, now)
	if ok {
		commitClientAttackClock(p, clock, now)
	}
	return ok
}

// itemInstanceInExitGrace remains a small clock-independent helper for pure
// tests. World paths use itemInstanceInExitGraceAt with World.now(), so a
// ticket cannot be accepted after ExitAt merely because the cleanup tick has
// not run yet.
func itemInstanceInExitGrace(inst *ItemInstance) bool {
	return itemInstanceInExitGraceAt(inst, time.Now())
}

func (w *World) killMobState(p *Player, m *Mob, calculatedDamage, appliedDamage uint32) {
	w.killMobStateAt(p, m, calculatedDamage, appliedDamage, w.now())
	settleWrites(w)
}

func (w *World) planMobKill(p *Player, m *Mob, calculatedDamage, appliedDamage uint32) *killRewardPlan {
	return w.planMobKillAt(p, m, calculatedDamage, appliedDamage, w.now())
}

func (w *World) finalizeKillReward(plan *killRewardPlan, rewardCommitted bool) {
	w.finalizeKillRewardWithState(plan, rewardCommitted, true)
	settleWrites(w)
}

func (w *World) finalizeKillRewardWithState(plan *killRewardPlan, rewardCommitted, publishState bool) {
	w.finalizeKillRewardWithDropNotice(plan, rewardCommitted, publishState, nil)
	settleWrites(w)
}

func loadtestSpawnPointIndex(accountName, prefix string, pointCount int) int {
	return loadtestGroupedSpawnPointIndex(accountName, prefix, pointCount, 1)
}

func (w *World) nearestLivingPlayer(x, y uint16, maxDistance int) *Player {
	return w.nearestLivingPlayerInGameplaySpace(x, y, maxDistance, "")
}

// nearestLivingPlayerInGameplaySpace scans the spatial cells directly instead
// of materializing a temporary []Player. Selection semantics stay identical:
// valid target, exact gameplay space, Chebyshev radius, then deterministic
// distance/Player.ID ordering.
func (w *World) nearestLivingPlayerInGameplaySpace(x, y uint16, maxDistance int, space string) *Player {
	return w.nearestPlayerMatching(x, y, maxDistance, space, nil)
}

func (w *World) grantMountHuntExp(p *Player, m *Mob) {
	w.publishMountHuntUpdate(w.applyMountHuntExp(p, m))
	settleWrites(w)
}

func mountLongevityRecover(mount *model.Item) (bool, string) {
	return mountLongevityRecoverWithRNG(mount, realRNG{}.Intn)
}

func mountGrowth(mount *model.Item, potionIndex uint16) (bool, string) {
	return mountGrowthWithRNG(mount, potionIndex, realRNG{}.Intn)
}

// partyExpShares gives each eligible member the full reward and applies the
// configured percentage per participant. Only living members in the same
// 128x128 sector contribute to the bonus and receive experience.
func partyExpShares(killer *Player, reward, bonusPerMember uint32) []partyExpShare {
	return partyExpSharesFiltered(killer, reward, bonusPerMember, nil)
}

func (w *World) validPlayerMovePacket(p *Player, pkt []byte) bool {
	_, _, _, _, ok := w.validatedPlayerMoveRoute(p, pkt)
	settleWrites(w)
	return ok
}

// validatedPlayerMoveRoute validates the received plan and converts it into a
// route starting at the current authoritative position. Repeated Route[24]
// plans remain valid after some steps, but only their untraveled suffix can
// become authoritative.
func (w *World) validatedPlayerMoveRoute(p *Player, pkt []byte) (uint16, uint16, []byte, []byte, bool) {
	x, y, visual, authority, rejection := w.playerMoveRouteResult(p, pkt)
	settleWrites(w)
	return x, y, visual, authority, rejection == ""
}

// itemEffectValue devolve o valor de um efeito dinamico do STRUCT_ITEM. O
// segundo retorno distingue "efeito ausente" de um efeito presente com valor
// zero, que e um estoque malformado e precisa ser reparado pelo catalogo.
func itemEffectValue(item model.Item, effect byte) (byte, bool) {
	for i := 0; i < 3; i++ {
		if item.Eff[i*2] == effect {
			return item.Eff[i*2+1], true
		}
	}
	return 0, false
}

func setOwnedAffect(ch *model.Char, ownerID uint16, affectType byte, value, level, durationUnits int) bool {
	return setOwnedAffectAt(ch, ownerID, affectType, value, level, durationUnits, time.Now())
}

func (w *World) summonTarget(owner *Player, id uint16) summonCombatTarget {
	return w.summonTargetAt(owner, id, w.now())
}

func (w *World) ownerSummonTarget(owner *Player) summonCombatTarget {
	return w.ownerSummonTargetAt(owner, w.now())
}

func (w *World) onLearnSkill(s *net.Session, p *Player, itemIndex int) {
	w.onLearnSkillAtMaster(s, p, itemIndex, 0)
	settleWrites(w)
}

func skillFinalDamage(damage, defense, mastery int) int {
	return skillFinalDamageWithRNG(damage, defense, mastery, realRNG{}.Intn)
}

func (w *World) skillMonsterTargets(p *Player, req skillCastRequest, skill model.SkillDef) []*Mob {
	return w.skillMonsterTargetsAt(p, req, skill, w.now())
}

func (w *World) onCloseTrade(s *net.Session) {
	if p := w.players[s]; p != nil && !w.criticalTradeReserved(p) {
		w.cancelTrade(p, "canceled by player")
		settleWrites(w)
	}
}

// privateWaterRuntimeIDForPlayer remains as a compatibility-named wrapper for
// ground-item and legacy visibility code. The underlying lookup is O(1) and
// now uses the same authoritative gameplay-space index as combat.
func (w *World) privateWaterRuntimeIDForPlayer(playerID uint16) string {
	if w == nil || playerID == 0 {
		return ""
	}
	p := w.playersByID[playerID]
	if p == nil {
		// Tests and restore paths may not have a live Player object yet. The
		// runtime index still gives a safe answer for a water-owned ID.
		runtimeID := w.playerRuntimeInstanceID(playerID)
		settleWrites(w)
		if runtimeID != "" && isDurablePrivateWaterInstance(w.itemInstances[runtimeID]) {
			return runtimeID
		}
		return ""
	}
	runtimeID := w.gameplaySpaceForPlayer(p)
	settleWrites(w)
	if runtimeID != "" && isDurablePrivateWaterInstance(w.itemInstances[runtimeID]) {
		return runtimeID
	}
	return ""
}

// NewWorld creates the world and materializes static NPCs as live mobs.
// NPC ClientIds start at 1000; player IDs start at 1.
func NewWorld(st store.Store, npcs []model.NPCDef, geners []model.NPCGener, catalog model.Catalog, dropRates [model.MaxCarry]int, volatiles model.VolatileCatalog, characterTemplates model.CharacterTemplateFile, terrain model.TerrainMap, options ...WorldOption) (*World, error) {
	prepared, err := PrepareWorld(npcs, geners, catalog, dropRates, volatiles, characterTemplates, terrain, options...)
	if err != nil {
		return nil, err
	}
	w, err := prepared.Open(st)
	if err == nil && w.criticalWrites == nil {
		inlineWorld(w)
	}
	return w, err
}

func (w *World) createGroundDrop(x, y uint16, item model.Item, publish bool) *GroundItem {
	return w.createGroundDropForInstance(x, y, item, publish, "")
}

func (w *World) createGroundDropForInstance(x, y uint16, item model.Item,
	publish bool, instanceID string) *GroundItem {
	return w.createGroundDropCell(x, y, item, publish, instanceID, groundOwner{})
}

// setGroundItemsForTest replaces every ground item through the real registry.
func (w *World) setGroundItemsForTest(items ...*GroundItem) {
	w.groundItems, w.groundItemCell, w.groundItemCells = nil, nil, nil
	for _, item := range items {
		w.registerGroundItem(item)
		settleWrites(w)
	}
}

// grantUxmalRewards pays a room of one party. The game pays each party of a
// Rune Track through grantRuneTrackParty.
func (w *World) grantUxmalRewards(inst *ItemInstance, now time.Time) bool {
	if inst == nil || inst.RewardGranted || w.uxmal == nil || w.uxmal.Uxmal == nil {
		return inst != nil && inst.RewardGranted
	}
	runes := w.uxmal.Uxmal.Runes[inst.UxmalRoom]
	return settled(w, w.grantRuneRewards(inst, now, inst.MemberIDs, inst.LeaderID, runes, 0, func() {
		inst.RewardGranted = true
		inst.ExitAt = now.Add(10 * time.Second)
	}))
}
