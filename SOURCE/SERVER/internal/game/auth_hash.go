package game

import (
	"expvar"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/net"
)

// Password hash admission (DOCS/server/server-correction-plan.md, W2/D9).
// auth_hash_concurrency bounds PBKDF2 work only. Account and sanction reads
// run without a hash slot, so slow storage cannot hold CPU capacity. A waiting
// attempt stops at authHashMaxWait or when its session closes.
const authHashMaxWait = 2 * time.Second

var (
	metricAuthHashWaitBuckets = expvar.NewMap("world_auth_hash_wait_buckets")
	metricAuthHashBusy        = expvar.NewInt("world_auth_hash_busy_total")
)

// authInFlightCapacity bounds authentication goroutines, which may wait on
// storage. It stays a fixed multiple of hash slots, so waiting is bounded too.
func authInFlightCapacity(hashConcurrency int) int {
	return min(max(16, 4*hashConcurrency), 256)
}

type authHashGate struct {
	slots       chan struct{}
	session     *net.Session
	login       bool
	hashStarted time.Time
}

// hashGate returns a nil interface without configured slots; Authenticate
// then hashes without a limit, as direct handler tests expect.
func (w *World) hashGate(s *net.Session) account.HashGate {
	if w.hashSlots == nil {
		return nil
	}
	return &authHashGate{slots: w.hashSlots, session: s, login: true}
}

func (g *authHashGate) Acquire() bool {
	started := time.Now()
	select {
	case g.slots <- struct{}{}:
		g.recordAcquired(started)
		return true
	default:
	}
	timer := time.NewTimer(authHashMaxWait)
	defer timer.Stop()
	select {
	case g.slots <- struct{}{}:
		g.recordAcquired(started)
		return true
	case <-timer.C:
		if g.login {
			loginLatency.hashTimedOut.record(time.Since(started))
		}
	case <-g.session.Done():
		if g.login {
			loginLatency.hashCancelled.record(time.Since(started))
		}
	}
	metricAuthHashBusy.Add(1)
	return false
}

func (g *authHashGate) recordAcquired(started time.Time) {
	wait := time.Since(started)
	observeBucket(metricAuthHashWaitBuckets, wait)
	if g.login {
		loginLatency.waitForHash.record(wait)
		g.hashStarted = time.Now()
	}
}

func (g *authHashGate) Release() {
	if g.login {
		loginLatency.hashWork.record(time.Since(g.hashStarted))
	}
	<-g.slots
}
