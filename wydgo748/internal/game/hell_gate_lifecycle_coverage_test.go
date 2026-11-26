package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestTickHellGateKeepsGenericCleanupBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		configure func(*ItemInstance)
		want      bool
		state     string
	}{
		{name: "unsupported version", configure: func(inst *ItemInstance) { inst.Config.HellGate.Version = 1 }, state: "entry"},
		{name: "already failed", configure: func(inst *ItemInstance) { inst.State = "failed" }, state: "failed"},
		{name: "exit grace remains open", configure: func(inst *ItemInstance) { inst.ExitAt = now.Add(time.Second) }, want: true, state: "entry"},
		{name: "expired exit grace closes", configure: func(inst *ItemInstance) { inst.ExitAt = now }, state: "entry"},
		{name: "empty party fails", configure: func(inst *ItemInstance) { inst.MemberIDs = nil }, state: "failed"},
		{name: "expired unprotected event fails", configure: func(inst *ItemInstance) { inst.HardDeadline = now }, state: "failed"},
		{name: "expired protection without Dionys fails", configure: func(inst *ItemInstance) {
			inst.State, inst.HardDeadline = "protection", now
		}, state: "failed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inst := &ItemInstance{
				Config:    model.VolatileInstance{ID: "hell-gate", StateMachine: "hell_gate", HellGate: &model.VolatileHellGate{Version: 2}},
				RuntimeID: "hell-gate", State: "entry", MemberIDs: []uint16{1},
			}
			w := &World{itemInstances: map[string]*ItemInstance{"hell-gate": inst}}
			test.configure(inst)

			if got := w.tickHellGate(inst, now); got != test.want {
				t.Fatalf("tickHellGate=%v, want %v", got, test.want)
			}
			if inst.State != test.state {
				t.Fatalf("state=%q, want %q", inst.State, test.state)
			}
		})
	}
}

func TestTickHellGateTransitionsPreparingInstances(t *testing.T) {
	t.Run("valid entry wave", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		now := clock.Now()
		w.removeHellGateMobs(inst)
		inst.State, inst.ScheduleEnd = "preparing", now
		inst.HardDeadline = now.Add(time.Minute)

		if !w.tickHellGate(inst, now) || inst.State != "entry" || len(inst.MobIDs) == 0 {
			t.Fatal("preparation did not publish a new Hell Gate entry wave")
		}
	})

	t.Run("invalid entry wave fails closed", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		now := clock.Now()
		inst.State, inst.ScheduleEnd = "preparing", now
		inst.HardDeadline = now.Add(time.Minute)
		inst.Config.Stages = []model.VolatileInstanceStage{{
			X: 1800, Y: 3600, SpawnX: 1800, SpawnY: 3600, AreaRadius: 12,
			Spawns: []model.VolatileInstanceSpawn{{NPC: "missing-template", Count: 1}},
		}}

		if w.tickHellGate(inst, now) || inst.State != "failed" {
			t.Fatal("invalid entry wave did not fail the Hell Gate runtime")
		}
	})
}

func TestTickHellGateCompletesAtDeadlineOnlyWithLivingProtector(t *testing.T) {
	t.Run("living protector grants configured reward", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		now := clock.Now()
		if !w.spawnHellGateFinal(inst, now) {
			t.Fatal("could not create the protected final phase")
		}
		if inst.Config.HellGate.RewardEXP == 0 {
			t.Fatal("installed Hell Gate has no configured completion reward")
		}
		deadline := now.Add(18 * time.Minute)
		inst.HardDeadline = deadline

		if !w.tickHellGate(inst, deadline) {
			t.Fatal("deadline transition did not retain the rewardable runtime")
		}
		if !inst.RewardGranted || !inst.ExitAt.Equal(deadline.Add(10*time.Second)) {
			t.Fatalf("reward=%v exit=%v, want granted with ten-second exit grace", inst.RewardGranted, inst.ExitAt)
		}
	})

	t.Run("dead protector does not grant reward", func(t *testing.T) {
		w, inst, clock := hellGateVersion2Test(t)
		now := clock.Now()
		inst.State, inst.HardDeadline = "protection", now

		if w.tickHellGate(inst, now) || inst.State != "failed" || inst.RewardGranted {
			t.Fatal("deadline granted or retained an event without a living protector")
		}
	})
}
