package game

import (
	"time"

	"wydgo/internal/model"
)

func privateCombatClock(inst *ItemInstance) bool {
	return isDurablePrivateWaterInstance(inst) || isMagicChamberInstance(inst)
}

func (w *World) preparePrivateClock(inst *ItemInstance, duration, hardDuration int, exit bool) error {
	operationID, err := model.NewItemUID()
	if err != nil {
		return err
	}
	inst.PrivateClock = model.PrivateInstanceClock{
		OperationID: operationID, Seconds: duration, HardSeconds: hardDuration, Exit: exit,
	}
	if exit {
		inst.ExitAt = time.Time{}
		inst.ExitDeadline = time.Time{}
	} else if isMagicChamberInstance(inst) {
		runes := w.magicChamberRunes[inst.RuntimeID].Runes
		if stage := inst.CurrentStage; stage >= 0 && stage < len(runes) && runes[stage] == 0 {
			runes[stage] = w.rollRuneColor(inst)
		}
		inst.PrivateClock.Runes = runes
	}
	setInstanceCombatDeadline(inst, time.Time{})
	if hardDuration > 0 {
		inst.HardDeadline = time.Time{}
	}
	return nil
}

func (w *World) startPrivateClock(inst *ItemInstance, at time.Time) {
	if inst == nil || inst.PrivateClock.OperationID == "" || !inst.PrivateClock.StartedAt.IsZero() {
		return
	}
	inst.PrivateClock.StartedAt = at
	w.applyPrivateClock(inst)
	inst.clockUnrecorded = true
	w.markInstanceRuntimeDirty(inst.RuntimeID)
	if inst.PrivateClock.Exit {
		w.sendWaterExitTimer(inst, at)
	}
}

func (w *World) applyPrivateClock(inst *ItemInstance) {
	clock := inst.PrivateClock
	deadline := clock.StartedAt.Add(time.Duration(clock.Seconds) * time.Second)
	if clock.Exit {
		inst.ExitAt, inst.ExitDeadline = deadline, deadline
		return
	}
	if clock.HardSeconds > 0 {
		inst.HardDeadline = clock.StartedAt.Add(time.Duration(clock.HardSeconds) * time.Second)
	}
	if !inst.HardDeadline.IsZero() && inst.HardDeadline.Before(deadline) {
		deadline = inst.HardDeadline
	}
	setInstanceCombatDeadline(inst, deadline)
	if isMagicChamberInstance(inst) {
		if w.magicChamberRunes == nil {
			w.magicChamberRunes = make(map[string]magicChamberRun)
		}
		run := w.magicChamberRunes[inst.RuntimeID]
		run.Runes = clock.Runes
		w.magicChamberRunes[inst.RuntimeID] = run
		w.publishMagicChamberSlates(inst)
	}
}
