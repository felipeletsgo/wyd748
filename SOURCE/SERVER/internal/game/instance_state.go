package game

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"wydgo/internal/model"
)

// instanceRuntimeStore is optional so lightweight test stores and the legacy
// JSON adaptor can keep working. PostgreSQL and JSONStore implement it.
type instanceRuntimeStore interface {
	LoadInstanceState() (*model.InstanceStateSnapshot, error)
	SaveInstanceState(*model.InstanceStateSnapshot) error
}

// instanceRuntimeTransactionStore extends the optional store with the atomic
// account+event commit used when opening/joining a shared instance.
type instanceRuntimeTransactionStore interface {
	instanceRuntimeStore
	SaveGameStateWithInstanceState(*model.GuildRegistry, *model.InstanceStateSnapshot,
		...*model.Account) error
}

func (w *World) instanceStateSnapshot() *model.InstanceStateSnapshot {
	return w.instanceStateSnapshotAt(w.now())
}

// Retained operation checks use the admission time, so the passage of a hard
// deadline alone cannot masquerade as an actor mutation while a write is held.
func (w *World) instanceStateSnapshotAt(now time.Time) *model.InstanceStateSnapshot {
	return w.instanceRowsSnapshotAt(now, nil)
}

// instanceRowsSnapshotAt includes only the specified runtime and globals
// rows when keys is nonnil. A missing runtime is still a valid deletion.
func (w *World) instanceRowsSnapshotAt(now time.Time, keys map[string]uint64) *model.InstanceStateSnapshot {
	return w.instanceRowsSnapshotForActions(now, keys, nil)
}

// Accepted actions keep their own runtime eligible while the rest of the
// snapshot uses the current cutoff.
func (w *World) instanceRowsSnapshotForActions(now time.Time, keys map[string]uint64,
	acceptedAt map[string]time.Time) *model.InstanceStateSnapshot {
	snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	if _, saveGlobals := keys[""]; keys == nil || saveGlobals {
		snapshot.NightmarePartyRuns = make(map[string]int, len(w.nightmarePartyRuns))
		for key, count := range w.nightmarePartyRuns {
			if count > 0 {
				snapshot.NightmarePartyRuns[key] = count
			}
		}
		snapshot.HellGateRewards = w.appendRuneTrackClaims(append([]model.HellGateRewardClaim(nil), w.hellGateRewards...))
		snapshot.GambleJackpot, snapshot.GamblePool = w.gambleJackpot, w.gamblePool
	}
	appendRuntime := func(runtimeID string, inst *ItemInstance) {
		reward, hasReward := w.waterGroundRewards[runtimeID]
		at := now
		if admitted, ok := acceptedAt[runtimeID]; ok {
			at = admitted
		}
		saved, exists := w.instanceRuntimeSnapshotAt(runtimeID, inst, at)
		if !exists {
			if !hasReward {
				return
			}
			saved = model.InstanceRuntimeState{
				RuntimeID: runtimeID, ConfigID: reward.configID, State: waterGroundRewardOnly,
			}
		}
		if hasReward {
			saved.WaterGroundReward = &reward.WaterGroundReward
		}
		snapshot.Instances = append(snapshot.Instances, saved)
	}
	if keys == nil {
		for runtimeID, inst := range w.itemInstances {
			appendRuntime(runtimeID, inst)
		}
		for runtimeID := range w.waterGroundRewards {
			if _, visited := w.itemInstances[runtimeID]; !visited {
				appendRuntime(runtimeID, nil)
			}
		}
	} else {
		for runtimeID := range keys {
			if runtimeID != "" {
				appendRuntime(runtimeID, w.itemInstances[runtimeID])
			}
		}
	}
	sort.Slice(snapshot.Instances, func(i, j int) bool {
		return snapshot.Instances[i].RuntimeID < snapshot.Instances[j].RuntimeID
	})
	return snapshot
}

