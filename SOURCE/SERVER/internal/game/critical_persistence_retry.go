package game

import (
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"wydgo/internal/store"
)

// criticalRetryMaxDelay bounds the wait between attempts, never their number:
// the retained state may exist nowhere else while PostgreSQL is unavailable.
const criticalRetryMaxDelay = 10 * time.Second

// criticalRetryLogEvery repeats the log line about every five minutes, so a
// save that can never succeed stays visible without flooding the journal.
const criticalRetryLogEvery = 30

// criticalRetry spaces the attempts of one retained save after certified
// rejections. It is World-owned and process-local.
type criticalRetry struct {
	rejections int
	at         time.Time
}

func (r *criticalRetry) waiting(now time.Time) bool { return now.Before(r.at) }

// reject records one certified rejection and reports whether to log it.
func (r *criticalRetry) reject(now time.Time) bool {
	r.rejections++
	delay := criticalRetryMaxDelay
	if r.rejections <= 4 {
		delay = min(time.Second<<(r.rejections-1), criticalRetryMaxDelay)
	}
	r.at = now.Add(delay)
	return r.rejections%criticalRetryLogEvery == 1
}

// settle clears the state and returns the rejections before this success.
func (r *criticalRetry) settle() int {
	rejections := r.rejections
	*r = criticalRetry{}
	return rejections
}

// rejectRetry keeps a disconnected session and its fence after a certified
// rejection. A later attempt builds a new snapshot from the retained state.
func (d *criticalDisconnect) rejectRetry(now time.Time, step string, cause error) {
	if d.retry.reject(now) {
		log.Printf("[#%d] disconnect %s for %q rejected before commit %d time(s); retaining the session until it is saved: %v",
			d.player.Session.ID, step, d.player.Account.Name, d.retry.rejections, cause)
	}
}

func (d *criticalDisconnect) settleRetry(step string) {
	if rejections := d.retry.settle(); rejections > 0 {
		log.Printf("[#%d] disconnect %s for %q committed after %d rejection(s)",
			d.player.Session.ID, step, d.player.Account.Name, rejections)
	}
}

// rejectInstanceSave settles a background instance save that did not commit.
// The state stays dirty in the World, so a later flush writes a new snapshot.
func (w *World) rejectInstanceSave(result criticalPersistenceResult) error {
	if w.shutdownErr != nil {
		return errors.New("critical persistence: maintenance prevents instance acknowledgement")
	}
	if w.criticalInstanceRetry.reject(w.now()) {
		log.Printf("instance persistence rejected before commit %d time(s) on channel %d; retaining dirty state: %v",
			w.criticalInstanceRetry.rejections, w.channel, result.err)
	}
	return nil
}

// nextRejectedInstanceRow selects one dirty runtime after a rejected write, in
// a fixed rotation. One runtime that can never be saved then cannot keep the
// others unsaved. The cursor outlives a success, so no runtime is skipped.
func (w *World) nextRejectedInstanceRow(captured map[string]uint64,
	keys []store.InstanceParticipant) (map[string]uint64, []store.InstanceParticipant) {
	byID := func(a, b store.InstanceParticipant) int { return strings.Compare(a.RuntimeID, b.RuntimeID) }
	slices.SortFunc(keys, byID)
	next := slices.IndexFunc(keys, func(key store.InstanceParticipant) bool {
		return key.RuntimeID > w.criticalInstanceRetryRow
	})
	key := keys[max(next, 0)]
	w.criticalInstanceRetryRow = key.RuntimeID
	return map[string]uint64{key.RuntimeID: captured[key.RuntimeID]}, []store.InstanceParticipant{key}
}

func (w *World) settleInstanceSave() {
	if rejections := w.criticalInstanceRetry.settle(); rejections > 0 {
		log.Printf("instance persistence committed on channel %d after %d rejection(s)", w.channel, rejections)
	}
}
