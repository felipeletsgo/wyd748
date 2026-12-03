package game

import (
	"maps"
	"slices"
	"time"

	"wydgo/internal/model"
)

// A claim-only row outlives the room until the scroll is collected or expires.
const waterGroundRewardOnly = "water_ground_reward"

type waterGroundReward struct {
	configID string
	model.WaterGroundReward
}

func (w *World) setWaterGroundReward(runtimeID string, reward waterGroundReward) {
	if w.waterGroundRewards == nil {
		w.waterGroundRewards = make(map[string]waterGroundReward)
	}
	w.waterGroundRewards[runtimeID] = reward
}

func (w *World) retainWaterGroundReward(inst *ItemInstance, runtimeID string, item *GroundItem) bool {
	if !isDurablePrivateWaterInstance(inst) {
		return true
	}
	if item.OwnerUID == "" || item.Item.UID == "" || w.waterGroundRewards[runtimeID].Item.UID != "" {
		return false
	}
	item.waterRewardRuntime = runtimeID
	w.setWaterGroundReward(runtimeID, waterGroundReward{configID: inst.Config.ID,
		WaterGroundReward: model.WaterGroundReward{Item: item.Item, X: item.X, Y: item.Y,
			OwnerUID: item.OwnerUID, ProtectedUntil: item.ProtectedUntil, Expire: item.Expire}})
	return true
}

func (w *World) loadWaterGroundReward(saved model.InstanceRuntimeState) {
	reward := saved.WaterGroundReward
	if reward == nil || reward.Item.Index == 0 || reward.Item.UID == "" || reward.OwnerUID == "" {
		return
	}
	if _, present := w.waterGroundRewards[saved.RuntimeID]; present {
		return
	}
	w.setWaterGroundReward(saved.RuntimeID, waterGroundReward{configID: saved.ConfigID, WaterGroundReward: *reward})
	if w.pendingWaterGroundRewards == nil {
		w.pendingWaterGroundRewards = make(map[string]struct{})
	}
	w.pendingWaterGroundRewards[saved.RuntimeID] = struct{}{}
}

// Restore only claims without a live object. Preserve their original expiry
// while waiting for a free cell or a ground ID.
func (w *World) restoreWaterGroundItems(now time.Time) {
	if len(w.pendingWaterGroundRewards) == 0 || now.Before(w.nextWaterRewardRestore) {
		return
	}
	w.nextWaterRewardRestore = now.Add(time.Second)
	for _, runtimeID := range slices.Sorted(maps.Keys(w.pendingWaterGroundRewards)) {
		if w.criticalInstanceRuntimeReserved(runtimeID) {
			continue
		}
		reward := w.waterGroundRewards[runtimeID]
		if !now.Before(reward.Expire) {
			w.expireWaterGroundReward(runtimeID)
			delete(w.pendingWaterGroundRewards, runtimeID)
			continue
		}
		space := ""
		if w.itemInstances[runtimeID] != nil {
			space = runtimeID
		}
		x, y, ok := w.emptyGroundCell(reward.X, reward.Y, space)
		if !ok {
			continue
		}
		id, ok := w.allocGroundItemID(reward.Item.Index)
		if !ok {
			continue
		}
		item := &GroundItem{ID: id, Item: reward.Item, X: x, Y: y, InstanceID: space, Expire: reward.Expire,
			OwnerUID: reward.OwnerUID, ProtectedUntil: reward.ProtectedUntil,
			waterRewardRuntime: runtimeID, waterRewardRestored: true}
		w.registerGroundItem(item)
		delete(w.pendingWaterGroundRewards, runtimeID)
		w.publishItemSpawn(item)
	}
}

func (w *World) expireWaterGroundReward(runtimeID string) {
	if _, present := w.waterGroundRewards[runtimeID]; present {
		delete(w.waterGroundRewards, runtimeID)
		w.markInstanceRuntimeDirty(runtimeID)
	}
}

func (w *World) groundPickupAllowed(p *Player, item *GroundItem, now time.Time) bool {
	if item.waterRewardRuntime != "" && !now.Before(item.Expire) {
		return false
	}
	if groundItemClaimable(p, item, now) {
		return true
	}
	if item.waterRewardRestored && p.Party != nil {
		// A party is process-local. Rejoined players use the owner's live party.
		owner := w.playerByCharacterUID(item.OwnerUID)
		return owner != nil && owner.Party == p.Party
	}
	return false
}

// takeWaterGroundReward is called only on the live actor or a detached plan.
func (w *World) takeWaterGroundReward(item *GroundItem) (waterGroundReward, bool) {
	reward, present := w.waterGroundRewards[item.waterRewardRuntime]
	if !present || reward.Item != item.Item || !reward.Expire.Equal(item.Expire) {
		return waterGroundReward{}, false
	}
	delete(w.waterGroundRewards, item.waterRewardRuntime)
	return reward, true
}

func (w *World) saveGroundPickup(p *Player, item *GroundItem) error {
	if item.waterRewardRuntime == "" {
		return w.saveAccount(p.Account)
	}
	if _, transactional := w.store.(instanceRuntimeTransactionStore); !transactional {
		return errCriticalPersistenceIdentity
	}
	reward, ok := w.takeWaterGroundReward(item)
	if !ok {
		return errCriticalPersistenceIdentity
	}
	if err := w.saveAccountsAndInstanceState(p.Account); err != nil {
		w.setWaterGroundReward(item.waterRewardRuntime, reward)
		return err
	}
	return nil
}
