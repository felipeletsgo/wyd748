package game

import (
	"context"
	"errors"
	"log"
	"time"

	"wydgo/internal/store"
)

// Verified quarantine release (DOCS/server/server-correction-plan.md, W4).
// An unresolved COMMIT keeps its account fences and discards the affected RAM.
// When the store can name the exact transaction, a worker asks PostgreSQL for
// its final status later. "committed" and "aborted" are final: the durable
// state is then known, the discarded RAM is never saved, and releasing the
// fences lets the player sign in to the stored state. Shared objects, guilds
// and instances stay fenced; time alone never releases anything.

const (
	quarantineCheckInterval = 10 * time.Second
	quarantineScanWorkers   = 2
)

type transactionStatusStore interface {
	TransactionStatus(xid string) (string, error)
}

type transactionStatusContextStore interface {
	TransactionStatusContext(ctx context.Context, xid string) (string, error)
}

type quarantineJob struct {
	id  uint64
	xid string
}

type quarantineStatus struct {
	id     uint64
	status string
	err    error
}

// Record the exact transaction for a quarantine with reconcilable effects.
func (w *World) noteQuarantineTransaction(id uint64, err error) {
	var unresolved *store.UnresolvedCommitError
	if !errors.As(err, &unresolved) || unresolved.XID == "" {
		return
	}
	if w.criticalQuarantineXID == nil {
		w.criticalQuarantineXID = make(map[uint64]string)
	}
	w.criticalQuarantineXID[id] = unresolved.XID
}

func (w *World) cancelQuarantineScan() {
	if w.quarantineCancel != nil {
		w.quarantineCancel()
		w.quarantineCancel = nil
	}
	w.quarantineCheckRunning = false
	w.quarantineRemaining = 0
}

