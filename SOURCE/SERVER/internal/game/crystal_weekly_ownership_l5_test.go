package game

import "testing"

func TestL5PrivateCrystalRolloverReservesOldEntityID(t *testing.T) {
	w, clock, old := crystalTestWorld(t)
	event := w.corruptedCrystal
	oldStart := event.startsAt
	old.pendingDefeat, old.Dead = true, true
	w.nextMobID = old.ID
	clock.Advance(event.nextStart.Sub(clock.Now()))
	w.tickCorruptedCrystal(clock.Now())
	if w.mobsByID[old.ID] != old || event.retired[old] != oldStart || len(event.live) != 1 || event.live[old.ID] != nil {
		t.Fatal("next occurrence reused the retained entity ID or its tile remained blocked")
	}
	w.resurrectPendingKillMobs([]*killRewardPlan{{mob: old, mobHPBeforeDeath: old.Def.Score.MaxHP}})
	if w.mobsByID[old.ID] != nil || len(event.retired) != 0 || len(event.live) != 1 || len(w.groundItems) != 0 {
		t.Fatal("certified rejection of the retired actor changed the next occurrence")
	}
}