func (w *World) instanceRuntimeSnapshotAt(runtimeID string, inst *ItemInstance, now time.Time) (model.InstanceRuntimeState, bool) {
	if inst == nil || !resumableInstance(inst) {
		return model.InstanceRuntimeState{}, false
	}
	if !inst.HardDeadline.IsZero() && !now.Before(inst.HardDeadline) &&
		!waterExitPhase(inst) && inst.ClearedAt.IsZero() && !hellGateRewardSnapshotEligible(inst, now) {
		return model.InstanceRuntimeState{}, false
	}
	saved := model.InstanceRuntimeState{
		RuntimeID: runtimeID, ConfigID: inst.Config.ID,
		SharedGroup: inst.Config.SharedGroup, State: inst.State,
		CurrentStage: inst.CurrentStage, ScheduleEnd: inst.ScheduleEnd,
		HardDeadline: inst.HardDeadline, CombatDeadline: instanceCombatDeadline(inst),
		TransitionAt: inst.TransitionAt, QuizAt: inst.QuizAt, ExitAt: inst.ExitAt,
		RewardGranted:         inst.RewardGranted,
		ClearedAt:             inst.ClearedAt,
		PrivateClock:          inst.PrivateClock,
		NightmareLostMask:     inst.NightmareLostMask,
		NightmareBossSpawned:  inst.NightmareBossSpawned,
		NightmareBossKilled:   inst.NightmareBossKilled,
		HellGateVariant:       inst.HellGateVariant,
		HellGateClearedMask:   inst.HellGateClearedMask,
		HellGateLichSpawned:   inst.HellGateLichSpawnedMask,
		HellGateValidLichMask: inst.HellGateValidLichMask,
		HellGateWrongLich:     inst.HellGateWrongLich,
		HellGateDionysHP:      inst.HellGateDionysHP,
	}
	if gate, ok := hellGateInstance(inst); ok {
		saved.HellGateVersion = gate.Version
		saved.HellGatePendingRewards = append([]model.HellGateRewardClaim(nil), inst.HellGatePendingRewards...)
	}
	memberUIDs, leaderUID := w.instanceCharacterUIDs(runtimeID, inst)
	// A resumable event without a stable owner cannot be reattached after
	// a restart; keeping it would create an unreachable, resource-consuming
	// instance. Legacy fixtures without CharacterUID therefore remain
	// process-local and are cleaned by the normal runtime path.
	if len(memberUIDs) == 0 && !sharedTimedInstance(inst.Config) &&
		!(hellGateVersion2(inst) && inst.State == hellGateRewardPending) {
		return model.InstanceRuntimeState{}, false
	}
	saved.MemberCharacterUIDs = memberUIDs
	saved.LeaderCharacterUID = leaderUID
	return saved, true
}

// resumableInstance identifies event aggregates whose state and stable member
// identities may outlive a process restart. Water, shared Nightmare-like
// timed zones and Hell Gate all resume; ordinary Cube/short-lived private
// rooms remain process-local and are discarded on restart.
func resumableInstance(inst *ItemInstance) bool {
	if inst == nil {
		return false
	}
	return isDurablePrivateWaterInstance(inst) || isMagicChamberInstance(inst) && inst.PrivateClock.OperationID != "" || sharedTimedInstance(inst.Config) ||
		strings.EqualFold(strings.TrimSpace(inst.Config.StateMachine), "hell_gate")
}

func resumableConfigOrWater(cfg model.VolatileInstance) bool {
	return isDurablePrivateWaterConfig(cfg) || sharedTimedInstance(cfg) ||
		strings.EqualFold(strings.TrimSpace(cfg.StateMachine), "hell_gate")
}

// isDurablePrivateWaterInstance identifies the Water rooms that may outlive a
// socket/process restart. It intentionally relies on the authoritative
// instance ID rather than a volatile item ID or client packet.
func isDurablePrivateWaterInstance(inst *ItemInstance) bool {
	if inst == nil {
		return false
	}
	return isDurablePrivateWaterConfig(inst.Config)
}

func isDurablePrivateWaterConfig(cfg model.VolatileInstance) bool {
	if sharedTimedInstance(cfg) ||
		strings.EqualFold(strings.TrimSpace(cfg.StateMachine), "hell_gate") {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(cfg.ID))
	return strings.HasPrefix(id, "water-")
}

