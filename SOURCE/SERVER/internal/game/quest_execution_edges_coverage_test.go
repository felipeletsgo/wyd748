package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
)

func TestExecuteQuestRejectionsPreserveCharacterAndCounters(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Player, *model.QuestDef)
	}{
		{
			name: "already completed",
			setup: func(p *Player, quest *model.QuestDef) {
				markQuestCompleted(p.Char, quest.ID)
			},
		},
		{
			name: "requirements changed before confirmation",
			setup: func(_ *Player, quest *model.QuestDef) {
				quest.Requires.MinLevel = 10
			},
		},
		{
			name: "teleport destination became unavailable",
			setup: func(_ *Player, quest *model.QuestDef) {
				quest.Rewards.Teleport = &model.QuestTeleport{X: 0, Y: 2100}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newZoneTestWorld()
			store := &atomicCharStateMemoryStore{}
			w.store = store
			p := addZonePlayer(w, 1, 2100, 2100, 500)
			p.Char.UID = "quest-execution-edge"
			claimPlayers(w)
			p.SpecialCoins = map[string]uint32{"entry": 3}
			quest := simpleQuest(901, "Keeper")
			tc.setup(p, &quest)
			beforeChar := cloneCharacterState(p.Char)
			beforeCounters := copyCounters(p)

			w.executeQuest(p.Session, p, &Mob{}, &quest)

			if !reflect.DeepEqual(*p.Char, beforeChar) || !reflect.DeepEqual(p.SpecialCoins, beforeCounters) ||
				p.X != 2100 || p.Y != 2100 || store.atomicSaves != 0 {
				t.Fatalf("rejected quest changed state: char=%+v counters=%v pos=(%d,%d) saves=%d",
					p.Char, p.SpecialCoins, p.X, p.Y, store.atomicSaves)
			}
			if p.Session.QueuedPacketsForTest() == 0 {
				t.Fatal("rejected quest did not explain or resynchronize the result")
			}
		})
	}
}

func TestExecuteQuestMutationFailuresRollBackAllState(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Player, *model.QuestDef)
	}{
		{
			name: "duplicate consumption exceeds the rechecked stack",
			setup: func(p *Player, quest *model.QuestDef) {
				p.Char.Inv[0] = model.Item{Index: 700}
				quest.Consumes = []model.QuestItem{{Index: 700}, {Index: 700}}
			},
		},
		{
			name: "quest consumes the recharge item first",
			setup: func(p *Player, quest *model.QuestDef) {
				p.Char.Inv[0] = model.Item{Index: 700}
				quest.Consumes = []model.QuestItem{{Index: 700}}
				quest.ConsumeCounters = map[string]uint32{"entry": 1}
				quest.Recharge = &model.QuestRecharge{Item: 700, Counter: "entry", Amount: 1}
			},
		},
		{
			name: "second reward cannot use the same released slot",
			setup: func(p *Player, quest *model.QuestDef) {
				for i := range model.PlayerCarrySlots {
					p.Char.Inv[i] = model.Item{Index: 1}
				}
				p.Char.Inv[0] = model.Item{Index: 700}
				quest.Consumes = []model.QuestItem{{Index: 700}}
				quest.Rewards.Items = []model.QuestItem{{Index: 701}, {Index: 702}}
			},
		},
		{
			name: "oversized second reward cannot be truncated",
			setup: func(_ *Player, quest *model.QuestDef) {
				quest.Rewards.Items = []model.QuestItem{{Index: 701}, {Index: 702, Amount: model.MaxQuestRewardStack + 1}}
			},
		},
		{
			name: "refine reward has no equipped item",
			setup: func(_ *Player, quest *model.QuestDef) {
				quest.Rewards.Refine = &model.QuestRefine{Slot: 6, Sanc: 7}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newZoneTestWorld()
			store := &atomicCharStateMemoryStore{}
			w.store = store
			p := addZonePlayer(w, 1, 2100, 2100, 500)
			p.Char.UID = "quest-mutation-edge"
			claimPlayers(w)
			p.Char.Gold = 100
			p.SpecialCoins = map[string]uint32{"entry": 0}
			quest := simpleQuest(902, "Keeper")
			quest.Requires.Gold = 25
			quest.Rewards.Gold = 50
			quest.Rewards.Counters = map[string]uint32{"reward": 4}
			tc.setup(p, &quest)
			beforeChar := cloneCharacterState(p.Char)
			beforeCounters := copyCounters(p)

			w.executeQuest(p.Session, p, &Mob{}, &quest)

			if !reflect.DeepEqual(*p.Char, beforeChar) || !reflect.DeepEqual(p.SpecialCoins, beforeCounters) ||
				store.atomicSaves != 0 || questCompleted(p.Char, quest.ID) {
				t.Fatalf("failed quest left partial mutations: char=%+v counters=%v saves=%d",
					p.Char, p.SpecialCoins, store.atomicSaves)
			}
			if p.Session.QueuedPacketsForTest() == 0 {
				t.Fatal("failed quest did not explain its rejection")
			}
		})
	}
}

