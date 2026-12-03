package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestBossMitigationDoesNotOverflowWideDamage(t *testing.T) {
	w, mob, _, _ := newBossTestWorld(t, testBossProfile(t), ^uint32(0))
	for _, absorbed := range []int{0, 1, 50, 99, 100} {
		if !setMobOwnedMobAffectAt(mob, mob, bossShieldAffect, absorbed, 1, 60, w.now()) {
			t.Fatal("shield admission failed")
		}
		for _, damage := range []uint32{1, 100, 100000000, ^uint32(0)} {
			want := uint32(uint64(damage) * uint64(100-absorbed) / 100)
			if got := w.bossMitigateDamage(mob, damage); got != want {
				t.Fatalf("damage=%d absorbed=%d: got %d, want %d", damage, absorbed, got, want)
			}
		}
	}
}

func TestBossRegistrationPreservesExistingEncounter(t *testing.T) {
	profile := testBossProfile(t)
	w, mob, boss, _ := newBossTestWorld(t, profile, 1000)
	w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Skeleton", SummonCount: 1})
	if boss.addsAlive() != 1 {
		t.Fatal("add was not spawned")
	}
	if err := w.RegisterBoss(mob.ID, profile); err == nil || w.bossFor(mob.ID) != boss {
		t.Fatal("duplicate registration replaced the encounter")
	}
	w.UnregisterBoss(mob.ID)
	if len(boss.Adds) != 0 || len(w.mobsByID) != 1 {
		t.Fatal("duplicate registration orphaned an add")
	}
}

func TestBossSummonAddsRejectsMissingTemplatesAndHonorsAliveCap(t *testing.T) {
	w, mob, boss, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	initialMobCount := len(w.mobsByID)
	w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Missing Add", SummonCount: 2})
	if len(w.mobsByID) != initialMobCount || boss.addsAlive() != 0 {
		t.Fatal("missing summon template created mobs")
	}

	boss.trackAdd(65000, 0)
	w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Skeleton", SummonCount: 2, SummonMax: 1})
	if len(w.mobsByID) != initialMobCount || boss.addsAlive() != 1 {
		t.Fatal("summon exceeded an already-full alive cap")
	}
	boss.forgetAdd(65000)

	w.bossSummonAdds(boss, mob, BossActionDef{
		SummonNPC: "Skeleton", SummonCount: 4, SummonMax: 2, Message: "Adds arrive!",
	})
	if len(w.mobsByID) != initialMobCount+2 || boss.addsAlive() != 2 {
		t.Fatalf("summon cap: mobs=%d adds=%d", len(w.mobsByID), boss.addsAlive())
	}
}

func TestBossSummonStopsWhenMobIDRangeIsExhausted(t *testing.T) {
	w, mob, boss, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	for id := uint32(firstMobID); id <= uint32(^uint16(0)); id++ {
		candidate := uint16(id)
		if !isReservedNonPlayerEntityID(candidate) {
			w.mobsByID[candidate] = &Mob{ID: candidate}
		}
	}
	w.nextMobID = firstMobID
	before := len(w.mobsByID)
	w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Skeleton", SummonCount: 1})
	if len(w.mobsByID) != before || boss.addsAlive() != 0 {
		t.Fatalf("exhausted summon changed mob state: mobs=%d adds=%d", len(w.mobsByID), boss.addsAlive())
	}
}

func TestBossSummonRejectsTemplateChangedAfterStartup(t *testing.T) {
	w, mob, boss, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	w.npcs[0].Tipo = model.TipoNPC
	w.bossSummonAdds(boss, mob, BossActionDef{SummonNPC: "Skeleton", SummonCount: 1})
	if len(w.mobsByID) != 1 || boss.addsAlive() != 0 {
		t.Fatal("the edited friendly template entered the boss roster")
	}
}
