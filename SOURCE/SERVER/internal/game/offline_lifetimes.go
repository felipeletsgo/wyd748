package game

import (
	"time"

	"wydgo/internal/model"
)

// Ordinary buffs, the buffs of the stored Celestial form and an equipped fairy
// spend their lifetime only while their character is in the world. The native
// 7.59 server gets this from remaining-time counters that tick online. Here the
// live state keeps absolute deadlines, every durable copy records the instant
// it was taken, and entry moves the deadlines forward by the time offline.
// Buffs from a rule with calendarExpiry keep their date, like native 3378.

// autosavePauseStep keeps periodic snapshots of an idle character identical, so
// the unchanged-write filter still applies. After a crash, a character recovers
// at most this extra time. Every other write records the exact instant.
const autosavePauseStep = time.Minute

func (w *World) calendarBuff(source uint16) bool {
	if source == 0 {
		return false
	}
	rule, _, ok := w.volatiles.Rule(source)
	return ok && rule.CalendarExpiry
}

// pauseOfflineLifetimes records when a character left play. Repeated calls keep
// the first instant.
func pauseOfflineLifetimes(ch *model.Char, now time.Time) bool {
	if ch == nil {
		return false
	}
	changed := pauseFairy(&ch.Equip[fairySlot], now)
	form := ch.AlternateCelestial
	if form == nil || form.AffectsPausedUnix != 0 {
		return changed
	}
	for i := range form.Affects {
		if form.Affects[i].Type != 0 && form.Affects[i].ExpiresAt.After(now) {
			form.AffectsPausedUnix = now.Unix()
			return true
		}
	}
	return changed
}

// pauseDurableLifetimes applies the pause to detached durable copies only.
func pauseDurableLifetimes(accounts []*model.Account, now time.Time) []*model.Account {
	for _, account := range accounts {
		if account == nil {
			continue
		}
		for i := range account.Chars {
			pauseOfflineLifetimes(&account.Chars[i], now)
		}
	}
	return accounts
}

func (w *World) durableAccounts(accounts ...*model.Account) []*model.Account {
	return pauseDurableLifetimes(accountPersistenceSnapshots(accounts...), w.now())
}

func (w *World) durableAccount(account *model.Account) *model.Account {
	snapshot := accountPersistenceSnapshot(account)
	pauseDurableLifetimes([]*model.Account{snapshot}, w.now())
	return snapshot
}

// resumeStoredForm restarts the stored form's buffs on the live character.
// activateTimedItem resumes the fairy in the entry plan.
func (w *World) resumeStoredForm(ch *model.Char, now time.Time) {
	if ch == nil || ch.AlternateCelestial == nil || ch.AlternateCelestial.AffectsPausedUnix == 0 {
		return
	}
	form := ch.AlternateCelestial
	offline := max(now.Sub(time.Unix(form.AffectsPausedUnix, 0)), 0)
	form.AffectsPausedUnix = 0
	for i := range form.Affects {
		if affect := &form.Affects[i]; affect.Type != 0 && !w.calendarBuff(affect.SourceItemIndex) {
			affect.ExpiresAt = affect.ExpiresAt.Add(offline)
			if !affect.NextTick.IsZero() {
				affect.NextTick = affect.NextTick.Add(offline)
			}
		}
	}
}