// Independent executions may reuse map coordinates, but never membership or
// runtime identities. This does not change their persistence/resume policy.
func independentPrivateInstance(cfg model.VolatileInstance) bool {
	return isDurablePrivateWaterConfig(cfg) ||
		(instanceMode(cfg) == "private_chain" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.ID)), "magic-chamber-"))
}

func appendUniqueString(values []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return values
	}
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// instanceCharacterUIDs merges live members with the detached identities kept
// by the world. The result is sorted so snapshots remain deterministic.
func (w *World) instanceCharacterUIDs(runtimeID string, inst *ItemInstance) ([]string, string) {
	if inst == nil {
		return nil, ""
	}
	memberUIDs := []string(nil)
	leaderUID := strings.TrimSpace(inst.LeaderCharacterUID)
	if pendingLeader := strings.TrimSpace(w.pendingInstanceLeaders[runtimeID]); pendingLeader != "" {
		// An explicit detached leader wins over a temporary live promotion.
		leaderUID = pendingLeader
	}
	// Keep the durable identity list authoritative even while a lightweight
	// fixture or a restored runtime has not rebuilt its pending map yet. The
	// append helper deduplicates this list with live and pending members below.
	for _, uid := range inst.MemberCharacterUIDs {
		memberUIDs = appendUniqueString(memberUIDs, uid)
	}
	for _, playerID := range inst.MemberIDs {
		p := w.playersByID[playerID]
		if p == nil || p.Char == nil || strings.TrimSpace(p.Char.UID) == "" {
			continue
		}
		uid := strings.TrimSpace(p.Char.UID)
		memberUIDs = appendUniqueString(memberUIDs, uid)
		if playerID == inst.LeaderID && leaderUID == "" {
			leaderUID = uid
		}
	}
	if pending := w.pendingInstanceMembers[runtimeID]; pending != nil {
		for uid := range pending {
			memberUIDs = appendUniqueString(memberUIDs, uid)
		}
	}
	sort.Strings(memberUIDs)
	return memberUIDs, leaderUID
}

func (w *World) stageSpawnPosition(inst *ItemInstance) (uint16, uint16, int, bool) {
	stage, ok := instanceStageForMob(inst)
	if !ok {
		return 0, 0, 0, false
	}
	x, y := stage.SpawnX, stage.SpawnY
	if x == 0 || y == 0 {
		x, y = stage.X, stage.Y
	}
	return x, y, stage.AreaRadius, x != 0 && y != 0
}

// planRestoredInstanceEntry selects a landing without consuming membership.
// A nil room means the character can use the normal public entry path.
func (w *World) planRestoredInstanceEntry(p *Player) (*ItemInstance, uint16, uint16, bool) {
	if len(w.pendingInstanceMembers) == 0 {
		return nil, 0, 0, true
	}
	uid := strings.TrimSpace(p.Char.UID)
	if uid == "" {
		return nil, 0, 0, true
	}
	now := w.now()
	for runtimeID, pending := range w.pendingInstanceMembers {
		if _, ok := pending[uid]; !ok {
			continue
		}
		inst := w.itemInstances[runtimeID]
		if inst == nil || inst.State == hellGateRewardPending ||
			(!inst.ExitAt.IsZero() && !now.Before(inst.ExitAt)) {
			continue
		}
		if !inst.HardDeadline.IsZero() && !now.Before(inst.HardDeadline) &&
			inst.ClearedAt.IsZero() && !waterExitPhase(inst) {
			continue
		}
		if w.criticalInstanceRuntimeReserved(runtimeID) {
			return inst, 0, 0, false
		}
		x, y, radius, ok := w.stageSpawnPosition(inst)
		if !ok {
			return inst, 0, 0, false
		}
		stage, _ := instanceStageForMob(inst)
		areaX, areaY := instanceStageAreaCenter(stage)
		if areaX == 0 {
			areaX = x
		}
		if areaY == 0 {
			areaY = y
		}
		x, y, ok = w.searchLanding(x, y, max(1, radius), func(px, py uint16) bool {
			return (radius <= 0 || chebyshev(px, py, areaX, areaY) <= radius) &&
				!w.positionOccupiedInGameplaySpace(px, py, runtimeID, nil, p, nil)
		})
		return inst, x, y, ok
	}
	return nil, 0, 0, true
}

