package game

import (
	"time"
	"wydgo/internal/model"
)

// Keep the payable pulse visible to persistence and the reward retry path.
// Only the replacement waits. Its original cast clock continues to run.
type poisonReplacement struct {
	slot           int
	original, next model.Affect
}

func owesPoison(a model.Affect, now time.Time) bool {
	return a.Type == 20 && a.FinalTickAtExpiry && !a.NextTick.IsZero() && !a.NextTick.After(a.ExpiresAt) && !now.Before(a.NextTick)
}

func freeAffect(a model.Affect, now time.Time) bool {
	return a.Type == 0 || (!a.ExpiresAt.After(now) && !owesPoison(a, now))
}

func pendingPoisonSlot(slots []model.Affect, now time.Time) int {
	for i, a := range slots {
		if owesPoison(a, now) {
			return i
		}
	}
	return -1
}

func holdPoison(slots []model.Affect, i int, original model.Affect, pending **poisonReplacement) {
	if slots[i].Type != 20 || slots[i] == original {
		return
	}
	*pending = &poisonReplacement{slot: i, original: original, next: slots[i]}
	slots[i] = original
}

func finishPoison(slots []model.Affect, pending **poisonReplacement, now time.Time) bool {
	q := *pending
	if q == nil {
		return false
	}
	a := &slots[q.slot]
	if *a == q.original {
		return false
	}
	*pending = nil
	if a.Type != 0 && (a.Type != 20 || a.OwnerCharacterUID != q.original.OwnerCharacterUID || a.ExpiresAt != q.original.ExpiresAt) {
		return false
	}
	if !q.next.ExpiresAt.After(now) {
		return false
	}
	*a = q.next
	return true
}

// One deadline per target lifetime. Replacement, cancellation and retirement
// update the same entry. Do not retain dead targets after settlement.
func (w *World) schedulePoison(m *Mob) {
	if m.pendingDefeat {
		return
	}
	if !m.Dead && m.HP > 0 {
		for i := range m.Affects {
			a := &m.Affects[i]
			if a.Type != 20 {
				continue
			}
			if w.poisonDeadlines == nil {
				w.poisonDeadlines = make(map[*Mob]time.Time)
			}
			due := a.NextTick
			if m.periodicKillRetryAt.After(due) {
				due = m.periodicKillRetryAt
			}
			w.poisonDeadlines[m] = due
			return
		}
	}
	delete(w.poisonDeadlines, m)
}
