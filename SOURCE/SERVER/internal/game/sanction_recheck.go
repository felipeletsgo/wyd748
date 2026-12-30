package game

import (
	"context"
	"log"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/store"
)

// The message that carries a sanction to another channel is best effort. This
// check applies a lost message, so a ban does not wait for the next login.
const (
	sanctionRecheckInterval = time.Minute
	sanctionRecheckTimeout  = 10 * time.Second
)

type sanctionBatchStore interface {
	ActiveSanctionStates(context.Context, []string) (map[string]store.SanctionState, error)
}

// tickSanctionRecheck compares the connected accounts with the stored
// sanctions. Database I/O never runs on the World goroutine.
func (w *World) tickSanctionRecheck(now time.Time) {
	batch, ok := w.store.(sanctionBatchStore)
	if !ok || now.Before(w.staffOps.recheckAt) || w.staffOps.rechecking.Load() {
		return
	}
	first := w.staffOps.recheckAt.IsZero()
	w.staffOps.recheckAt = now.Add(sanctionRecheckInterval)
	backend, ok := w.sanctionBackend()
	if first || !ok {
		return
	}
	mutes := make(map[string]time.Time)
	keys := make([]string, 0, len(w.players))
	for _, p := range w.players {
		if p == nil || p.Account == nil {
			continue
		}
		key := accountSessionKey(p.Account.Name)
		mutes[key], _ = activeUntil(w.staffOps.mutes, key, now)
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return
	}
	w.staffOps.rechecking.Store(true)
	go func() {
		defer w.staffOps.rechecking.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), sanctionRecheckTimeout)
		defer cancel()
		states, err := batch.ActiveSanctionStates(ctx, keys)
		if err != nil {
			log.Printf("sanction recheck failed: %v", err)
			return
		}
		for key, mute := range mutes {
			state := states[key]
			if state.BanUntil.IsZero() && state.MuteUntil.Equal(mute) {
				continue
			}
			notify := "revoke"
			if !state.MuteUntil.IsZero() {
				notify = control.SanctionMute
			}
			// This reads the account again and keeps the order of newer changes.
			w.pushSanctionState(ctx, backend, key, notify)
		}
	}()
}
