package game

import (
	"expvar"
	"sync/atomic"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/control"
	"wydgo/internal/model"
)

var loginLatency struct {
	slotGranted, slotRefused, entryWorkerRefused       atomic.Int64
	waitForHash, hashTimedOut, hashCancelled, hashWork commandLatency
	accountRead, accountReload, characterRead          commandLatency
	authToWorld, reloadToWorld, entryToWorld           commandLatency
	entry, publish                                     commandLatency
}

func init() {
	expvar.Publish("world_login_stage_latency_v1", expvar.Func(readLoginLatency))
}

func readLoginLatency() any {
	return map[string]any{
		"bucketUpperMicros":  control.CommandLatencyBucketMicros,
		"slotGranted":        loginLatency.slotGranted.Load(),
		"slotRefused":        loginLatency.slotRefused.Load(),
		"entryWorkerRefused": loginLatency.entryWorkerRefused.Load(),
		"stages": map[string]control.CommandLatencyReading{
			"waitForHash":      loginLatency.waitForHash.read(),
			"hashTimeout":      loginLatency.hashTimedOut.read(),
			"hashCancelled":    loginLatency.hashCancelled.read(),
			"hashWork":         loginLatency.hashWork.read(),
			"accountRead":      loginLatency.accountRead.read(),
			"accountReload":    loginLatency.accountReload.read(),
			"characterRead":    loginLatency.characterRead.read(),
			"authToWorld":      loginLatency.authToWorld.read(),
			"reloadToWorld":    loginLatency.reloadToWorld.read(),
			"entryToWorld":     loginLatency.entryToWorld.read(),
			"characterEntry":   loginLatency.entry.read(),
			"publishCharacter": loginLatency.publish.read(),
		},
	}
}

type loginReadStore struct{ account.AuthStore }

func (s loginReadStore) LoadAccount(name string) (*model.Account, error) {
	start := time.Now()
	acc, err := s.AuthStore.LoadAccount(name)
	loginLatency.accountRead.record(time.Since(start))
	return acc, err
}