// attachRestoredInstanceMember consumes the pending membership on World after
// entry has selected a room position and allocated a fresh player ID.
func (w *World) attachRestoredInstanceMember(p *Player, inst *ItemInstance) {
	runtimeID := inst.RuntimeID
	uid := strings.TrimSpace(p.Char.UID)
	if !itemInstanceHasMember(inst, p.ID) {
		inst.MemberIDs = append(inst.MemberIDs, p.ID)
	}
	w.setPlayerInstanceIndex(p.ID, runtimeID)
	inst.MemberCharacterUIDs = appendUniqueString(inst.MemberCharacterUIDs, uid)
	leaderUID := strings.TrimSpace(w.pendingInstanceLeaders[runtimeID])
	if leaderUID == uid || strings.TrimSpace(inst.LeaderCharacterUID) == uid || (inst.LeaderID == 0 && leaderUID == "") {
		inst.LeaderID = p.ID
	}
	if pending := w.pendingInstanceMembers[runtimeID]; pending != nil {
		delete(pending, uid)
		if len(pending) == 0 {
			delete(w.pendingInstanceMembers, runtimeID)
		}
	}
	if w.pendingInstanceLeaders[runtimeID] == uid {
		delete(w.pendingInstanceLeaders, runtimeID)
	}
	w.markInstanceStateDirty()
	log.Printf("character %q reconnected to instance %q", p.Char.Name, runtimeID)
}

func (w *World) persistInstanceState() error {
	if w.criticalInstanceReserved() {
		return instanceConflict.busy()
	}
	if err := w.syncPersistenceAllowed("instance state"); err != nil {
		return err
	}
	store, ok := w.store.(instanceRuntimeStore)
	if !ok {
		return nil
	}
	snapshot := w.persistedChannelInstances(w.instanceStateSnapshot())
	if err := store.SaveInstanceState(snapshot); err != nil {
		return err
	}
	w.committedChannelInstances(snapshot)
	return nil
}

func (w *World) saveAccountsAndInstanceState(accounts ...*model.Account) error {
	if w.criticalInstanceReserved() {
		return instanceConflict.busy()
	}
	if err := w.syncPersistenceAllowed("accounts and instance state"); err != nil {
		return err
	}
	snapshot := w.instanceStateSnapshot()
	// A transaction-capable store still cannot make an unreachable private
	// Water room safe: the snapshot intentionally omits rooms that have no
	// stable CharacterUID. Refuse the account mutation instead of consuming a
	// ticket whose room would disappear after a restart.
	if len(accounts) > 0 {
		if err := w.validateInstanceStateOwnership(); err != nil {
			return err
		}
	}
	store, ok := w.store.(instanceRuntimeTransactionStore)
	if ok {
		snapshot = w.persistedChannelInstances(snapshot)
		if err := store.SaveGameStateWithInstanceState(nil, snapshot,
			accountPersistenceSnapshots(accounts...)...); err != nil {
			return err
		}
		w.committedChannelInstances(snapshot)
		return nil
	}
	// A mixed operation (ticket/position/account plus a durable instance) must
	// never be split into two commits. The old fallback could consume a ticket
	// and then fail while persisting the room, or vice versa. Lightweight stores
	// may still persist account-only operations; they cannot claim atomic event
	// state without implementing the transaction interface.
	if len(accounts) > 0 {
		for _, inst := range w.itemInstances {
			if inst != nil && resumableInstance(inst) {
				return fmt.Errorf("store does not support atomic account/instance persistence")
			}
		}
	}
	if err := w.saveAccountsAtomic(accounts...); err != nil {
		return err
	}
	return w.persistInstanceState()
}

