package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

type coverageInstanceRestoreStore struct {
	*craftStore
	snapshot *model.InstanceStateSnapshot
	err      error
}

func (s *coverageInstanceRestoreStore) LoadInstanceState() (*model.InstanceStateSnapshot, error) {
	return s.snapshot, s.err
}

func coverageRestoreWorld(snapshot *model.InstanceStateSnapshot, configs ...model.VolatileInstance) (*World, *fakeClock) {
	w, _, _, _, clock := instanceTestWorld()
	w.nightmarePartyRuns = make(map[string]int)
	w.volatiles.Instances = make(map[string]model.VolatileInstance, len(configs))
	for _, cfg := range configs {
		w.volatiles.Instances[cfg.ID] = cfg
	}
	w.store = &coverageInstanceRestoreStore{craftStore: &craftStore{}, snapshot: snapshot}
	return w, clock
}

func TestAppendUniqueStringTrimsSkipsAndDeduplicates(t *testing.T) {
	values := []string{"alpha"}
	if got := appendUniqueString(values, "   "); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("empty value changed list: %v", got)
	}
	if got := appendUniqueString(values, " alpha "); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("duplicate value changed list: %v", got)
	}
	got := appendUniqueString(values, " beta ")
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("new value was not trimmed and appended: %v", got)
	}
}

func TestStageSpawnPositionUsesValidStageCoordinates(t *testing.T) {
	tests := []struct {
		name       string
		inst       *ItemInstance
		wantX      uint16
		wantY      uint16
		wantRadius int
		wantOK     bool
	}{
		{name: "nil instance"},
		{name: "stage outside configuration", inst: &ItemInstance{Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{}}}, CurrentStage: 1}},
		{name: "spawn coordinate falls back to stage location", inst: &ItemInstance{
			Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{X: 2100, Y: 2200, AreaRadius: 4}}},
		}, wantX: 2100, wantY: 2200, wantRadius: 4, wantOK: true},
		{name: "explicit spawn coordinate takes priority", inst: &ItemInstance{
			Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{X: 2100, Y: 2200, SpawnX: 2300, SpawnY: 2400, AreaRadius: 5}}},
		}, wantX: 2300, wantY: 2400, wantRadius: 5, wantOK: true},
		{name: "missing location", inst: &ItemInstance{Config: model.VolatileInstance{Stages: []model.VolatileInstanceStage{{X: 2100}}}}, wantX: 2100},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			x, y, radius, ok := (inlineWorld(&World{})).stageSpawnPosition(test.inst)
			if x != test.wantX || y != test.wantY || radius != test.wantRadius || ok != test.wantOK {
				t.Fatalf("stage spawn=(%d,%d,radius=%d,%v), want (%d,%d,radius=%d,%v)",
					x, y, radius, ok, test.wantX, test.wantY, test.wantRadius, test.wantOK)
			}
		})
	}
}

func TestRestoreInstanceStateSkipsStoresWithoutRuntimeSupport(t *testing.T) {
	w := inlineWorld(&World{})
	if err := w.restoreInstanceState(); err != nil {
		t.Fatalf("restore without instance store returned %v", err)
	}
}

func TestRestoreInstanceStateReturnsStoreFailure(t *testing.T) {
	want := errors.New("instance state unavailable")
	w := testSpatialWorld(nil)
	w.store = &coverageInstanceRestoreStore{craftStore: &craftStore{}, err: want}
	if err := w.restoreInstanceState(); !errors.Is(err, want) {
		t.Fatalf("restore error = %v, want %v", err, want)
	}
}