func TestExecuteQuestCapsOversizedGoldAndKeepsFullStack(t *testing.T) {
	w := newZoneTestWorld()
	st := &atomicCharStateMemoryStore{}
	w.store = st
	p := addZonePlayer(w, 1, 2100, 2100, 500)
	p.Char.UID, p.Char.Gold = "quest-limits", 100
	claimPlayers(w)
	quest := simpleQuest(904, "Keeper")
	quest.Rewards.Gold = ^uint32(0)
	quest.Rewards.Items = []model.QuestItem{{Index: 701, Amount: model.MaxQuestRewardStack}}

	w.executeQuest(p.Session, p, &Mob{}, &quest)
	settleWrites(w)

	if st.atomicSaves != 1 {
		t.Fatalf("save count = %d, want 1", st.atomicSaves)
	}
	for _, ch := range []*model.Char{p.Char, &st.accountSnapshot.Chars[0]} {
		if ch.Gold != maxCharacterGold || ch.Inv[0].Index != 701 || itemStackAmount(ch.Inv[0]) != model.MaxQuestRewardStack {
			t.Fatalf("invalid reward: gold=%d item=%+v", ch.Gold, ch.Inv[0])
		}
	}
}

func TestExecuteQuestCapsGoldAndPublishesCelestialCytheraMilestone(t *testing.T) {
	w := newZoneTestWorld()
	store := &atomicCharStateMemoryStore{}
	w.store = store
	p := addZonePlayer(w, 1, 2100, 2100, 500)
	p.Char.UID = "quest-cythera"
	claimPlayers(w)
	*p.Char = *celestialCharacter("subcelestial", 119)
	p.Char.UID = "quest-cythera"
	p.Char.CelestialLevel40Unlocked = true
	p.Char.CelestialLevel90Unlocked = true
	p.Char.Exp = celestialNextLevel[119]
	p.Char.Gold = maxCharacterGold - 5
	p.Char.Equip[1] = model.Item{Index: 3500}
	quest := simpleQuest(903, "Keeper")
	quest.Rewards.Gold = 10
	// Quest experience uses the global rate, as the quest items do.
	w.gameplay.EXPRatePercent = 200
	quest.Rewards.Exp = (celestialNextLevel[120] - p.Char.Exp + 1) / 2

	w.executeQuest(p.Session, p, &Mob{}, &quest)
	settleWrites(w)

	if store.atomicSaves != 1 || p.Char.Score.Level != 120 || p.Char.CelestialCytheraTier != 1 ||
		p.Char.Equip[1].Eff != [6]byte{3, 30, 4, 40} || p.Char.Gold != maxCharacterGold {
		t.Fatalf("quest milestone result: saves=%d level=%d tier=%d cythera=%+v gold=%d",
			store.atomicSaves, p.Char.Score.Level, p.Char.CelestialCytheraTier, p.Char.Equip[1], p.Char.Gold)
	}
	if p.Session.QueuedPacketsForTest() == 0 {
		t.Fatal("committed quest did not publish the cythera and reward state")
	}
}