func (w *World) validateInstanceStateOwnership() error {
	for runtimeID, inst := range w.itemInstances {
		if !resumableInstance(inst) {
			continue
		}
		uids, _ := w.instanceCharacterUIDs(runtimeID, inst)
		if len(uids) == 0 {
			// A completed predecessor can be kept in RAM during exit grace
			// solely for cleanup. Once its members are detached it has no
			// durable owner and is intentionally omitted from the snapshot.
			if len(inst.MemberIDs) == 0 && len(inst.MemberCharacterUIDs) == 0 &&
				strings.TrimSpace(inst.LeaderCharacterUID) == "" &&
				len(w.pendingInstanceMembers[runtimeID]) == 0 &&
				strings.TrimSpace(w.pendingInstanceLeaders[runtimeID]) == "" {
				continue
			}
			return fmt.Errorf("resumable instance %q has no stable character UID", runtimeID)
		}
	}
	return nil
}

func (w *World) restoreInstanceState() error {
	store, ok := w.store.(instanceRuntimeStore)
	if !ok {
		return nil
	}
	snapshot, err := store.LoadInstanceState()
	if err != nil {
		return err
	}
	snapshot = w.restoredChannelInstances(snapshot)
	if snapshot == nil || snapshot.Version != model.InstanceStateVersion {
		return nil
	}
	for key, count := range snapshot.NightmarePartyRuns {
		if count > 0 {
			w.nightmarePartyRuns[key] = count
		}
	}
	w.gambleJackpot = min(snapshot.GambleJackpot, gambleJackpotMax)
	w.gamblePool = min(snapshot.GamblePool, gamblePoolMax)
	now := w.now()
	w.hellGateRewards = w.restoreRuneTrackClaims(snapshot.HellGateRewards)
	for _, saved := range snapshot.Instances {
		if saved.RuntimeID == "" || saved.ConfigID == "" {
			continue
		}
		w.loadWaterGroundReward(saved)
		if saved.State == waterGroundRewardOnly {
			continue
		}
		hellGatePending := saved.State == hellGateRewardPending && !saved.RewardGranted &&
			(saved.HellGateVersion == 2 || saved.HellGateVersion == 3) &&
			!saved.HardDeadline.IsZero() &&
			saved.HellGateDionysHP > 0 && saved.ExitAt.IsZero()
		if saved.State == hellGateRewardPending && !saved.RewardGranted && !hellGatePending {
			continue
		}
		if !hellGatePending && !saved.HardDeadline.IsZero() && !now.Before(saved.HardDeadline) &&
			saved.ClearedAt.IsZero() && (!saved.RewardGranted || !now.Before(saved.ExitAt)) {
			continue
		}
		cfg, found := w.instanceConfigByID(saved.ConfigID, saved.RuntimeID)
		if hellGatePending && (!found || !resumableConfigOrWater(cfg) ||
			cfg.HellGate == nil || cfg.HellGate.Version != saved.HellGateVersion) {
			// Keep the proven reward in its runtime row until atomic settlement.
			cfg = model.VolatileInstance{ID: saved.ConfigID, StateMachine: "hell_gate",
				HellGate: &model.VolatileHellGate{Version: saved.HellGateVersion}}
		} else if !found || !(resumableConfigOrWater(cfg) ||
			saved.PrivateClock.OperationID != "" && independentPrivateInstance(cfg)) {
			continue
		}
		pending := make(map[string]struct{}, len(saved.MemberCharacterUIDs))
		for _, uid := range saved.MemberCharacterUIDs {
			if uid := strings.TrimSpace(uid); uid != "" {
				pending[uid] = struct{}{}
			}
		}
		// A private room needs at least one character who can rejoin it.
		if len(pending) == 0 && !sharedTimedInstance(cfg) && !hellGatePending {
			continue
		}
		inst := &ItemInstance{
			Config: cfgCopy(cfg), RuntimeID: saved.RuntimeID, State: saved.State,
			CurrentStage: saved.CurrentStage, ScheduleEnd: saved.ScheduleEnd,
			MemberCharacterUIDs: append([]string(nil), saved.MemberCharacterUIDs...),
			LeaderCharacterUID:  saved.LeaderCharacterUID,
			HardDeadline:        saved.HardDeadline, TransitionAt: saved.TransitionAt,
			QuizAt: saved.QuizAt, ExitAt: saved.ExitAt, ExitDeadline: saved.ExitAt, RewardGranted: saved.RewardGranted,
			ClearedAt: saved.ClearedAt, PrivateClock: saved.PrivateClock, MobIDs: make(map[uint16]struct{}),
			NPCIDs: make(map[uint16]struct{}), MobQuadrants: make(map[uint16]uint8),
			HellGateLichIDs:         make(map[uint8]uint16),
			HellGateVariant:         saved.HellGateVariant,
			HellGateClearedMask:     saved.HellGateClearedMask,
			HellGateLichSpawnedMask: saved.HellGateLichSpawned,
			HellGateValidLichMask:   saved.HellGateValidLichMask,
			HellGateWrongLich:       saved.HellGateWrongLich,
			HellGateDionysHP:        saved.HellGateDionysHP,
			HellGatePendingRewards:  append([]model.HellGateRewardClaim(nil), saved.HellGatePendingRewards...),
			NightmareLostMask:       saved.NightmareLostMask,
			NightmareBossSpawned:    saved.NightmareBossSpawned,
			NightmareBossKilled:     saved.NightmareBossKilled,
		}
		if scheduledNightmare(inst) {
			// Reconstruct absolute phases, including snapshots from the old
			// admission-only implementation. A restart never buys extra time.
			prepareNightmareEntry(inst)
			if !now.Before(inst.HardDeadline) {
				continue
			}
			if !now.Before(inst.ScheduleEnd) {
				inst.State = "combat"
			}
		}
		if inst.CurrentStage < 0 {
			inst.CurrentStage = 0
		}
		if inst.PrivateClock.OperationID != "" {
			if !privateCombatClock(inst) || inst.PrivateClock.Seconds < 1 {
				continue
			}
			if inst.ClearedAt.IsZero() && !inst.PrivateClock.StartedAt.IsZero() && !inst.PrivateClock.Exit &&
				!saved.CombatDeadline.IsZero() && !now.Before(saved.CombatDeadline) {
				continue
			}
		}
		w.itemInstances[saved.RuntimeID] = inst
		if scheduledNightmare(inst) && !w.spawnNightmareProtectors(inst) {
			delete(w.itemInstances, saved.RuntimeID)
			continue
		}
		// Rebuild content from data; no old player or mob ID is trusted after a
		// process restart. A shared zone with no members remains joinable. Hell
		// Gate needs its state-machine phase restored before the generic stage
		// path, otherwise a partially solved puzzle would respawn only the entry
		// controller and silently discard the selected Lich pair.
		if nightmareWaiting(inst) {
			// No monsters exist during the admission countdown.
			inst.Remaining = 0
		} else if isDurablePrivateWaterInstance(inst) && (!inst.ExitAt.IsZero() || !inst.ClearedAt.IsZero() || inst.PrivateClock.Exit) {
			// A completed room in exit grace has no live content to respawn. The
			// ticket chain remains represented by the durable deadlines/UIDs.
			inst.Remaining = 0
		} else if _, hellGate := hellGateInstance(inst); hellGate {
			if !w.restoreHellGateRuntime(inst, saved, now) {
				delete(w.itemInstances, saved.RuntimeID)
				continue
			}
		} else {
			stages := instanceStages(&inst.Config)
			if inst.CurrentStage >= len(stages) || func() bool {
				ok, _ := w.spawnItemInstanceStage(inst, inst.CurrentStage, now, false, false)
				return !ok
			}() {
				w.removeUnpublishedItemInstanceMobs(inst)
				delete(w.itemInstances, saved.RuntimeID)
				continue
			}
		}
		if !w.spawnNightmareBoss(inst, now, false) {
			w.removeUnpublishedItemInstanceMobs(inst)
			delete(w.itemInstances, saved.RuntimeID)
			continue
		}
		if inst.PrivateClock.OperationID != "" {
			if inst.PrivateClock.StartedAt.IsZero() {
				w.startPrivateClock(inst, now)
			} else {
				w.applyPrivateClock(inst)
				if !inst.PrivateClock.Exit && !saved.CombatDeadline.IsZero() {
					setInstanceCombatDeadline(inst, saved.CombatDeadline)
				}
			}
		} else if !waterExitPhase(inst) && !scheduledNightmare(inst) && !saved.CombatDeadline.IsZero() {
			setInstanceCombatDeadline(inst, saved.CombatDeadline)
		}
		// Publish reconnect records only after the room and its content are ready.
		if len(pending) > 0 {
			if w.pendingInstanceMembers == nil {
				w.pendingInstanceMembers = make(map[string]map[string]struct{})
			}
			w.pendingInstanceMembers[saved.RuntimeID] = pending
		}
		if leader := strings.TrimSpace(saved.LeaderCharacterUID); leader != "" {
			if w.pendingInstanceLeaders == nil {
				w.pendingInstanceLeaders = make(map[string]string)
			}
			w.pendingInstanceLeaders[saved.RuntimeID] = leader
		}
		log.Printf("INSTANCE %q restored after restart", saved.RuntimeID)
	}
	w.rebuildPlayerInstanceIndex()
	w.restoreWaterGroundItems(now)
	return nil
}

