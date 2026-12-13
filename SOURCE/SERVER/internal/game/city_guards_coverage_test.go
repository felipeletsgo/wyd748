package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestCityGuardAttackKillsHostileMobWithoutPlayerReward(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	guard := &Mob{
		ID: 1000, X: 100, Y: 100, HP: 500, TargetID: 1001,
		Def: &model.NPCDef{Tipo: model.TipoNPC, CombatRole: "city_guard", Score: &model.Score{
			Attack: 5000, Str: 5000, Dex: 5000, Level: 500, MaxMP: 100,
		}},
	}
	target := &Mob{ID: 1001, X: 101, Y: 100, HP: 1, Def: testNPCDef(model.Score{MaxHP: 1, CurHP: 1})}
	w := testSpatialWorld([]*Mob{guard, target})
	w.rng = fixedRNG{value: 0}

	w.cityGuardAttack(guard, now)
	if !target.Dead || target.HP != 0 || guard.TargetID != 0 {
		t.Fatalf("lethal city defense left target alive or retained it: dead=%v HP=%d target=%d",
			target.Dead, target.HP, guard.TargetID)
	}
	if !guard.NextAttack.Equal(now.Add(mobAttackInterval)) {
		t.Fatalf("next attack=%v, want %v", guard.NextAttack, now.Add(mobAttackInterval))
	}
}

func TestCityGuardAttackRejectsStaleAndFriendlyTargets(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name   string
		target *Mob
	}{
		{name: "missing target"},
		{name: "friendly NPC", target: &Mob{ID: 1001, X: 101, Y: 100, HP: 100,
			Def: &model.NPCDef{Tipo: model.TipoNPC, Score: &model.Score{MaxHP: 100}}}},
		{name: "private instance monster", target: &Mob{ID: 1001, X: 101, Y: 100, HP: 100,
			InstanceID: "private", Def: testNPCDef(model.Score{MaxHP: 100, CurHP: 100})}},
	} {
		t.Run(test.name, func(t *testing.T) {
			guard := &Mob{ID: 1000, X: 100, Y: 100, TargetID: 1001,
				Def: &model.NPCDef{Tipo: model.TipoNPC, CombatRole: "city_guard", Score: &model.Score{Attack: 100}}}
			if test.target == nil {
				guard.TargetID = 9999
			}
			mobs := []*Mob{guard}
			if test.target != nil {
				mobs = append(mobs, test.target)
			}
			w := testSpatialWorld(mobs)
			w.cityGuardAttack(guard, now)
			if !guard.NextAttack.IsZero() || test.target != nil && (test.target.Dead || test.target.HP != 100) {
				t.Fatal("city guard attacked a stale, friendly or private-space target")
			}
		})
	}
}

func TestCityGuardMovesTowardHostileMobInsideHomeLeash(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	guard := &Mob{ID: 1000, X: 100, Y: 100, HP: 500, TargetID: 1001,
		Def: &model.NPCDef{Tipo: model.TipoNPC, CombatRole: "city_guard", Score: &model.Score{MaxHP: 500, AttackRun: 1}}}
	guard.Segments[0] = model.GenerSegment{X: guard.X, Y: guard.Y}
	target := &Mob{ID: 1001, X: guard.X + uint16(mobAttackRange+1), Y: guard.Y, HP: 1000,
		Def: testNPCDef(model.Score{MaxHP: 1000, CurHP: 1000})}
	w := testSpatialWorld([]*Mob{guard, target})
	w.terrain = loadedFlatTerrain()
	w.mobsByID[guard.ID], w.mobsByID[target.ID] = guard, target
	before := chebyshev(guard.X, guard.Y, target.X, target.Y)

	w.tickCityGuard(guard, now, true)

	if guard.TargetID != target.ID || chebyshev(guard.X, guard.Y, target.X, target.Y) >= before {
		t.Fatalf("guard did not approach valid target: target=%d position=(%d,%d) distance=%d before=%d",
			guard.TargetID, guard.X, guard.Y, chebyshev(guard.X, guard.Y, target.X, target.Y), before)
	}
}

func TestCityGuardReturnsToHomeWhenOutsideLeash(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	guard := &Mob{ID: 1000, X: 150, Y: 100, HP: 500, TargetID: 1001,
		Def: &model.NPCDef{Tipo: model.TipoNPC, CombatRole: "city_guard", Score: &model.Score{MaxHP: 500, AttackRun: 1}}}
	guard.Segments[0] = model.GenerSegment{X: 100, Y: 100}
	w := testSpatialWorld([]*Mob{guard})
	w.terrain = loadedFlatTerrain()
	w.mobsByID[guard.ID] = guard

	w.tickCityGuard(guard, now, true)

	if guard.TargetID != 0 || chebyshev(guard.X, guard.Y, 100, 100) >= 50 {
		t.Fatalf("guard did not return home: target=%d position=(%d,%d)", guard.TargetID, guard.X, guard.Y)
	}
}

func TestCityGuardNonlethalAttackRetainsTarget(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	guard := &Mob{ID: 1000, X: 100, Y: 100, HP: 500, TargetID: 1001,
		Def: &model.NPCDef{Tipo: model.TipoNPC, CombatRole: "city_guard", Score: &model.Score{Attack: 10, Str: 500, MaxHP: 500}}}
	target := &Mob{ID: 1001, X: 101, Y: 100, HP: 10000,
		Def: testNPCDef(model.Score{MaxHP: 10000, CurHP: 10000})}
	viewer, _ := networkedTestPlayer(2, "Observer", 100, 100)
	viewer.Visible[guard.ID] = struct{}{}
	w := testSpatialWorld([]*Mob{guard, target}, viewer)
	w.terrain = loadedFlatTerrain()
	w.mobsByID[guard.ID], w.mobsByID[target.ID] = guard, target
	w.rng = fixedRNG{value: 0}

	w.cityGuardAttack(guard, now)

	// Attack 10 at 99% gives 9. Low damage smoothing yields 18 despite STR 500.
	if target.HP != 10000-18 || guard.TargetID != target.ID || !guard.NextAttack.Equal(now.Add(mobAttackInterval)) || viewer.Session.QueuedPacketsForTest() != 1 {
		t.Fatalf("nonlethal guard hit state: targetHP=%d target=%d nextAttack=%v packets=%d",
			target.HP, guard.TargetID, guard.NextAttack, viewer.Session.QueuedPacketsForTest())
	}
}
