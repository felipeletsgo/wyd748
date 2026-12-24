package game

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/store"
)

const criticalCompletionBatchLimit = 8

// criticalPersistenceOwner retains gameplay continuations on the World actor.
// NewWorld initializes it when the backend certifies the required atomic writes.
type criticalPersistenceOwner struct {
	activeWorld *World
	// versioned is the World whose guild writes carry row versions (W9
	// phase 3); it runs without a cluster.
	versioned     *World
	queue         *criticalPersistence
	continuations map[uint64]*criticalContinuation
	// groundDrops holds the identities that players put on the ground.
	groundDrops map[string]struct{}
}

type criticalContinuation struct {
	world *World
	// Retain the original fences if post-acknowledgement publication fails.
	reservation *criticalPersistencePending
	// Shared gameplay ownership is independent of the durable aggregate type.
	// Ground objects and pending mob deaths cannot be discarded per account.
	sharedWorld bool
	// Global drop reservations are independent of the fenced kill state.
	globalDrops []*globalDropReservation
	// Retain admission ownership independently of callbacks, which are dropped
	// after failure. Recovery must never evict a replacement session/account.
	bindings          []criticalPlayerBinding
	apply             func(criticalPersistenceResult) error
	afterAck          func(criticalPersistenceResult) error
	reject            func(criticalPersistenceResult) error
	releaseQuarantine func(status string)
	releaseErr        error
	delivered         bool
	err               error
}

func (c *criticalContinuation) releaseQuarantineOnce(status string) error {
	if c == nil {
		return nil
	}
	if release := c.releaseQuarantine; release != nil {
		c.releaseQuarantine = nil
		c.releaseErr = applyCriticalContinuation(func(criticalPersistenceResult) error {
			release(status)
			return nil
		}, criticalPersistenceResult{})
	}
	return c.releaseErr
}

func newCriticalPersistenceOwner(queue *criticalPersistence) *criticalPersistenceOwner {
	return &criticalPersistenceOwner{queue: queue, continuations: make(map[uint64]*criticalContinuation)}
}

// submit registers the continuation before the actor can consume its result.
// Workers never receive this callback. Rejection does not invoke it.
func (owner *criticalPersistenceOwner) submit(write criticalWrite, apply func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitPhased(write, apply, nil)
}

func (owner *criticalPersistenceOwner) submitPhased(write criticalWrite, apply, afterAck func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitWithRejection(write, apply, afterAck, nil)
}

// Rejection recovery is opt-in. Its callback must verify retained live state
// and settle only failure effects; it cannot assume an ordinary error rejected
// the durable write. Workers never receive any of these actor callbacks.
func (owner *criticalPersistenceOwner) submitWithRejection(write criticalWrite, apply, afterAck, reject func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitWrite(write, false, apply, afterAck, reject)
}

// submitBackground registers a background account snapshot (W7). Later
// writes of its participants park behind it rather than refuse admission.
func (owner *criticalPersistenceOwner) submitBackground(write criticalWrite, apply, reject func(criticalPersistenceResult) error) (uint64, error) {
	return owner.submitWrite(write, true, apply, nil, reject)
}