func TestRestoreWaterClearSurvivesExpiredPrivateClock(t *testing.T) {
	cfg := *instanceTestRule().Instance
	start := time.Unix(2_000_000_000, 0)
	expired := start.Add(2 * time.Minute)
	for _, tc := range []struct {
		name         string
		clearedAt    time.Time
		hardDeadline time.Time
	}{
		{name: "unfinished"},
		{name: "cleared", clearedAt: expired.Add(-time.Millisecond)},
		{name: "cleared with hard deadline", clearedAt: expired.Add(-time.Millisecond), hardDeadline: expired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const leaderUID = "11111111111141118111111111111111"
			state := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion,
				Instances: []model.InstanceRuntimeState{{
					RuntimeID: cfg.ID, ConfigID: cfg.ID, CombatDeadline: expired,
					ClearedAt: tc.clearedAt, HardDeadline: tc.hardDeadline,
					PrivateClock: model.PrivateInstanceClock{
						OperationID: "water-combat", StartedAt: start, Seconds: 120,
					},
					LeaderCharacterUID: leaderUID, MemberCharacterUIDs: []string{leaderUID},
				}},
			}
			w, clock := coverageRestoreWorld(state, cfg)
			clock.Advance(3 * time.Minute)
			if err := w.restoreInstanceState(); err != nil {
				t.Fatal(err)
			}
			room := w.itemInstances[cfg.ID]
			if tc.clearedAt.IsZero() {
				if room != nil {
					t.Fatal("expired unfinished room reopened")
				}
				return
			}
			if room == nil || !room.ClearedAt.Equal(tc.clearedAt) || room.Remaining != 0 || len(w.mobsByID) != 0 {
				t.Fatal("committed clear did not restore as a room without combat")
			}
			w.tickItemInstances(clock.Now())
			if room.RewardGranted || !room.ExitAt.IsZero() {
				t.Fatal("reward was granted before the leader joined")
			}
			leader := w.playersByID[1]
			enterRestoredInstanceForTest(t, w, leader)
			if room.LeaderID != leader.ID || w.itemInstanceForPlayer(leader.ID) != room {
				t.Fatal("leader could not access the restored clear")
			}
		})
	}
}

func TestRestoreInstanceStateIgnoresNilAndUnsupportedSnapshots(t *testing.T) {
	tests := []struct {
		name     string
		snapshot *model.InstanceStateSnapshot
	}{
		{name: "nil snapshot"},
		{name: "unknown version", snapshot: &model.InstanceStateSnapshot{Version: model.InstanceStateVersion + 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w := testSpatialWorld(nil)
			w.nightmarePartyRuns = map[string]int{"existing": 1}
			w.store = &coverageInstanceRestoreStore{craftStore: &craftStore{}, snapshot: test.snapshot}
			if err := w.restoreInstanceState(); err != nil {
				t.Fatalf("restore returned %v", err)
			}
			if w.nightmarePartyRuns["existing"] != 1 || len(w.itemInstances) != 0 {
				t.Fatalf("ignored snapshot changed runtime state: runs=%v instances=%v", w.nightmarePartyRuns, w.itemInstances)
			}
		})
	}
}

func TestRestoreInstanceStateKeepsCountersAndSkipsUnsafeRows(t *testing.T) {
	now := time.Unix(2_100_000_000, 0)
	snapshot := &model.InstanceStateSnapshot{
		Version: model.InstanceStateVersion,
		NightmarePartyRuns: map[string]int{
			"active":   2,
			"zero":     0,
			"negative": -1,
		},
		Instances: []model.InstanceRuntimeState{
			{RuntimeID: "", ConfigID: "missing"},
			{RuntimeID: "missing-config", ConfigID: ""},
			{RuntimeID: "expired", ConfigID: "expired", HardDeadline: now},
			{RuntimeID: "unknown-config", ConfigID: "unknown-config", HardDeadline: now.Add(time.Minute)},
			{RuntimeID: "exit-grace", ConfigID: "unknown-config", HardDeadline: now,
				RewardGranted: true, ExitAt: now.Add(time.Minute)},
		},
	}
	w := testSpatialWorld(nil)
	w.clock = newFakeClock(now)
	w.nightmarePartyRuns = make(map[string]int)
	w.volatiles.Instances = map[string]model.VolatileInstance{
		"transient-private": {ID: "transient-private", Mode: "private_chain"},
	}
	w.store = &coverageInstanceRestoreStore{craftStore: &craftStore{}, snapshot: snapshot}
	snapshot.Instances = append(snapshot.Instances, model.InstanceRuntimeState{
		RuntimeID: "transient-private", ConfigID: "transient-private", HardDeadline: now.Add(time.Minute),
	})
	if err := w.restoreInstanceState(); err != nil {
		t.Fatalf("restore returned %v", err)
	}
	if len(w.nightmarePartyRuns) != 1 || w.nightmarePartyRuns["active"] != 2 {
		t.Fatalf("restored party counters = %v, want only active=2", w.nightmarePartyRuns)
	}
	if len(w.itemInstances) != 0 {
		t.Fatalf("unsafe or unknown rooms were restored: %v", w.itemInstances)
	}
}

