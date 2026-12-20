package game

import "time"

func instanceHasCombatCutoff(inst *ItemInstance) bool {
	return scheduledNightmare(inst) || isDurablePrivateWaterInstance(inst) || isMagicChamberInstance(inst)
}

func instanceBeforeCombatCutoff(inst *ItemInstance, now time.Time) bool {
	deadline := instanceCombatDeadline(inst)
	return (deadline.IsZero() || now.Before(deadline)) &&
		(inst.HardDeadline.IsZero() || now.Before(inst.HardDeadline)) &&
		(instanceAdmissionOnlySchedule(inst) || inst.ScheduleEnd.IsZero() || now.Before(inst.ScheduleEnd))
}

// Both direct and scheduled damage use the server timestamp of the action.
// Retained death plans may settle later with their original admission time.
func (w *World) mobCombatOpenAt(m *Mob, now time.Time) bool {
	if m == nil {
		return false
	}
	if m.crystalRole != crystalNone {
		event := w.corruptedCrystal
		return event != nil && event.live[m.ID] == m &&
			(event.deadline.IsZero() || now.Before(event.deadline))
	}
	if m.InstanceID == "" || m.InstanceID == challengeSpace {
		return true
	}
	inst := w.instanceForMob(m)
	if !instanceHasCombatCutoff(inst) {
		return inst != nil
	}
	if !inst.ExitAt.IsZero() || !inst.QuizAt.IsZero() || !inst.TransitionAt.IsZero() ||
		nightmareWaiting(inst) || !instanceBeforeCombatCutoff(inst, now) {
		return false
	}
	if m.SummonerID != 0 {
		return true
	}
	if _, owned := inst.MobIDs[m.ID]; owned {
		return true
	}
	_, protected := inst.NPCIDs[m.ID]
	return protected
}

func laterInstanceTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
