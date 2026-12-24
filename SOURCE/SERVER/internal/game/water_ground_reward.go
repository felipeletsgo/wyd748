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

type pendingPublicGroundRelease struct {
	item          *GroundItem
	playDropSound bool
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
		x, y, ok := w.findGroundPlacementCell(reward.X, reward.Y, space, reward.Item.Index)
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

func (w *World) syncWaterGroundReward(item *GroundItem) {
	if item == nil || item.waterRewardRuntime == "" {
		return
	}
	reward, present := w.waterGroundRewards[item.waterRewardRuntime]
	if !present || reward.Item != item.Item || !reward.Expire.Equal(item.Expire) {
		return
	}
	if reward.X == item.X && reward.Y == item.Y && reward.ProtectedUntil.Equal(item.ProtectedUntil) {
		return
	}
	reward.X, reward.Y = item.X, item.Y
	reward.ProtectedUntil = item.ProtectedUntil
	w.setWaterGroundReward(item.waterRewardRuntime, reward)
	w.markInstanceRuntimeDirty(item.waterRewardRuntime)
}

func (w *World) releaseClosedInstanceGroundItems(id string) {
	if id == "" {
		return
	}
	now := w.now()
	var releaseIDs []uint16
	for gid, ground := range w.groundItems {
		if ground == nil || ground.Permanent || ground.InstanceID != id {
			continue
		}
		releaseIDs = append(releaseIDs, gid)
	}
	slices.Sort(releaseIDs)
	for _, gid := range releaseIDs {
		ground := w.groundItems[gid]
		if ground == nil || ground.Permanent || ground.InstanceID != id {
			continue
		}
		w.releaseGroundItemToPublic(ground, now, false)
	}
}

func (w *World) queuePendingPublicGroundRelease(ground *GroundItem, playDropSound bool) {
	if w == nil || ground == nil || ground.Permanent {
		return
	}
	if w.pendingPublicGroundReleases == nil {
		w.pendingPublicGroundReleases = make(map[uint16]pendingPublicGroundRelease)
	}
	prev := w.pendingPublicGroundReleases[ground.ID]
	w.pendingPublicGroundReleases[ground.ID] = pendingPublicGroundRelease{
		item:          ground,
		playDropSound: prev.playDropSound || playDropSound,
	}
}

func (w *World) retryPendingPublicGroundReleases(now time.Time) {
	if len(w.pendingPublicGroundReleases) == 0 {
		return
	}
	for _, gid := range slices.Sorted(maps.Keys(w.pendingPublicGroundReleases)) {
		pending := w.pendingPublicGroundReleases[gid]
		ground := w.groundItems[gid]
		if ground == nil || ground != pending.item || ground.Permanent || ground.InstanceID == "" {
			delete(w.pendingPublicGroundReleases, gid)
			continue
		}
		if w.itemInstances[ground.InstanceID] != nil {
			delete(w.pendingPublicGroundReleases, gid)
			continue
		}
		if w.releaseGroundItemToPublic(ground, now, pending.playDropSound) {
			delete(w.pendingPublicGroundReleases, gid)
		}
	}
}

func (w *World) releaseGroundItemToPublic(ground *GroundItem, now time.Time, playDropSound bool) bool {
	if ground == nil || ground.Permanent {
		return true
	}
	if ground.criticalReserved() || (ground.waterRewardRuntime != "" && w.criticalInstanceRuntimeReserved(ground.waterRewardRuntime)) {
		w.queuePendingPublicGroundRelease(ground, playDropSound)
		return false
	}
	w.publishItemRemove(ground)
	if groundItemExpired(ground, now) {
		delete(w.pendingPublicGroundReleases, ground.ID)
		w.expireWaterGroundReward(ground.waterRewardRuntime)
		w.unregisterGroundItem(ground)
		if w.forgetGroundDrop(ground.Item.UID) {
			w.recordGroundExpiry([]string{ground.Item.UID})
		}
		return true
	}
	x, y, ok := w.findGroundPlacementCell(ground.X, ground.Y, "", ground.Item.Index)
	if !ok {
		if ground.waterRewardRuntime != "" {
			if reward, present := w.waterGroundRewards[ground.waterRewardRuntime]; present &&
				reward.Item == ground.Item && reward.Expire.Equal(ground.Expire) {
				if !reward.ProtectedUntil.Equal(ground.ProtectedUntil) {
					reward.ProtectedUntil = ground.ProtectedUntil
					w.setWaterGroundReward(ground.waterRewardRuntime, reward)
					w.markInstanceRuntimeDirty(ground.waterRewardRuntime)
				}
				delete(w.pendingPublicGroundReleases, ground.ID)
				w.unregisterGroundItem(ground)
				if w.pendingWaterGroundRewards == nil {
					w.pendingWaterGroundRewards = make(map[string]struct{})
				}
				w.pendingWaterGroundRewards[ground.waterRewardRuntime] = struct{}{}
				return false
			}
		}
		w.queuePendingPublicGroundRelease(ground, playDropSound)
		return false
	}
	delete(w.pendingPublicGroundReleases, ground.ID)
	if x != ground.X || y != ground.Y {
		w.unregisterGroundItem(ground)
		ground.X, ground.Y = x, y
		ground.InstanceID = ""
		w.registerGroundItem(ground)
	} else {
		ground.InstanceID = ""
	}
	if playDropSound || ground.deferProtectionStart {
		w.publishItemSpawn(ground)
		w.syncWaterGroundReward(ground)
	} else {
		w.syncWaterGroundReward(ground)
		w.publishItemAppearance(ground, false)
	}
	return true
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