func TestRestoreInstanceStateRejectsPrivateRoomWithoutStableOwner(t *testing.T) {
	cfg := model.VolatileInstance{ID: "water-legacy-room", Mode: "private_chain"}
	now := time.Unix(2_100_000_000, 0)
	for _, test := range []struct {
		name    string
		members []string
	}{
		{name: "missing members"},
		{name: "blank members", members: []string{"", " ", "\t"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{{
				RuntimeID: cfg.ID, ConfigID: cfg.ID, HardDeadline: now.Add(time.Hour),
				MemberCharacterUIDs: test.members, LeaderCharacterUID: " ",
				RewardGranted: true, ExitAt: now.Add(time.Minute),
			}}}
			w, clock := coverageRestoreWorld(snapshot, cfg)
			clock.Advance(now.Sub(clock.Now()))
			if err := w.restoreInstanceState(); err != nil {
				t.Fatalf("restore returned %v", err)
			}
			assertNoRestoredInstanceMembership(t, w, cfg.ID)
		})
	}
}

func assertNoRestoredInstanceMembership(t *testing.T, w *World, runtimeID string) {
	t.Helper()
	_, members := w.pendingInstanceMembers[runtimeID]
	_, leader := w.pendingInstanceLeaders[runtimeID]
	if w.itemInstances[runtimeID] != nil || members || leader {
		t.Fatalf("discarded room %q retained state: room=%t members=%t leader=%t",
			runtimeID, w.itemInstances[runtimeID] != nil, members, leader)
	}
}

func TestRestoreInstanceStateKeepsWaterExitGraceWithoutRespawningContent(t *testing.T) {
	cfg := model.VolatileInstance{ID: "water-exit-grace", Mode: "private_chain"}
	now := time.Unix(2_100_000_000, 0)
	snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{{
		RuntimeID: cfg.ID, ConfigID: cfg.ID, State: "exit", CurrentStage: 7,
		MemberCharacterUIDs: []string{" ", " member-uid ", "member-uid"}, LeaderCharacterUID: " member-uid ",
		HardDeadline: now.Add(time.Hour), RewardGranted: true, ExitAt: now.Add(time.Minute),
	}}}
	w, clock := coverageRestoreWorld(snapshot, cfg)
	clock.Advance(now.Sub(clock.Now()))
	if err := w.restoreInstanceState(); err != nil {
		t.Fatalf("restore returned %v", err)
	}
	inst := w.itemInstances[cfg.ID]
	if inst == nil || inst.Remaining != 0 || len(inst.MobIDs) != 0 || len(w.mobsByID) != 0 ||
		!inst.RewardGranted || !inst.ExitAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("exit grace was not restored without content: inst=%+v mobs=%v", inst, w.mobsByID)
	}
	pending := w.pendingInstanceMembers[cfg.ID]
	if _, ok := pending["member-uid"]; !ok || len(pending) != 1 || w.pendingInstanceLeaders[cfg.ID] != "member-uid" {
		t.Fatalf("exit grace did not retain normalized membership: members=%v leaders=%v", pending, w.pendingInstanceLeaders)
	}
}

func TestRestoreInstanceStateClampsNegativeStageBeforeRespawningSharedRoom(t *testing.T) {
	cfg := model.VolatileInstance{
		ID: "shared-stage-restore", Mode: "shared_timed_zone",
		Stages: []model.VolatileInstanceStage{{
			X: 2200, Y: 2200, SpawnX: 2202, SpawnY: 2202, AreaRadius: 8,
			Spawns: []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 1}},
		}},
	}
	now := time.Unix(2_100_000_000, 0)
	snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{{
		RuntimeID: cfg.ID, ConfigID: cfg.ID, CurrentStage: -1, HardDeadline: now.Add(time.Hour),
	}}}
	w, clock := coverageRestoreWorld(snapshot, cfg)
	clock.Advance(now.Sub(clock.Now()))
	if err := w.restoreInstanceState(); err != nil {
		t.Fatalf("restore returned %v", err)
	}
	inst := w.itemInstances[cfg.ID]
	if inst == nil || inst.CurrentStage != 0 || len(inst.MobIDs) != 1 || inst.Remaining != 1 {
		t.Fatalf("negative stage was not clamped and rebuilt: inst=%+v", inst)
	}
}

