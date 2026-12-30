package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestBossSummonLimitsUseConfiguredGroups(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "empty-encounter"
		if existing {
			name = "first-group-at-cap"
		}
		t.Run(name, func(t *testing.T) {
			config := testBossConfig()
			// Reuse the same template to distinguish groups from NPC types.
			config.Summons = []model.BossSummon{
				{NPC: "Skeleton", Count: 2, MaxAlive: 2},
				{NPC: "Skeleton", Count: 1, MaxAlive: 1},
			}
			profile, err := compileBossProfile(config)
			if err != nil {
				t.Fatal(err)
			}
			w, mob, boss, clock := newBossTestWorld(t, profile, 1000)
			var first, second BossActionDef
			for _, action := range profile.Actions {
				if action.Kind != ActionSummon || len(action.ExtraSummons) != 0 {
					continue
				}
				if action.SummonCount == 2 {
					first = action
				} else {
					second = action
				}
			}
			if first.ID == 0 || second.ID == 0 {
				t.Fatal("fixture is missing the routine summon actions")
			}
			if existing {
				w.bossSummonAdds(boss, mob, first)
			}
			damageBoss(w, mob, 450, 1)
			clock.Advance(time.Second)
			w.tickBossActions(clock.Now())
			if boss.Phase != phaseIDFor(0) || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) == nil || boss.addsAlive() != 3 {
				t.Fatalf("shield phase did not fill both groups once: phase=%d adds=%d", boss.Phase, boss.addsAlive())
			}
			w.bossSummonAdds(boss, mob, first)
			w.bossSummonAdds(boss, mob, second)
			if boss.addsAlive() != 3 {
				t.Fatal("routine actions exceeded the shield phase groups' limits")
			}
			w.killMobWithoutPlayer(w.mobs[1])
			settleWrites(w) // First member of the first group.
			w.bossSummonAdds(boss, mob, second)
			if boss.addsAlive() != 2 {
				t.Fatal("second group used the first group's open slot")
			}
			w.bossSummonAdds(boss, mob, first)
			if boss.addsAlive() != 3 {
				t.Fatal("first group did not refill its slot")
			}
			for id := range boss.Adds {
				w.killMobWithoutPlayer(w.mobsByID[id])
			}
			if boss.addsAlive() != 0 || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) != nil {
				t.Fatal("shield did not fall after both groups died")
			}
		})
	}
}
