package game

import (
	"expvar"
	"sync/atomic"

	"wydgo/internal/control"
	"wydgo/internal/wire"
)

type persistenceClass uint8

const (
	persistenceUnknown persistenceClass = iota
	persistenceAutosave
	persistenceAccount
	persistenceInstance
	persistenceGuild
	persistencePremium
	persistenceParked
	persistenceQuarantine
	persistenceDisconnect
	persistenceSessionOrder
)

var persistenceLabels = [...]string{
	"unknown", "autosave", "account", "instance", "guild", "premium",
	"behind_autosave", "quarantine", "disconnect", "session_order",
}

const (
	retentionOther = iota
	retentionMovement
	retentionCombat
)

var retentionLabels = [...]string{"other", "movement", "combat"}

type persistenceStageLatency struct {
	waitForWorker, worker, waitForWorld commandLatency
}

type deferredStageLatency struct {
	held, arrivalToReplay commandLatency
}

var (
	persistenceLatency [len(persistenceLabels)]persistenceStageLatency
	retentionLatency   [len(retentionLabels)][len(persistenceLabels)]deferredStageLatency
	discardedDeferred  atomic.Int64
)

func init() {
	expvar.Publish("world_persistence_latency_v1", expvar.Func(readPersistenceLatency))
}

func readPersistenceLatency() any {
	type stageReading struct {
		WaitForWorker control.CommandLatencyReading `json:"waitForWorker"`
		Worker        control.CommandLatencyReading `json:"worker"`
		WaitForWorld  control.CommandLatencyReading `json:"waitForWorld"`
	}
	stages := make(map[string]stageReading, len(persistenceLabels))
	for i := range persistenceLatency {
		stage := &persistenceLatency[i]
		stages[persistenceLabels[i]] = stageReading{
			WaitForWorker: stage.waitForWorker.read(), Worker: stage.worker.read(),
			WaitForWorld: stage.waitForWorld.read(),
		}
	}
	type deferredReading struct {
		Held            control.CommandLatencyReading `json:"held"`
		ArrivalToReplay control.CommandLatencyReading `json:"arrivalToReplay"`
	}
	retentions := make(map[string]map[string]deferredReading, len(retentionLabels))
	for i := range retentionLatency {
		classes := make(map[string]deferredReading)
		for j := range retentionLatency[i] {
			metric := &retentionLatency[i][j]
			reading := metric.held.read()
			if reading.MaxMicros != 0 || reading.Buckets[0] != 0 {
				classes[persistenceLabels[j]] = deferredReading{
					Held: reading, ArrivalToReplay: metric.arrivalToReplay.read(),
				}
			}
		}
		retentions[retentionLabels[i]] = classes
	}
	return map[string]any{
		"bucketUpperMicros": control.CommandLatencyBucketMicros, "jobs": stages,
		"retained": retentions, "discarded": discardedDeferred.Load(),
	}
}

func classifyCriticalWrite(write criticalWrite, background bool) persistenceClass {
	switch {
	case background:
		return persistenceAutosave
	case write.donate != nil:
		return persistencePremium
	case write.guilds != nil:
		return persistenceGuild
	case write.instances != nil:
		return persistenceInstance
	default:
		return persistenceAccount
	}
}

func retentionClass(pkt []byte) int {
	if len(pkt) < wire.HeaderSize {
		return retentionOther
	}
	switch wire.ParseHeader(pkt).Type {
	case wire.OpAction, wire.OpActionStop:
		return retentionMovement
	case wire.OpAttackOne, wire.OpAttackTwo, wire.OpAttackMulti:
		return retentionCombat
	default:
		return retentionOther
	}
}

// Attribute a hold to the first input fence observed on arrival. A session
// can pass through more fences before replay.
func (w *World) retentionBlocker(p *Player) persistenceClass {
	if p == nil {
		return persistenceSessionOrder
	}
	if !w.shuttingDown {
		if retained := w.criticalDisconnects[p.Session]; retained != nil && retained.player == p {
			return persistenceDisconnect
		}
	}
	q := w.criticalWrites.queue
	if p.Account != nil {
		key := accountSessionKey(p.Account.Name)
		if cause := q.retentionHolder(q.accounts[key], q.failedAccounts[key]); cause != persistenceUnknown {
			return cause
		}
		for i := range p.Account.Chars {
			uid := p.Account.Chars[i].UID
			if cause := q.retentionHolder(q.characters[uid], q.failedCharacters[uid]); cause != persistenceUnknown {
				return cause
			}
		}
	}
	if p.Char != nil {
		if cause := q.retentionHolder(q.characters[p.Char.UID], q.failedCharacters[p.Char.UID]); cause != persistenceUnknown {
			return cause
		}
	}
	return persistenceSessionOrder
}

func (q *criticalPersistence) retentionHolder(holder, failed uint64) persistenceClass {
	if failed != 0 {
		return persistenceQuarantine
	}
	if !q.holdsInput(holder) {
		return persistenceUnknown
	}
	pending := q.pending[holder]
	if pending == nil {
		return persistenceAccount
	}
	if pending.quarantined {
		return persistenceQuarantine
	}
	if pending.parked != nil {
		return persistenceParked
	}
	return pending.class
}
