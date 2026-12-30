package game

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// MODERNIZACAO_COMPATIVEL: ordinary item delivery, no new client packet.
// Event lifetime is explicitly process-local; a restart never resumes issuance.
type globalDropState struct {
	status   control.GlobalDropStatus
	reserved int
}
type globalDropReceipt = commandReceipt[control.GlobalDropCommand, control.GlobalDropResult]
type globalDropRequest = actorRequest[control.GlobalDropCommand, control.GlobalDropResult]

func (w *World) GlobalDropStatus(ctx context.Context) (control.GlobalDropStatus, error) {
	r, err := w.enqueueGlobalDrop(&globalDropRequest{ctx: ctx})
	return r.Status, err
}
func (w *World) GlobalDropCommand(ctx context.Context, actor string, cmd control.GlobalDropCommand, authorize func() bool) (control.GlobalDropResult, error) {
	if err := cmd.Validate(); err != nil {
		return control.GlobalDropResult{}, err
	}
	return w.enqueueGlobalDrop(&globalDropRequest{ctx: ctx, actor: actor, command: &cmd, authorize: authorize})
}
func (w *World) enqueueGlobalDrop(req *globalDropRequest) (control.GlobalDropResult, error) {
	req.reply = make(chan control.GlobalDropResult, 1)
	return askActor(w, req.ctx, &w.globalDropPending, command{globalDrop: req}, req.reply)
}
func (w *World) globalDropSnapshot() control.GlobalDropStatus {
	ensureEpoch(&w.globalDropEpoch)
	if !w.shuttingDown {
		w.tickGlobalDrop(w.now())
	}
	s := control.GlobalDropStatus{}
	if w.globalDrop != nil {
		s = w.globalDrop.status
		s.Reserved = w.globalDrop.reserved
	}
	s.Version, s.Epoch, s.AsOf = 1, w.globalDropEpoch, w.now().UTC()
	return s
}
func (w *World) handleGlobalDrop(req *globalDropRequest) {
	defer w.globalDropPending.Store(false)
	if req.ctx.Err() != nil {
		return
	}
	result := control.GlobalDropResult{Code: "ok", Status: w.globalDropSnapshot()}
	if req.command == nil {
		req.reply <- result
		return
	}
	c := *req.command
	result.OperationID = c.OperationID
	finish := func(code string) { result.Code = code; req.reply <- result }
	if refusal := staffCommandRefusal(c, req.actor, req.authorize); refusal != "" {
		finish(refusal)
		return
	}
	if req.ctx.Err() != nil {
		return
	}
	if w.shuttingDown {
		finish("server_maintenance")
		return
	}
	if c.Epoch != w.globalDropEpoch {
		finish("stale_event")
		return
	}
	key := req.actor + ":" + c.OperationID
	previous, repeated, conflict := repeatedCommand(w.globalDropReceipts, key, c, w.now())
	if conflict {
		finish("operation_conflict")
		return
	}
	if repeated {
		// Return the current state, not a copy from before later changes.
		previous.Replayed, previous.Status = true, w.globalDropSnapshot()
		req.reply <- previous
		return
	}
	// Exhausting the bounded receipt cache must never prevent stopping the
	// current event. This permits at most one extra receipt until restart.
	canStop := c.Action == "stop" && result.Status.Active && c.ExpectedEventID == result.Status.EventID
	if !canStop && !receiptRoom(w.globalDropReceipts, w.now()) {
		finish("operation_capacity")
		return
	}
	code := "ok"
	switch {
	case c.ExpectedEventID != result.Status.EventID:
		code = "stale_event"
	case c.Action == "start" && result.Status.Active:
		code = "event_active"
	case c.Action == "stop" && !result.Status.Active:
		code = "event_inactive"
	case c.Action == "start":
		item, exists := w.items[c.ItemID]
		if !exists || strings.TrimSpace(item.Name) == "" {
			code = "unknown_item"
			break
		}
		now := w.now().UTC()
		var eventID [16]byte
		if _, err := rand.Read(eventID[:]); err != nil {
			code = "event_id_unavailable"
			break
		}
		s := control.GlobalDropStatus{EventID: hex.EncodeToString(eventID[:]), Active: true, ItemID: c.ItemID, ItemName: item.Name,
			RatePercent: c.RatePercent, MaxDrops: c.MaxDrops, StartedAt: &now, Actor: req.actor, OperationID: c.OperationID}
		if c.DurationSeconds > 0 {
			end := now.Add(time.Duration(c.DurationSeconds) * time.Second)
			s.EndsAt = &end
		}
		w.globalDrop = &globalDropState{status: s}
	case c.Action == "stop":
		w.endGlobalDrop("manual")
	}
	result.Code, result.Status = code, w.globalDropSnapshot()

	keepReceipt(&w.globalDropReceipts, key, c, result, w.now())
	log.Printf("[web-admin] global-drop actor=%q operation=%q action=%q reason=%q result=%q item=%d rate=%d max=%d seconds=%d", req.actor, c.OperationID, c.Action, c.Reason, code, c.ItemID, c.RatePercent, c.MaxDrops, c.DurationSeconds)
	req.reply <- result
}
func (w *World) endGlobalDrop(reason string) {
	if w.globalDrop == nil || !w.globalDrop.status.Active {
		return
	}
	s := &w.globalDrop.status
	s.Active, s.EndedBy = false, reason
	log.Printf("[event] global-drop id=%q ended=%q dropped=%d", s.EventID, reason, s.Dropped)
}
func (w *World) tickGlobalDrop(now time.Time) {
	if w.globalDrop != nil && w.globalDrop.status.EndsAt != nil && !now.Before(*w.globalDrop.status.EndsAt) {
		w.endGlobalDrop("time")
	}
}

