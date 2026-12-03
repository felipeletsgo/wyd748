package game

import (
	"maps"
	"strings"
	"time"
)

// Prune on the actor's existing flush path. A pending globals write owns
// the counters through acknowledgement, including admission proposals.
func (w *World) pruneNightmarePartyRuns(now time.Time) {
	if len(w.nightmarePartyRuns) == 0 || now.Before(w.nextNightmareRunPrune) ||
		w.criticalInstanceAdmissionErr != nil || w.criticalInstanceRuntimeReserved("") {
		return
	}
	w.nextNightmareRunPrune = now.Add(time.Minute)
	// Keep the longest window for a shared group and start minute. Protect
	// any key that an untimed rule also uses, even if it looks timestamped.
	var windows map[string]map[int]int
	var untimed map[string]bool
	for _, cfg := range w.volatiles.InstanceConfigs {
		if cfg.PartyRunLimit <= 0 {
			continue
		}
		base := nightmarePartyRunBase(&cfg)
		if len(cfg.Schedule) == 0 {
			if untimed == nil {
				untimed = make(map[string]bool)
			}
			untimed[base] = true
			continue
		}
		if !scheduledNightmareConfig(cfg) {
			continue
		}
		if windows == nil {
			windows = make(map[string]map[int]int)
		}
		minutes := windows[base+":"]
		if minutes == nil {
			minutes = make(map[int]int)
			windows[base+":"] = minutes
		}
		for _, window := range cfg.Schedule {
			if window.StartMinute >= 0 && window.StartMinute < 60 && window.DurationSeconds > 0 {
				minutes[window.StartMinute] = max(minutes[window.StartMinute], window.DurationSeconds)
			}
		}
	}
	before := len(w.nightmarePartyRuns)
	for key := range w.nightmarePartyRuns {
		if untimed[key] {
			continue
		}
		for prefix, minutes := range windows {
			stamp, found := strings.CutPrefix(key, prefix)
			if !found {
				continue
			}
			start, err := time.Parse(time.RFC3339, stamp)
			if err != nil || start.Second() != 0 || start.Format(time.RFC3339) != stamp {
				continue
			}
			duration := minutes[start.Minute()]
			if duration > 0 && nightmareRunExpired(start, now, duration) {
				delete(w.nightmarePartyRuns, key)
			}
			break
		}
	}
	if len(w.nightmarePartyRuns) == before {
		return
	}
	// Release the backing storage when pruning a large share of the history.
	if len(w.nightmarePartyRuns) <= before/2 {
		retained := make(map[string]int, len(w.nightmarePartyRuns))
		maps.Copy(retained, w.nightmarePartyRuns)
		w.nightmarePartyRuns = retained
	}
	w.markInstanceGlobalsDirty()
}

func nightmareRunExpired(start, now time.Time, durationSeconds int) bool {
	// A clock rollback can reuse the timestamp of the first occurrence.
	localStart := start.In(now.Location())
	_, change := localStart.ZoneBounds()
	if !change.IsZero() {
		_, offset := localStart.Zone()
		_, nextOffset := change.Zone()
		repeated := time.Duration(offset-nextOffset) * time.Second
		if repeated >= change.Sub(localStart) {
			start = start.Add(repeated)
		}
	}
	// The recovery horizon ends when the scheduled combat period ends.
	return now.Sub(start.Add(nightmareCombatDuration))/time.Second >= time.Duration(durationSeconds)
}
