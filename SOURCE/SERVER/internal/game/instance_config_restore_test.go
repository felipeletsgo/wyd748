package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestRestoreInstanceStateUsesLoadedConfigID(t *testing.T) {
	defaultRoom := model.VolatileInstance{
		ID: "default-room", Name: "Default room", Mode: "shared_timed_zone", SharedGroup: "SharedRoom",
		X: 2200, Y: 2200, SpawnX: 2202, SpawnY: 2202, AreaRadius: 8,
		ExitX: 2100, ExitY: 2100, DurationSeconds: 60,
		Spawns: []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 1}},
	}
	otherRoom := defaultRoom
	otherRoom.ID = "other-room"
	otherRoom.Spawns = []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 2}}
	for _, tc := range []struct {
		name      string
		configID  string
		runtimeID string
		other     bool
		wantRoom  bool
	}{
		{"exact default with shared alias", defaultRoom.ID, "shared:SharedRoom:2", true, true},
		{"unique legacy key", "retired-room", "shared:SharedRoom", false, true},
		{"ambiguous legacy key", "retired-room", "shared:SharedRoom", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			volatilesPath := filepath.Join(dir, "volatiles.json")
			instancesPath := filepath.Join(dir, "instances.json")
			files := map[string]any{
				volatilesPath: map[string]model.VolatileRule{"default": {Action: "instance_ticket", Instance: &defaultRoom}},
				instancesPath: map[string]map[string]model.VolatileInstance{},
			}
			if tc.other {
				files[instancesPath] = map[string]map[string]model.VolatileInstance{"instances": {"another": otherRoom}}
			}
			for path, contents := range files {
				encoded, err := json.Marshal(contents)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, encoded, 0600); err != nil {
					t.Fatal(err)
				}
			}
			catalog, err := data.LoadVolatilesWithInstances(volatilesPath, instancesPath, dir, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
			w, clock := coverageRestoreWorld(snapshot)
			w.volatiles = catalog
			deadline := clock.Now().Add(30 * time.Second)
			snapshot.Instances = []model.InstanceRuntimeState{{
				RuntimeID: tc.runtimeID, ConfigID: tc.configID, HardDeadline: deadline,
			}}
			if err := w.restoreInstanceState(); err != nil {
				t.Fatal(err)
			}
			room := w.itemInstances[tc.runtimeID]
			if !tc.wantRoom {
				if room != nil || len(w.mobsByID) != 0 {
					t.Fatal("ambiguous legacy key published a room or mobs")
				}
				return
			}
			if room == nil || room.Config.ID != defaultRoom.ID || room.RuntimeID != tc.runtimeID ||
				!room.HardDeadline.Equal(deadline) || len(room.MobIDs) != 1 {
				t.Fatalf("restore did not preserve the saved runtime and exact layout: %+v", room)
			}
		})
	}
}