// Reserve one slot until the inventory transaction or ground delivery settles.
type globalDropReservation struct {
	event      *globalDropState
	owner      groundOwner
	inventory  bool
	unresolved bool
	settled    bool
}

func (w *World) settleGlobalDrop(r *globalDropReservation, delivered bool) {
	if r == nil || r.settled {
		return
	}
	r.settled = true
	r.event.reserved--
	if r.unresolved {
		r.event.status.Unresolved--
	}
	if delivered {
		r.event.status.Dropped++
	}
	if r.event == w.globalDrop && r.event.status.MaxDrops > 0 && r.event.status.Dropped >= r.event.status.MaxDrops {
		w.endGlobalDrop("quantity")
	}
}

func (w *World) completeGlobalDropWrite(c *criticalContinuation, err error) {
	final := err == nil || store.IsWriteRejected(err) && !errors.Is(err, errCriticalPersistenceIndeterminate)
	w.reconcileGlobalDropWrite(c, final, err == nil)
}

// The kill callbacks have finished or been discarded. A ground drop counts
// only at registration. An inventory grant counts on a durable commit.
func (w *World) reconcileGlobalDropWrite(c *criticalContinuation, final, committed bool) {
	pending := c.globalDrops[:0]
	for _, reward := range c.globalDrops {
		if reward.settled {
			continue
		}
		if final || !reward.inventory {
			w.settleGlobalDrop(reward, committed && reward.inventory)
			continue
		}
		if !reward.unresolved {
			reward.unresolved = true
			reward.event.status.Unresolved++
		}
		pending = append(pending, reward)
	}
	clear(c.globalDrops[len(pending):])
	c.globalDrops = pending
}

func (w *World) planGlobalDrop(p *Player, m *Mob) []plannedDrop {
	w.tickGlobalDrop(w.now())
	e := w.globalDrop
	if e == nil || !e.status.Active || p == nil || p.Char == nil || p.Account == nil || p.PersistencePoisoned || m == nil || m.Def == nil || m.Def.Tipo != model.TipoMonstro || m.GuildWarTower {
		return nil
	}
	if e.status.MaxDrops > 0 && e.status.Dropped+e.reserved >= e.status.MaxDrops {
		return nil
	}
	if w.intn(100) >= e.status.RatePercent {
		return nil
	}
	item, err := materializeItem(model.Item{Index: e.status.ItemID})
	if err != nil {
		return nil
	}
	slots, received := w.receiveLoot(p.Char, item, -1)
	e.reserved++
	reservation := &globalDropReservation{event: e, owner: groundOwner{uid: p.Char.UID}, inventory: received && len(slots) > 0}
	if reservation.inventory {
		planned := make([]plannedDrop, 0, len(slots))
		for _, pos := range slots {
			planned = append(planned, plannedDrop{player: p, inventoryPos: pos, item: p.Char.Inv[pos],
				source: "global-drop", sourceSlot: -1})
		}
		planned[0].globalDrop = reservation
		return planned
	}
	return []plannedDrop{{player: p, inventoryPos: -1, item: item, x: m.X, y: m.Y,
		instanceID: strings.TrimSpace(m.InstanceID), source: "global-drop", sourceSlot: -1,
		globalDrop: reservation}}
}
