package game

import (
	"maps"
	"reflect"
	"slices"
	"time"

	"wydgo/internal/model"
)

// Departure is planned without borrowing World locks, timers or atomic fields.
// The existing membership algorithm runs on detached runtime containers; live
// entity lookups are read-only and remain on the actor, never on the worker.
type criticalInstanceDeparture struct {
	at         time.Time
	generation *criticalInstanceGeneration
	before     *World
	proposed   *World
	originals  map[string]*ItemInstance
	// scope is set when the plan writes only its participants (W8).
	scope *criticalInstanceScope
	// whole marks a plan that reads other runtimes to decide; it reserves
	// and writes the whole aggregate.
	whole bool
}

func cloneCriticalInstanceMembership(w *World) *World {
	copy := &World{
		playersByID:            w.playersByID,
		itemInstances:          make(map[string]*ItemInstance, len(w.itemInstances)),
		playerInstance:         maps.Clone(w.playerInstance),
		pendingInstanceMembers: make(map[string]map[string]struct{}, len(w.pendingInstanceMembers)),
		pendingInstanceLeaders: maps.Clone(w.pendingInstanceLeaders),
		nightmarePartyRuns:     maps.Clone(w.nightmarePartyRuns),
		hellGateRewards:        slices.Clone(w.hellGateRewards),
		runeTrackRewards:       maps.Clone(w.runeTrackRewards),
		waterGroundRewards:     maps.Clone(w.waterGroundRewards),
		gambleJackpot:          w.gambleJackpot, gamblePool: w.gamblePool,
	}
	for id, inst := range w.itemInstances {
		copy.itemInstances[id] = cloneCriticalItemInstance(inst)
	}
	for id, members := range w.pendingInstanceMembers {
		copy.pendingInstanceMembers[id] = maps.Clone(members)
	}
	return copy
}

func cloneCriticalItemInstance(inst *ItemInstance) *ItemInstance {
	if inst == nil {
		return nil
	}
	clone := *inst
	clone.RuneTrack = cloneRuneTrack(inst.RuneTrack)
	clone.Config = cfgCopy(inst.Config)
	clone.MemberIDs = slices.Clone(inst.MemberIDs)
	clone.MemberCharacterUIDs = slices.Clone(inst.MemberCharacterUIDs)
	clone.HellGatePendingRewards = slices.Clone(inst.HellGatePendingRewards)
	clone.MobIDs, clone.NPCIDs = maps.Clone(inst.MobIDs), maps.Clone(inst.NPCIDs)
	clone.NightmareProtectors = maps.Clone(inst.NightmareProtectors)
	clone.NightmareSpawns = maps.Clone(inst.NightmareSpawns)
	clone.MobQuadrants, clone.HellGateLichIDs = maps.Clone(inst.MobQuadrants), maps.Clone(inst.HellGateLichIDs)
	return &clone
}

func (w *World) prepareCriticalInstanceDeparture(p *Player) (*criticalInstanceDeparture, error) {
	member := false
	for _, inst := range w.itemInstances {
		if itemInstanceHasMember(inst, p.ID) {
			member = true
			break
		}
	}
	if !member {
		// A stale space index must not silently become a public teleport.
		if w.playerRuntimeInstanceID(p.ID) != "" {
			return nil, errCriticalPersistenceIdentity
		}
		return nil, nil
	}
	// The queue refuses a write whose runtime is reserved (W8); only a
	// whole-aggregate write blocks every departure here.
	if w.criticalInstanceWholeReserved() {
		return nil, instanceConflict.busy()
	}
	return w.planCriticalInstanceDeparture(p.ID, false), nil
}

func (w *World) planCriticalInstanceDeparture(playerID uint16, preservePrivateWater bool) *criticalInstanceDeparture {
	plan := &criticalInstanceDeparture{
		at: w.now(), generation: w.criticalInstanceGeneration,
		before: cloneCriticalInstanceMembership(w), proposed: cloneCriticalInstanceMembership(w),
		originals: maps.Clone(w.itemInstances),
	}
	plan.proposed.detachPlayerFromItemInstancesMode(playerID, plan.at, preservePrivateWater)
	return plan
}

func (plan *criticalInstanceDeparture) check(w *World) error {
	if plan == nil {
		return nil
	}
	if plan.scope != nil {
		return plan.checkScoped(w)
	}
	current := cloneCriticalInstanceMembership(w)
	current.runeTrackRewards = plan.before.runeTrackRewards // live, see computeScope
	if w.criticalInstanceGeneration != plan.generation || !maps.Equal(w.itemInstances, plan.originals) ||
		!reflect.DeepEqual(current.itemInstances, plan.before.itemInstances) ||
		!maps.Equal(current.playerInstance, plan.before.playerInstance) ||
		!reflect.DeepEqual(current.pendingInstanceMembers, plan.before.pendingInstanceMembers) ||
		!maps.Equal(current.pendingInstanceLeaders, plan.before.pendingInstanceLeaders) ||
		!maps.Equal(current.nightmarePartyRuns, plan.before.nightmarePartyRuns) ||
		!reflect.DeepEqual(current.instanceStateSnapshotAt(plan.at), plan.before.instanceStateSnapshotAt(plan.at)) {
		return errCriticalPersistenceIdentity
	}
	return nil
}

func (plan *criticalInstanceDeparture) snapshot() *model.InstanceStateSnapshot {
	if plan == nil {
		return nil
	}
	return plan.proposed.instanceStateSnapshotAt(plan.at)
}

func (plan *criticalInstanceDeparture) install(w *World) {
	if plan == nil {
		return
	}
	if plan.scope != nil {
		plan.installScoped(w)
		return
	}
	// Preserve runtime pointer identities held by mobs and other actor consumers.
	if w.itemInstances == nil {
		w.itemInstances = make(map[string]*ItemInstance)
	}
	for id := range w.itemInstances {
		if _, present := plan.proposed.itemInstances[id]; !present {
			delete(w.itemInstances, id)
		}
	}
	for id, inst := range plan.proposed.itemInstances {
		if inst != nil {
			if existing := w.itemInstances[id]; existing != nil {
				*existing = *inst
			} else {
				w.itemInstances[id] = inst
			}
		}
	}
	w.playerInstance = plan.proposed.playerInstance
	w.pendingInstanceMembers = plan.proposed.pendingInstanceMembers
	w.pendingInstanceLeaders = plan.proposed.pendingInstanceLeaders
	w.nightmarePartyRuns = plan.proposed.nightmarePartyRuns
	w.hellGateRewards = plan.proposed.hellGateRewards
	w.waterGroundRewards = plan.proposed.waterGroundRewards
	w.markInstanceStateDirty()
	// This write covers the complete retained aggregate, including prior dirt.
	w.instanceStateDirty = false
}
