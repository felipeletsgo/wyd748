package game

import (
	"context"
	"log"
	"wydgo/internal/control"
)

// MODERNIZACAO_COMPATIVEL: reuse the normal authoritative disconnect lifecycle.
type kickReceipt = commandReceipt[control.KickCommand, control.KickResult]
type kickRequest struct {
	ctx       context.Context
	actor     string
	command   control.KickCommand
	authorize func() bool
	reply     chan control.KickResult
	// remote marks a request of another channel process, which checked the
	// epoch; unmatched reports that no session here matched (W9).
	remote    bool
	unmatched bool
}

// Only called on the World goroutine. A new process invalidates old targets.
func (w *World) moderationEpoch() string {
	return ensureEpoch(&w.kickEpoch)
}

func (w *World) KickCommand(ctx context.Context, actor string, c control.KickCommand, authorize func() bool) (control.KickResult, error) {
	if err := c.Validate(); err != nil {
		return control.KickResult{}, err
	}
	req := &kickRequest{ctx: ctx, actor: actor, command: c, authorize: authorize, reply: make(chan control.KickResult, 1)}
	result, err := askActor(w, ctx, &w.kickPending, command{kick: req}, req.reply)
	if err != nil {
		return control.KickResult{}, err
	}
	if req.unmatched && w.remotePeers() > 0 {
		result = w.remoteKick(ctx, actor, c, result)
	}
	return result, nil
}

func (w *World) handleKick(req *kickRequest) {
	if !req.remote {
		defer w.kickPending.Store(false)
	}
	if req.ctx.Err() != nil {
		return
	}
	c := req.command
	r := control.KickResult{OperationID: c.OperationID}
	finish := func(code string) { r.Code = code; req.reply <- r }
	if refusal := staffCommandRefusal(c, req.actor, req.authorize); refusal != "" {
		finish(refusal)
		return
	}
	if req.ctx.Err() != nil {
		return
	}
	if !req.remote && c.Epoch != w.moderationEpoch() {
		finish("stale_target")
		return
	}
	key := req.actor + ":" + c.OperationID
	previous, repeated, conflict := repeatedCommand(w.kickReceipts, key, c, w.now())
	if conflict {
		finish("operation_conflict")
		return
	}
	if repeated {
		previous.Replayed = true
		req.reply <- previous
		return
	}
	if w.shuttingDown {
		finish("server_maintenance")
		return
	}
	if !receiptRoom(w.kickReceipts, w.now()) {
		finish("operation_capacity")
		return
	}
	r.Code = "stale_target"
	for _, p := range w.globalPlayers() {
		s := p.Session
		if s == nil || s.ID != c.ExpectedSessionID || p == nil || p.Session != s || !p.InWorld || p.Char == nil || p.Account == nil ||
			p.Char.UID != c.UID || accountSessionKey(p.Account.Name) != c.Account || s.IsClosed() {
			continue
		}
		// Close first so pending packets cannot act while cleanup/persistence runs.
		s.Close()
		owner := w.playerWorld(p)
		if w.cluster != nil {
			w.cluster.inWorld(owner, func() { owner.onDisconnect(s) })
		} else {
			w.onDisconnect(s)
		}
		r.Code = "ok"
		if p.PersistencePoisoned {
			r.Code = "disconnected_persistence_failed"
		}
		break
	}
	req.unmatched = r.Code == "stale_target"
	if req.unmatched && !req.remote && w.remotePeers() > 0 {
		// Nothing happened here; the owner process keeps the receipt.
		req.reply <- r
		return
	}
	keepReceipt(&w.kickReceipts, key, c, r, w.now())
	log.Printf("[web-admin] kick actor=%q operation=%q reason=%q result=%q uid=%q account=%q session=%d", req.actor, c.OperationID, c.Reason, r.Code, c.UID, c.Account, c.ExpectedSessionID)
	req.reply <- r
}
