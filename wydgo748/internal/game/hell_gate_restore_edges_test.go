package game

import (
	"strconv"
	"testing"

	"wydgo/internal/model"
)

func TestRestoreHellGateVersion2RestoresPreparingEntryAndCorridors(t *testing.T) {
	t.Run("preparing clears transient remaining count", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.Remaining = 17
		if !w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "preparing"}, clock.Now()) || inst.Remaining != 0 {
			t.Fatal("preparing state did not restore without stale encounter actors")
		}
	})

	t.Run("entry restores its opening wave", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		if !w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "entry"}, clock.Now()) || len(inst.MobIDs) == 0 {
			t.Fatal("entry state did not recreate its controller wave")
		}
	})

	t.Run("invalid entry template fails", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		inst.Config.Stages[0].Spawns[0].NPC = "missing-entry-template"
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "entry"}, clock.Now()) {
			t.Fatal("entry restore accepted a missing monster template")
		}
	})

	t.Run("corridors restore with a valid selected room", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		inst.HellGateVariant = 2
		if !w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "corridors"}, clock.Now()) ||
			inst.State != "corridors" || len(inst.MobIDs) == 0 {
			t.Fatal("corridor restore did not recreate unresolved corridor bosses")
		}
	})

	t.Run("corridors reject an invalid selected room", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		inst.HellGateVariant = 4
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "corridors"}, clock.Now()) {
			t.Fatal("corridor restore accepted a variant outside the configured rooms")
		}
	})
}

func TestRestoreHellGateVersion2RestoresProtectionState(t *testing.T) {
	t.Run("missing saved protector health fails", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "protection"}, clock.Now()) {
			t.Fatal("restore recreated a protector without saved health")
		}
	})

	t.Run("granted reward restores completed protection", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		inst.Remaining = 30
		saved := model.InstanceRuntimeState{State: "protection", HellGateDionysHP: 500, RewardGranted: true}
		if !w.restoreHellGateVersion2(inst, saved, clock.Now()) || inst.Remaining != 0 || len(inst.NPCIDs) != 0 {
			t.Fatal("completed protection restored transient actors or a stale remaining count")
		}
	})

	t.Run("unsettled reward restores living protector", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		w.removeHellGateMobs(inst)
		inst.HellGateDionysHP = 1700
		saved := model.InstanceRuntimeState{State: "protection", HellGateDionysHP: 1700}
		if !w.restoreHellGateVersion2(inst, saved, clock.Now()) || !w.hellGateDionysAlive(inst) {
			t.Fatal("unsettled protection did not restore the saved living protector")
		}
	})
}

func TestRestoreHellGateVersion2RebuildsLichPuzzleAndRejectsBrokenRooms(t *testing.T) {
	t.Run("unresolved rooms respawn their waves", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.HellGateValidLichMask = hellGateBit(1)
		saved := model.InstanceRuntimeState{State: "lich_puzzle"}
		if !w.restoreHellGateVersion2(inst, saved, clock.Now()) || len(inst.MobIDs) == 0 || inst.Remaining == 0 {
			t.Fatal("unresolved room waves were not restored")
		}
	})

	t.Run("saved lich respawns its room actor", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.HellGateValidLichMask = hellGateBit(1)
		inst.HellGateLichSpawnedMask = hellGateBit(1)
		saved := model.InstanceRuntimeState{State: "lich_puzzle", HellGateLichSpawned: hellGateBit(1)}
		if !w.restoreHellGateVersion2(inst, saved, clock.Now()) || inst.HellGateLichIDs[1] == 0 {
			t.Fatal("saved Lich state did not recreate the room's Lich")
		}
	})

	t.Run("missing saved lich template removes partial restore", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.HellGateValidLichMask = hellGateBit(1)
		inst.HellGateLichSpawnedMask = hellGateBit(1)
		inst.Config.HellGate.Quadrants[0].Lich.NPC = "missing-lich-template"
		saved := model.InstanceRuntimeState{State: "lich_puzzle", HellGateLichSpawned: hellGateBit(1)}
		if w.restoreHellGateVersion2(inst, saved, clock.Now()) || len(inst.MobIDs) != 0 {
			t.Fatal("failed Lich restore left a partial encounter")
		}
	})

	t.Run("missing room template removes partial restore", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.HellGateValidLichMask = hellGateBit(1)
		inst.Config.HellGate.Quadrants[0].Spawns[0].NPC = "missing-room-template"
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "lich_puzzle"}, clock.Now()) || len(inst.MobIDs) != 0 {
			t.Fatal("failed room restore left a partial encounter")
		}
	})

	t.Run("unknown saved state is rejected", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "unknown"}, clock.Now()) {
			t.Fatal("unknown Hell Gate state was accepted")
		}
	})
}

func TestRestoreHellGateVersion2ValidatesVersion3ProgressAndSavedRooms(t *testing.T) {
	t.Run("version three requires a valid corridor variant", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.Config.HellGate.Version = 3
		inst.HellGateVariant = 0
		if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "lich_puzzle"}, clock.Now()) {
			t.Fatal("version-three restore accepted a missing corridor variant")
		}
	})

	for _, test := range []struct {
		name    string
		cleared uint8
		spawned uint8
	}{
		{name: "cleared room outside mask", cleared: 0x10, spawned: 0x10},
		{name: "spawned room outside mask", cleared: 0, spawned: 0x10},
		{name: "cleared room was never spawned", cleared: 1, spawned: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, inst, clock := hellGateVersion2Test(t)
			inst.Config.HellGate.Version = 3
			inst.HellGateVariant = 1
			inst.HellGateValidLichMask = 3
			inst.HellGateClearedMask, inst.HellGateLichSpawnedMask = test.cleared, test.spawned
			saved := model.InstanceRuntimeState{State: "lich_puzzle", HellGateClearedMask: test.cleared,
				HellGateLichSpawned: test.spawned}
			if w.restoreHellGateVersion2(inst, saved, clock.Now()) {
				t.Fatal("version-three restore accepted corrupt room progress")
			}
		})
	}

	for _, mask := range []uint8{0, 0x10, 1, 7} {
		t.Run("invalid lich mask "+strconv.FormatUint(uint64(mask), 16), func(t *testing.T) {
			w, inst, clock := hellGateVersion2Test(t)
			inst.Config.HellGate.Version = 3
			inst.HellGateVariant = 1
			inst.HellGateValidLichMask = mask
			if w.restoreHellGateVersion2(inst, model.InstanceRuntimeState{State: "lich_puzzle"}, clock.Now()) {
				t.Fatalf("version-three restore accepted Lich mask %#x", mask)
			}
		})
	}

	t.Run("cleared version two rooms do not respawn", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		inst.HellGateValidLichMask = hellGateBit(1)
		inst.HellGateClearedMask = hellGateBit(1)
		saved := model.InstanceRuntimeState{State: "lich_puzzle", HellGateClearedMask: hellGateBit(1)}
		if !w.restoreHellGateVersion2(inst, saved, clock.Now()) {
			t.Fatal("valid saved room progress did not restore")
		}
		for _, quadrant := range inst.MobQuadrants {
			if quadrant == 1 {
				t.Fatal("a cleared room unexpectedly respawned its wave")
			}
		}
	})
}
