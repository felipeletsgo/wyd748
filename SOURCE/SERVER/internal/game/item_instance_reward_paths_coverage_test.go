package game

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

func instanceRewardCoverageFixture(t *testing.T) (*World, *Player, *ItemInstance, *guildFlowStore, *fakeClock) {
	t.Helper()
	w, leader, _, st, clock := instanceTestWorld()
	w.onUseItem(leader.Session, useItemPacket(0, 0))
	settleWrites(w)
	inst := w.itemInstances["water-normal-1"]
	if inst == nil {
		t.Fatal("Water fixture did not create its instance")
	}
	return w, leader, inst, st, clock
}

func TestGrantItemInstanceRewardRejectsMissingStateAndSkipsDuplicates(t *testing.T) {
	w, _, inst, _, clock := instanceRewardCoverageFixture(t)
	now := clock.Now()

	if w.queueCriticalInstanceReward(nil, now) == nil {
		t.Fatal("nil instance received a reward")
	}

	inst.RewardGranted = true
	if w.queueCriticalInstanceReward(inst, now) == nil {
		t.Fatal("a duplicate reward was accepted")
	}

	inst.RewardGranted = false
	delete(w.playersByID, inst.LeaderID)
	if completeRoom(w, inst, now) {
		t.Fatal("reward was granted without an active leader")
	}
	if inst.RewardGranted || !inst.ExitAt.IsZero() {
		t.Fatal("rejected reward changed the instance completion state")
	}
}

func TestGrantItemInstanceRewardPersistsRewardlessCompletionAndRollsBackFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
	}{
		{name: "committed"},
		{name: "save failure", failure: errors.New("instance state unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _, inst, st, clock := instanceRewardCoverageFixture(t)
			inst.Config.RewardItem = 0
			st.err = tc.failure
			now := clock.Now()

			ok := completeRoom(w, inst, now)
			if tc.failure != nil {
				if ok || inst.RewardGranted || !inst.ExitAt.IsZero() {
					t.Fatal("failed state persistence retained the reward marker or exit deadline")
				}
				return
			}
			if !ok || !inst.RewardGranted || !inst.ExitAt.Equal(now.Add(10*time.Second)) {
				t.Fatalf("rewardless completion did not persist its exit grace: %+v", inst)
			}
		})
	}
}

func TestGrantItemInstanceRewardRollsBackAccountRewardOnPersistenceFailure(t *testing.T) {
	w, leader, inst, st, clock := instanceRewardCoverageFixture(t)
	st.err = errors.New("account and instance transaction rejected")
	before := accountStateSnapshot(leader.Account)
	now := clock.Now()

	ok := completeRoom(w, inst, now)
	if ok ||
		!reflect.DeepEqual(accountStateSnapshot(leader.Account), before) || inst.RewardGranted ||
		!inst.ExitAt.IsZero() {
		t.Fatal("failed account reward persistence changed the character or completion state")
	}
}

func TestGrantItemInstanceRewardUsesAndRollsBackGroundFallback(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
	}{
		{name: "committed"},
		{name: "save failure", failure: errors.New("ground reward transaction rejected")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, leader, inst, st, clock := instanceRewardCoverageFixture(t)
			for slot := range leader.Char.Inv[:model.PlayerCarrySlots] {
				leader.Char.Inv[slot] = model.Item{Index: uint16(500 + slot)}
			}
			st.err = tc.failure
			now := clock.Now()

			ok := completeRoom(w, inst, now)
			if tc.failure != nil {
				if ok || len(w.groundItems) != 0 ||
					inst.RewardGranted || !inst.ExitAt.IsZero() {
					t.Fatal("failed ground reward persistence left a visible drop or completion state")
				}
				return
			}
			if !ok || !inst.RewardGranted ||
				!inst.ExitAt.Equal(now.Add(10*time.Second)) || len(w.groundItems) != 1 {
				t.Fatalf("full-inventory reward did not use ground fallback: ok=%v instance=%+v drops=%d",
					ok, inst, len(w.groundItems))
			}
			for _, drop := range w.groundItems {
				if drop.Item.Index != inst.Config.RewardItem || drop.Item.UID == "" ||
					drop.InstanceID != inst.RuntimeID || drop.OwnerUID != leader.Char.UID {
					t.Fatalf("ground reward has wrong identity or ownership: %+v", drop)
				}
			}
		})
	}
}

func TestGrantItemInstanceRewardRejectsUnavailableGroundCell(t *testing.T) {
	w, leader, inst, st, clock := instanceRewardCoverageFixture(t)
	for slot := range leader.Char.Inv[:model.PlayerCarrySlots] {
		leader.Char.Inv[slot] = model.Item{Index: uint16(500 + slot)}
	}
	for y := int(leader.Y) - 1; y <= int(leader.Y)+1; y++ {
		for x := int(leader.X) - 1; x <= int(leader.X)+1; x++ {
			id := uint16(40000 + (y-int(leader.Y)+1)*3 + x - int(leader.X) + 1)
			w.registerGroundItem(&GroundItem{ID: id, X: uint16(x), Y: uint16(y), InstanceID: inst.RuntimeID})
		}
	}
	before := accountStateSnapshot(leader.Account)
	beforeDrops := len(w.groundItems)

	if completeRoom(w, inst, clock.Now()) {
		t.Fatal("reward was granted without an available ground cell")
	}
	if !reflect.DeepEqual(accountStateSnapshot(leader.Account), before) || len(w.groundItems) != beforeDrops ||
		inst.RewardGranted || !inst.ExitAt.IsZero() || st.saves != 0 {
		t.Fatal("unavailable ground cell changed the account, drops, persistence, or completion state")
	}
}