// restoreHellGateRuntime reconstructs the content that can be represented by
// the durable aggregate. Entity IDs and per-mob HP are intentionally not
// trusted across a process restart; the selected variant, puzzle masks and
// phase are authoritative and are reapplied to fresh native templates.
func (w *World) restoreHellGateRuntime(inst *ItemInstance,
	saved model.InstanceRuntimeState, now time.Time) bool {
	if inst == nil {
		return false
	}
	if gate, ok := hellGateInstance(inst); ok && (gate.Version == 2 || gate.Version == 3) {
		// Existing timed snapshots predate the explicit version field. Finish
		// those runs with v2 rules; never reroll a saved single-Lich puzzle.
		switch saved.HellGateVersion {
		case 0, 2:
			gate.Version = 2
		case 3:
			if gate.Version != 3 {
				return false // A configuration rollback cannot downgrade a live puzzle.
			}
		default:
			return false
		}
	}
	if hellGateVersion2(inst) {
		return w.restoreHellGateVersion2(inst, saved, now)
	}
	switch strings.ToLower(strings.TrimSpace(saved.State)) {
	case "final":
		return w.spawnHellGateFinal(inst, now)
	case "lich_puzzle":
		inst.HellGateVariant = saved.HellGateVariant
		inst.HellGateValidLichMask = saved.HellGateValidLichMask
		if inst.HellGateValidLichMask == 0 {
			if inst.HellGateVariant == 2 {
				inst.HellGateValidLichMask = hellGateBit(1) | hellGateBit(3)
			} else {
				inst.HellGateValidLichMask = hellGateBit(2) | hellGateBit(4)
			}
		}
		// Rebuild only the unfinished quadrants. Calling the normal transition
		// helper here would respawn every wave and silently undo progress already
		// persisted in ClearedMask; a restart must never resurrect a killed wave.
		cfg, ok := hellGateInstance(inst)
		if !ok || len(cfg.Quadrants) != 4 {
			return false
		}
		// Restoration can fail after materializing one or more quadrants (for
		// example, exhausted IDs or an invalid template). Never leave that
		// partial population on the map when the caller discards the aggregate.
		fail := func() bool {
			w.removeHellGateMobs(inst)
			return false
		}
		w.removeHellGateMobs(inst)
		inst.State = "lich_puzzle"
		inst.HellGateClearedMask = saved.HellGateClearedMask
		inst.HellGateLichSpawnedMask = 0
		inst.HellGateWrongLich = saved.HellGateWrongLich
		inst.MobIDs = make(map[uint16]struct{})
		inst.MobQuadrants = make(map[uint16]uint8)
		inst.HellGateLichIDs = make(map[uint8]uint16)
		inst.Remaining = 0
		for _, q := range cfg.Quadrants {
			quadrant := uint8(q.ID)
			bit := hellGateBit(quadrant)
			if saved.HellGateClearedMask&bit != 0 {
				continue
			}
			if saved.HellGateLichSpawned&bit != 0 {
				if !w.spawnHellGateLich(inst, quadrant) {
					return fail()
				}
				continue
			}
			created, spawnedOK := w.spawnHellGateWave(inst, q.Spawns, quadrant, true)
			if !spawnedOK {
				return fail()
			}
			for _, mob := range created {
				inst.MobIDs[mob.ID] = struct{}{}
				inst.Remaining++
			}
		}
		if inst.CombatDeadline.IsZero() {
			deadline := inst.HardDeadline
			if deadline.IsZero() && inst.Config.ActiveDurationSeconds > 0 {
				deadline = now.Add(time.Duration(inst.Config.ActiveDurationSeconds) * time.Second)
			}
			setInstanceCombatDeadline(inst, deadline)
		}
		return true
	default:
		stages := instanceStages(&inst.Config)
		if len(stages) == 0 || inst.CurrentStage >= len(stages) {
			return false
		}
		ok, _ := w.spawnItemInstanceStage(inst, inst.CurrentStage, now, false, false)
		return ok
	}
}

