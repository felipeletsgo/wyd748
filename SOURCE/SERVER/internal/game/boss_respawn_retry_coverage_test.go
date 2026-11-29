package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestBossRespawnSkipsActiveAndUnscheduledBosses(t *testing.T) {
	w, clock := bossSpawnTestWorld()
	if err := w.spawnConfiguredBosses(); err != nil {
		t.Fatal(err)
	}
	state := w.bossSpawns[0]
	activeID := state.mobID
	state.respawnAt = clock.Now().Add(-time.Second)
	w.tickBossRespawns(clock.Now())
	if state.mobID != activeID {
		t.Fatal("active boss was replaced by a duplicate respawn")
	}

	state.respawnAt = time.Time{}
	w.tickBossRespawns(clock.Now().Add(24 * time.Hour))
	if state.mobID != activeID || !state.respawnAt.IsZero() {
		t.Fatal("unscheduled boss changed during respawn scan")
	}
}

func TestBossRespawnRetriesAfterMobIDExhaustion(t *testing.T) {
	w, _ := bossSpawnTestWorld()
	if err := w.spawnConfiguredBosses(); err != nil {
		t.Fatal(err)
	}
	state := w.bossSpawns[0]
	first := w.mobsByID[state.mobID]
	if w.onBossMobKilled(first) != state {
		t.Fatal("boss death did not schedule its respawn")
	}
	w.removeMobInstance(first)

	for id := uint32(firstMobID); id <= uint32(^uint16(0)); id++ {
		candidate := uint16(id)
		if !isReservedNonPlayerEntityID(candidate) {
			w.mobsByID[candidate] = &Mob{ID: candidate}
		}
	}
	due := state.respawnAt
	w.tickBossRespawns(due)
	wantRetry := due.Add(time.Minute)
	if state.mobID != 0 || !state.respawnAt.Equal(wantRetry) {
		t.Fatalf("exhausted respawn state: mob=%d retry=%v want=%v", state.mobID, state.respawnAt, wantRetry)
	}

	for id := range w.mobsByID {
		delete(w.mobsByID, id)
	}
	w.tickBossRespawns(wantRetry)
	if state.mobID == 0 || !state.respawnAt.IsZero() || w.bossFor(state.mobID) == nil {
		t.Fatalf("boss did not recover after ID became available: mob=%d retry=%v", state.mobID, state.respawnAt)
	}
	if w.mobsByID[state.mobID].Def.Tipo != model.TipoMonstro {
		t.Fatal("retried boss lost its hostile definition")
	}
}