func TestRestoreInstanceStateDropsRoomsWithInvalidTemplates(t *testing.T) {
	tests := []struct {
		name string
		cfg  model.VolatileInstance
		row  model.InstanceRuntimeState
	}{
		{
			name: "shared stage references missing monster",
			cfg: model.VolatileInstance{ID: "shared-invalid-stage", Mode: "shared_timed_zone",
				Stages: []model.VolatileInstanceStage{{X: 2200, Y: 2200, SpawnX: 2202, SpawnY: 2202,
					AreaRadius: 8, Spawns: []model.VolatileInstanceSpawn{{NPC: "MissingRestoreMob", Count: 1}}}}},
			row: model.InstanceRuntimeState{CurrentStage: 0},
		},
		{
			name: "Hell Gate puzzle has invalid quadrant configuration",
			cfg: model.VolatileInstance{ID: "hell-invalid-restore", Mode: "shared_timed_zone",
				StateMachine: "hell_gate", HellGate: &model.VolatileHellGate{}},
			row: model.InstanceRuntimeState{State: "lich_puzzle"},
		},
		{
			name: "Nightmare protector has no template",
			cfg: model.VolatileInstance{ID: "nightmare-invalid-protector", Mode: "shared_timed_zone",
				NightmareTier: "normal", Schedule: []model.VolatileInstanceWindow{{StartMinute: 10, DurationSeconds: 60}},
				NightmareProtectors: []model.VolatileInstanceSpawn{{NPC: "MissingProtector", Count: 1, X: 2202, Y: 2202}}},
			row: model.InstanceRuntimeState{State: "entry", ScheduleEnd: time.Unix(2_100_000_000, 0).Add(time.Hour)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			now := time.Unix(2_100_000_000, 0)
			test.row.RuntimeID, test.row.ConfigID = test.cfg.ID, test.cfg.ID
			test.row.HardDeadline = now.Add(2 * time.Hour)
			test.row.MemberCharacterUIDs = []string{"11111111111141118111111111111111"}
			test.row.LeaderCharacterUID = test.row.MemberCharacterUIDs[0]
			if test.row.ScheduleEnd.IsZero() && test.cfg.NightmareTier != "" {
				test.row.ScheduleEnd = now.Add(time.Hour)
			}
			w, clock := coverageRestoreWorld(&model.InstanceStateSnapshot{
				Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{test.row},
			}, test.cfg)
			clock.Advance(now.Sub(clock.Now()))
			if err := w.restoreInstanceState(); err != nil {
				t.Fatalf("restore returned %v", err)
			}
			assertNoRestoredInstanceMembership(t, w, test.cfg.ID)
			if len(w.itemInstances) != 0 || len(w.mobs) != 0 || len(w.mobsByID) != 0 {
				t.Fatalf("invalid room left runtime state behind: instances=%v mobs=%v index=%v",
					w.itemInstances, w.mobs, w.mobsByID)
			}
		})
	}
}

func TestRestoreInstanceStateRemovesPartialRoomWhenBossIDIsExhausted(t *testing.T) {
	now := time.Unix(2_100_000_000, 0)
	cfg := model.VolatileInstance{
		ID: "nightmare-boss-id-exhaustion", Mode: "shared_timed_zone", NightmareTier: "arcane",
		Schedule: []model.VolatileInstanceWindow{{StartMinute: 10, DurationSeconds: 60}},
		Stages: []model.VolatileInstanceStage{{X: 2200, Y: 2200, SpawnX: 2202, SpawnY: 2202,
			AreaRadius: 8, Spawns: []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 1}}}},
		NightmareBoss: &model.VolatileNightmareBoss{SecondsRemaining: 300,
			Spawn: model.VolatileInstanceSpawn{NPC: "RoomMob", Count: 1, X: 2300, Y: 2300, Range: 4}},
	}
	snapshot := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion, Instances: []model.InstanceRuntimeState{{
		RuntimeID: cfg.ID, ConfigID: cfg.ID, State: "combat", CurrentStage: 0,
		ScheduleEnd: now.Add(-10 * time.Minute), NightmareBossSpawned: true,
		MemberCharacterUIDs: []string{"11111111111141118111111111111111"},
		LeaderCharacterUID:  "11111111111141118111111111111111",
	}}}
	w, clock := coverageRestoreWorld(snapshot, cfg)
	clock.Advance(now.Sub(clock.Now()))
	for id := uint32(firstMobID + 1); id <= uint32(^uint16(0)); id++ {
		w.mobsByID[uint16(id)] = nil
	}
	w.nextMobID = firstMobID
	if err := w.restoreInstanceState(); err != nil {
		t.Fatalf("restore returned %v", err)
	}
	assertNoRestoredInstanceMembership(t, w, cfg.ID)
	if len(w.itemInstances) != 0 || len(w.mobs) != 0 || w.mobsByID[firstMobID] != nil {
		t.Fatalf("partial room remained after boss ID exhaustion: instances=%v mobs=%v first=%v",
			w.itemInstances, w.mobs, w.mobsByID[firstMobID])
	}
}