func (w *World) instanceConfigByID(configID, runtimeID string) (model.VolatileInstance, bool) {
	configs := w.volatiles.InstanceConfigs
	if configs == nil {
		// Direct World callers may supply a catalog without the loader's index.
		configs = make(map[string]model.VolatileInstance)
		addRule := func(rule model.VolatileRule) {
			if rule.Instance != nil && rule.Instance.ID != "" {
				configs[rule.Instance.ID] = *rule.Instance
			}
		}
		addRule(w.volatiles.Default)
		for _, rule := range w.volatiles.Rules {
			addRule(rule)
		}
		for _, rule := range w.volatiles.Items {
			addRule(rule)
		}
		for _, instance := range w.volatiles.Instances {
			if instance.ID != "" {
				configs[instance.ID] = instance
			}
		}
	}
	if cfg, found := configs[configID]; found {
		return cfgCopy(cfg), true
	}
	if runtimeID == "" {
		return model.VolatileInstance{}, false
	}
	// A legacy runtime key can identify a layout only when it has one match.
	var match model.VolatileInstance
	for _, cfg := range configs {
		if instanceRuntimeKey(&cfg) != runtimeID {
			continue
		}
		if match.ID != "" {
			return model.VolatileInstance{}, false
		}
		match = cfg
	}
	if match.ID == "" {
		return model.VolatileInstance{}, false
	}
	return cfgCopy(match), true
}