func (owner *criticalPersistenceOwner) submitWrite(write criticalWrite, background bool, apply, afterAck, reject func(criticalPersistenceResult) error) (uint64, error) {
	if owner == nil || owner.queue == nil || apply == nil {
		return 0, errors.New("critical persistence: missing owner, queue or continuation")
	}
	w := owner.activeWorld
	if w != nil && write.instances != nil {
		if w.cluster == nil || len(write.instanceKeys) == 0 || instanceKeysMatchChannel(write.instanceKeys, w.instanceRowChannel()) {
			write.instances = w.channelInstanceSnapshotView(write.instances)
		}
	}
	if v := owner.versioned; v != nil && write.guilds != nil {
		if _, ok := owner.queue.store.(criticalGameStateRowsStore); ok {
			write.guildVersionKeys = v.versionedGuildKeys(write)
		}
	}
	var id uint64
	var err error
	if background {
		id, err = owner.queue.submitBackground(write)
	} else {
		id, err = owner.queue.submit(write)
	}
	if err != nil {
		observeCriticalAdmission(err)
		return 0, err
	}
	if w != nil && w.cluster != nil && write.instances != nil {
		keys := slices.Clone(write.instanceKeys)
		saved := instanceSnapshotForKeys(write.instances, keys).Clone()
		next := apply
		apply = func(result criticalPersistenceResult) error {
			if result.err == nil {
				if keys != nil {
					w.mergeCommittedChannelInstances(saved, keys)
				} else {
					w.committedChannelInstances(saved)
				}
			}
			return next(result)
		}
	}
	if v := owner.versioned; v != nil && write.guildVersionKeys != nil {
		versioned, next, nextReject := write, apply, reject
		apply = func(result criticalPersistenceResult) error {
			if result.err != nil {
				v.guildConflict(versioned, result.err)
				return next(result)
			}
			if err := next(result); err != nil {
				return err
			}
			v.advanceGuildVersions(versioned)
			return nil
		}
		if nextReject != nil {
			reject = func(result criticalPersistenceResult) error {
				v.guildConflict(versioned, result.err)
				return nextReject(result)
			}
		}
	}
	owner.continuations[id] = &criticalContinuation{world: w, reservation: owner.queue.pending[id],
		apply: apply, afterAck: afterAck, reject: reject}
	return id, nil
}

// complete applies a result once on the actor. Only an adapter-certified
// rejection with a successful explicit rejection continuation can settle a
// failed write. Other store or pre-ack failures retain every account fence and
// pending capacity until containment. A post-ack failure has already released
// admission; containment restores its failure fences before delivery yields.
// Neither failure permits automatic replay or rollback.
func (owner *criticalPersistenceOwner) complete(result criticalPersistenceResult) (err error) {
	defer func() {
		if err != nil {
			// The failed write may still commit later. A parked newer write
			// must never follow it, so refuse each one before it starts. A
			// failed background snapshot then holds input like any write.
			owner.queue.rejectSuccessors(result.id)
			if pending := owner.queue.pending[result.id]; pending != nil {
				pending.background = false
			}
		}
	}()
	pending := owner.queue.pending[result.id]
	continuation := owner.continuations[result.id]
	if pending == nil || continuation == nil || continuation.delivered {
		return errors.New("critical persistence: unknown or duplicate completion")
	}
	pending.completed = true
	continuation.delivered = true
	rejected := result.err != nil && store.IsWriteRejected(result.err) &&
		!errors.Is(result.err, errCriticalPersistenceIndeterminate) && continuation.reject != nil
	if rejected {
		if err := applyCriticalContinuation(continuation.reject, result); err != nil {
			continuation.err = errors.Join(result.err, err)
		}
	} else {
		continuation.err = errors.Join(result.err, applyCriticalContinuation(continuation.apply, result))
	}
	if continuation.err != nil {
		// The continuation may capture live objects. After first delivery its
		// error and the account fences suffice; do not retain/replay its closure.
		continuation.apply = nil
		continuation.afterAck = nil
		continuation.reject = nil
		return continuation.err
	}
	if err := owner.queue.acknowledge(result.id); err != nil {
		continuation.apply = nil
		continuation.afterAck = nil
		continuation.reject = nil
		continuation.err = err
		return err
	}
	if rejected {
		// A rejected proposal has no committed success state to publish. Its
		// failure continuation settled under the fence, on this actor delivery.
		delete(owner.continuations, result.id)
		return nil
	}
	// Still inside one actor delivery: guarded gameplay reconciliation may now
	// run without its own persistence fence. No command/tick can interleave.
	if continuation.afterAck != nil {
		afterAck := continuation.afterAck
		continuation.apply, continuation.afterAck, continuation.reject = nil, nil, nil
		continuation.releaseQuarantine = nil
		if err := applyCriticalContinuation(afterAck, result); err != nil {
			continuation.err = err
			return err // World contains this confirmed, non-replayable failure.
		}
	}
	delete(owner.continuations, result.id)
	return nil
}

