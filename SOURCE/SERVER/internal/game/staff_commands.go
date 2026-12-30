package game

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync/atomic"
	"time"

	"wydgo/internal/control"
)

// The panel commands share one flow: a request waits for the World goroutine,
// the World checks it again, and a receipt answers a repeated operation.

const staffCommandReceiptLimit = 1024

// actorRequest asks the World for a status, or runs a command when it has one.
type actorRequest[C, R any] struct {
	ctx       context.Context
	actor     string
	command   *C
	authorize func() bool
	reply     chan R
}

// commandReceipt keeps the result of one operation of one staff member.
type commandReceipt[C comparable, R any] struct {
	command C
	result  R
	at      time.Time
}

func receiptExpired(at, now time.Time) bool {
	return !at.IsZero() && now.Sub(at) >= staffReceiptTTL
}

// askActor queues cmd and waits for its reply. Pending admits one request of a
// kind at a time; the handler clears it when it runs.
func askActor[R any](w *World, ctx context.Context, pending *atomic.Bool, cmd command, reply <-chan R) (R, error) {
	var none R
	if err := ctx.Err(); err != nil {
		return none, err
	}
	if !pending.CompareAndSwap(false, true) {
		return none, control.ErrBusy
	}
	cmd.queuedAt = time.Now()
	select {
	case w.commands <- cmd:
	default:
		pending.Store(false)
		return none, control.ErrBusy
	}
	select {
	case result := <-reply:
		return result, nil
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

// staffCommandRefusal checks a command immediately before it runs. It returns
// the refusal code, or an empty text for an admitted command.
func staffCommandRefusal(cmd interface{ Validate() error }, actor string, authorize func() bool) string {
	switch {
	case cmd.Validate() != nil:
		return "invalid_command"
	case actor == "" || authorize == nil || !authorize():
		return "capability_required"
	}
	return ""
}

// repeatedCommand returns the result of an operation that already ran. Conflict
// reports an operation ID that belongs to a different command.
func repeatedCommand[C comparable, R any](receipts map[string]commandReceipt[C, R], key string, cmd C, now time.Time) (result R, repeated, conflict bool) {
	receipt, exists := receipts[key]
	if !exists || receiptExpired(receipt.at, now) {
		return result, false, false
	}
	if receipt.command != cmd {
		return result, false, true
	}
	return receipt.result, true, false
}

// receiptRoom reports whether another receipt fits. A full history first
// discards its expired receipts; a younger receipt is never discarded.
func receiptRoom[C comparable, R any](receipts map[string]commandReceipt[C, R], now time.Time) bool {
	if len(receipts) < staffCommandReceiptLimit {
		return true
	}
	for key, receipt := range receipts {
		if receiptExpired(receipt.at, now) {
			delete(receipts, key)
		}
	}
	return len(receipts) < staffCommandReceiptLimit
}

func keepReceipt[C comparable, R any](receipts *map[string]commandReceipt[C, R], key string, cmd C, result R, now time.Time) {
	if *receipts == nil {
		*receipts = make(map[string]commandReceipt[C, R])
	}
	(*receipts)[key] = commandReceipt[C, R]{command: cmd, result: result, at: now}
}

// ensureEpoch creates the identity of this server start on first use. A new
// process invalidates the targets of an earlier one.
func ensureEpoch(epoch *string) string {
	if *epoch == "" {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			panic(err)
		}
		*epoch = hex.EncodeToString(raw[:])
	}
	return *epoch
}