func (w *World) markInstanceStateDirty() {
	if w != nil {
		w.instanceStateDirty = true
		w.criticalInstanceGeneration = &criticalInstanceGeneration{}
	}
}

// markInstanceRuntimeDirty records a change confined to one runtime (W8).
// The next flush writes only that row instead of the whole aggregate.
func (w *World) markInstanceRuntimeDirty(runtimeID string) {
	if w == nil {
		return
	}
	if w.instanceDirtyRuntimes == nil {
		w.instanceDirtyRuntimes = make(map[string]uint64)
	}
	w.instanceDirtySeq++
	w.instanceDirtyRuntimes[runtimeID] = w.instanceDirtySeq
	w.criticalInstanceGeneration = &criticalInstanceGeneration{}
}

// markInstanceGlobalsDirty records a change of the channel globals.
func (w *World) markInstanceGlobalsDirty() { w.markInstanceRuntimeDirty("") }

// instanceStateDirtyAny reports whole-aggregate or per-runtime dirt.
func (w *World) instanceStateDirtyAny() bool {
	return w != nil && (w.instanceStateDirty || len(w.instanceDirtyRuntimes) > 0)
}

func (w *World) flushInstanceStateIfDirty() {
	if w == nil || !w.instanceStateDirtyAny() {
		return
	}
	if w.criticalWrites != nil {
		if !w.shuttingDown {
			w.queueInstanceState()
		}
		// Only persistShutdownState may perform a terminal inline snapshot.
		return
	}
	if err := w.persistInstanceState(); err != nil {
		log.Printf("instance state: %v", err)
		return
	}
	w.instanceStateDirty = false
	clear(w.instanceDirtyRuntimes)
}