// checkQuarantinedCommits starts at most one bounded status scan per interval.
func (w *World) checkQuarantinedCommits(now time.Time) {
	if w.shuttingDown || len(w.criticalQuarantineXID) == 0 || w.quarantineCheckRunning || now.Before(w.quarantineCheckAt) {
		return
	}
	if w.commands == nil {
		return
	}
	var lookup func(context.Context, string) (string, error)
	if ctxStore, ok := w.store.(transactionStatusContextStore); ok {
		lookup = ctxStore.TransactionStatusContext
	} else if statusStore, ok := w.store.(transactionStatusStore); ok {
		lookup = func(_ context.Context, xid string) (string, error) {
			return statusStore.TransactionStatus(xid)
		}
	} else {
		return
	}
	pending := make(map[uint64]string, len(w.criticalQuarantineXID))
	for id, xid := range w.criticalQuarantineXID {
		pending[id] = xid
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.quarantineCheckAt = now.Add(quarantineCheckInterval)
	w.quarantineCheckRunning = true
	w.quarantineRemaining = len(pending)
	w.quarantineCancel = cancel
	commands := w.commands
	jobs := make(chan quarantineJob, len(pending))
	for id, xid := range pending {
		jobs <- quarantineJob{id: id, xid: xid}
	}
	close(jobs)
	workers := quarantineScanWorkers
	if len(pending) < workers {
		workers = len(pending)
	}
	for i := 0; i < workers; i++ {
		go func() {
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				status, err := lookup(ctx, job.xid)
				if ctx.Err() != nil {
					return
				}
				select {
				case commands <- command{queuedAt: time.Now(), quarantine: []quarantineStatus{{id: job.id, status: status, err: err}}}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
}

func (w *World) onQuarantineStatus(results []quarantineStatus) {
	if w.quarantineRemaining > len(results) {
		w.quarantineRemaining -= len(results)
	} else {
		w.quarantineRemaining = 0
		w.quarantineCheckRunning = false
		if w.quarantineCancel != nil {
			w.quarantineCancel()
			w.quarantineCancel = nil
		}
	}
	released := false
	for _, result := range results {
		if w.criticalQuarantineXID[result.id] == "" {
			continue
		}
		if _, quarantined := w.criticalQuarantine[result.id]; quarantined {
			if w.quarantineLastStatus == nil {
				w.quarantineLastStatus = make(map[uint64]string)
			}
			status := result.status
			if result.err != nil {
				status = "read_error"
			} else if status == "" {
				status = "unknown"
			}
			w.quarantineLastStatus[result.id] = status
		}
		if result.err != nil || (result.status != "committed" && result.status != "aborted") {
			continue // still unknown: keep every fence
		}
		if c := w.criticalWrites.continuations[result.id]; c != nil && len(c.globalDrops) != 0 {
			w.reconcileGlobalDropWrite(c, true, result.status == "committed")
		}
		if w.releaseVerifiedQuarantine(result.id, result.status) {
			released = true
		}
	}
	if released {
		w.resumeCriticalDisconnects(criticalCompletionBatchLimit)
	}
}

// Count account keys after returning any remaining reservations to their owners.
type quarantineRelease struct {
	released int
	reserved int
}

func (w *World) releaseVerifiedQuarantine(id uint64, status string) bool {
	counts, ok := w.releaseQuarantineFences(id, status)
	if ok {
		log.Printf("critical persistence: completion %d verified as %s; accounts_released=%d accounts_reserved=%d",
			id, status, counts.released, counts.reserved)
	}
	return ok
}

// A partial cleanup can change World state. Keep the operation contained and
// stop polling the already resolved transaction. Staff can see the failure.
func (w *World) releaseCriticalReservation(id uint64, continuation *criticalContinuation, status string) bool {
	if continuation != nil && continuation.releaseErr != nil {
		return false
	}
	if err := continuation.releaseQuarantineOnce(status); err != nil {
		if status == "committed" || status == "aborted" {
			if w.quarantineLastStatus == nil {
				w.quarantineLastStatus = make(map[uint64]string)
			}
			w.quarantineLastStatus[id] = status
		}
		delete(w.criticalQuarantineXID, id)
		log.Printf("critical persistence: completion %d reservation cleanup failed: %v", id, err)
		return false
	}
	return true
}

func (w *World) releaseQuarantineFences(id uint64, status string) (quarantineRelease, bool) {
	var counts quarantineRelease
	if w.criticalWrites == nil || w.criticalWrites.queue == nil {
		return counts, false
	}
	queue := w.criticalWrites.queue
	pending := queue.pending[id]
	if pending == nil || !pending.quarantined || pending.instances || pending.guilds {
		delete(w.criticalQuarantineXID, id)
		return counts, false
	}
	continuation := w.criticalWrites.continuations[id]
	if continuation != nil && continuation.sharedWorld {
		delete(w.criticalQuarantineXID, id)
		return counts, false
	}
	if !w.releaseCriticalReservation(id, continuation, status) {
		return counts, false
	}
	delete(queue.pending, id)
	// Another unresolved quarantine of the same participant keeps its fence.
	for _, key := range pending.keys {
		if queue.failedAccounts[key] == id {
			if other := queue.pendingHolding(id, key, false, true); other != 0 {
				queue.failedAccounts[key] = other
			} else {
				delete(queue.failedAccounts, key)
			}
		}
		if queue.accounts[key] == id {
			queue.returnKey(queue.accounts, pending, id, key, false)
		}
		// Admission rejects duplicate account keys before creating the reservation.
		if queue.accounts[key] == 0 && queue.failedAccounts[key] == 0 {
			counts.released++
		} else {
			counts.reserved++
		}
	}
	for _, uid := range pending.uids {
		if queue.failedCharacters[uid] == id {
			if other := queue.pendingHolding(id, uid, true, true); other != 0 {
				queue.failedCharacters[uid] = other
			} else {
				delete(queue.failedCharacters, uid)
			}
		}
		if queue.characters[uid] == id {
			queue.returnKey(queue.characters, pending, id, uid, true)
		}
	}
	queue.quarantined--
	delete(w.criticalWrites.continuations, id)
	delete(w.criticalQuarantine, id)
	delete(w.criticalQuarantineXID, id)
	delete(w.quarantineLastStatus, id)
	metricCriticalQuarantineReleased.Add(1)
	return counts, true
}