func applyCriticalContinuation(apply func(criticalPersistenceResult) error, result criticalPersistenceResult) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("critical persistence: continuation panic after persistence: %v", failure)
		}
	}()
	return apply(result)
}

// criticalCompletionChannel is nil when the coordinator is disabled. A nil
// select case introduces no worker or polling goroutine.
func (w *World) criticalCompletionChannel() <-chan criticalPersistenceResult {
	if w.criticalWrites == nil {
		return nil
	}
	return w.criticalWrites.queue.results
}

func (w *World) processCriticalCompletions(limit int) {
	if w.criticalWrites == nil {
		return
	}
	for range limit {
		result, ok := w.criticalWrites.queue.poll()
		if !ok {
			return
		}
		w.applyCriticalCompletion(result)
	}
}

func (w *World) applyCriticalCompletion(result criticalPersistenceResult) {
	defer w.batchRoster()()
	continuation := w.criticalWrites.continuations[result.id]
	if w.cluster != nil && continuation != nil && continuation.world != nil && continuation.world != w {
		w.cluster.inWorld(continuation.world, func() { continuation.world.applyCriticalCompletion(result) })
		return
	}
	if match := w.playerChallenge; match != nil && !match.terminal && !w.now().Before(match.endsAt) {
		w.freezeChallengeResult(w.now())
	}
	w.captureWarCutoffs(w.now())
	w.captureDueQuizAnswers()
	if w.nextMountDeadline != 0 {
		w.expireTimedMountBonuses(w.now())
	}
	if !result.finishedAt.IsZero() {
		persistenceLatency[result.class].waitForWorld.record(time.Since(result.finishedAt))
	}
	firstDelivery := continuation != nil && !continuation.delivered
	err := w.criticalWrites.complete(result)
	if firstDelivery && err == nil {
		for _, binding := range continuation.bindings {
			player := binding.player
			if player.expiredMountScore != nil {
				if channel := w.playerWorld(player); channel != nil {
					channel.finishTimedMountExpiry(player)
				}
			}
		}
	}
	if firstDelivery && len(continuation.globalDrops) != 0 {
		w.completeGlobalDropWrite(continuation, result.err)
	}
	if err != nil &&
		!(firstDelivery && w.recoverCommittedAccountFailure(result, err)) && !w.containCriticalFailureLocally(result.id, err) {
		// Without account containment, or for shared aggregates and
		// post-acknowledgement failures, fail the entire World closed. Unknown
		// durable outcomes must not feed autosaves or accept further gameplay
		// mutations. Accepted workers still drain.
		log.Printf("CRITICAL: persistence completion %d failed; entering maintenance: %v", result.id, err)
		w.criticalWrites.queue.closeAdmission()
		w.shutdownErr = errors.Join(w.shutdownErr, fmt.Errorf("critical completion %d: %w", result.id, err))
		w.stopGameplay()
		if w.cluster != nil {
			for _, other := range w.cluster.worlds {
				other.stopGameplay()
				other.shutdownErr = errors.Join(other.shutdownErr, w.shutdownErr)
				for _, p := range other.players {
					if p != nil {
						p.PersistencePoisoned = true
						if p.Session != nil {
							p.Session.CloseWithCause(net.CloseCausePersistence, nil)
						}
					}
				}
			}
		}
		for _, player := range w.players {
			if player != nil {
				player.PersistencePoisoned = true
				if player.Session != nil {
					player.Session.CloseWithCause(net.CloseCausePersistence, nil)
				}
			}
		}
	}
	w.drainPendingRuneTrackLeaders()
	w.drainPendingRoomDeaths()
	w.resumeCriticalDisconnects(criticalCompletionBatchLimit)
	// Replay packets that waited behind this reservation before any newer
	// packet of the same session can run.
	w.resumeCriticalDeferredCommands(criticalDeferredReplayLimit)
	w.finishShutdownIfReady()
}
