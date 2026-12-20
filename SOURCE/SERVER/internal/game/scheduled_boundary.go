package game

import "time"

// Advance a due schedule without replaying work missed during a stall.
func advanceScheduledBoundary(due, now time.Time, interval time.Duration) (time.Time, int) {
	if due.IsZero() {
		return now.Add(interval), 1
	}
	if now.Before(due) {
		return due, 0
	}
	periods := now.Sub(due)/interval + 1
	return due.Add(periods * interval), int(periods)
}
