package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestBossShieldPhaseSurvivesCrossingTwoThresholds(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wantGuards  int
		limitIDs    bool
		hasPriorAdd bool
	}{
		{name: "guards-defeated", wantGuards: 4},
		{name: "summon-failed", limitIDs: true},
		{name: "partial-summon", wantGuards: 1, limitIDs: true},
		{name: "prior-add-dies-during-cast", wantGuards: 4, hasPriorAdd: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := testBossConfig()
			config.Phases = append(config.Phases, model.BossPhase{HPPercent: 25, Type: model.BossTypeCaster})
			profile, err := compileBossProfile(config)
			if err != nil {
				t.Fatal(err)
			}
			w, mob, boss, clock := newBossTestWorld(t, profile, 1000)
			if tc.limitIDs {
				occupied := &Mob{Dead: true}
				for id := uint32(w.nextMobID) + uint32(tc.wantGuards); id <= uint32(^uint16(0)); id++ {
					w.mobsByID[uint16(id)] = occupied
				}
			}
			var priorAdd *Mob
			if tc.hasPriorAdd {
				w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Skeleton", SummonCount: 1})
				priorAdd = w.mobs[1]
			}
			damageBoss(w, mob, 800, 1)
			if boss.Phase != phaseIDFor(0) || boss.Pending == nil || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) == nil {
				t.Fatal("the lower threshold skipped the guard phase")
			}
			cast := boss.Pending
			if priorAdd != nil {
				w.killMobWithoutPlayer(priorAdd)
				if boss.Pending != cast || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) == nil {
					t.Fatal("a prior add's death interrupted the required cast")
				}
			}
			clock.Advance(time.Second)
			w.tickBossActions(clock.Now())
			if tc.wantGuards > 0 {
				if boss.Phase != phaseIDFor(0) || boss.addsAlive() != tc.wantGuards || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) == nil {
					t.Fatal("the guard phase ended before the guards died")
				}
				for id := range boss.Adds {
					w.killMobWithoutPlayer(w.mobsByID[id])
					if boss.addsAlive() != 0 && activeMobAffectAt(mob, bossShieldAffect, clock.Now()) == nil {
						t.Fatal("the shield ended with guards alive")
					}
				}
			}
			w.tickBossActions(clock.Now())
			if boss.Phase != phaseIDFor(1) || boss.addsAlive() != 0 || activeMobAffectAt(mob, bossShieldAffect, clock.Now()) != nil {
				t.Fatal("the deferred phase or shield did not settle")
			}
		})
	}
}
