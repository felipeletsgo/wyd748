package game

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/store"
)

type maintenanceStore interface {
	LoadMaintenance(context.Context) (store.MaintenancePlan, error)
	AdvanceMaintenance(context.Context) (store.MaintenancePlan, error)
	ChangeMaintenance(context.Context, string, control.ShutdownCommand, []int16, func() bool) (store.MaintenancePlan, string, bool, error)
	CompleteMaintenance(context.Context, int64, uint8) error
}

// MaintenanceRequest identifies a committed shutdown for the process supervisor.
type MaintenanceRequest struct {
	PlanID int64
	Mode   string
}

type distributedMaintenance struct {
	backend  maintenanceStore
	request  func(MaintenanceRequest)
	channels []int16
	revision int64
	planID   int64
	polling  atomic.Bool
}

// WithDistributedMaintenance coordinates independently supervised channels.
func WithDistributedMaintenance(request func(MaintenanceRequest)) WorldOption {
	return func(w *World) {
		w.staffOps.distributed = &distributedMaintenance{request: request, revision: -1}
	}
}

func (w *World) loadMaintenanceAtBoot() error {
	state := w.staffOps.distributed
	if state == nil {
		return nil
	}
	backend, ok := w.store.(maintenanceStore)
	if !ok || len(w.remoteChannels) == 0 || state.request == nil {
		return errors.New("standalone channel maintenance requires a shared backend, peers and a shutdown hook")
	}
	state.backend = backend
	state.channels = []int16{int16(w.channel)}
	for peer := range w.remoteChannels {
		if peer != w.channel {
			state.channels = append(state.channels, int16(peer))
		}
	}
	slices.Sort(state.channels)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	plan, err := backend.LoadMaintenance(ctx)
	if err != nil {
		return err
	}
	// Establish the admission state before serving any client. The actor
	// requests a due shutdown only once the normal command loop is running.
	if w.maintenancePending(plan) {
		w.staffOps.shutdown = w.localMaintenancePlan(plan)
	}
	return nil
}

func (w *World) maintenancePending(plan store.MaintenancePlan) bool {
	channel := int16(w.channel)
	return plan.At != nil && (plan.Phase == "scheduled" || plan.Phase == "draining") &&
		slices.Contains(plan.Channels, channel) && !slices.Contains(plan.Completed, channel)
}

func (w *World) localMaintenancePlan(plan store.MaintenancePlan) *shutdownPlan {
	left := plan.At.Sub(plan.AsOf)
	return &shutdownPlan{mode: plan.Mode, at: w.now().Add(left), actor: plan.Actor, reason: plan.Reason, lastMark: left}
}

func (w *World) distributedShutdownStatus(plan store.MaintenancePlan) control.ShutdownStatus {
	status := control.ShutdownStatus{Version: 1, AsOf: plan.AsOf.UTC(), Revision: plan.Revision, Available: true}
	if plan.At != nil && (plan.Phase == "scheduled" || plan.Phase == "draining") {
		at := plan.At.UTC()
		status.Scheduled, status.Mode, status.At = true, plan.Mode, &at
		status.Actor, status.Reason = plan.Actor, plan.Reason
		left := at.Sub(plan.AsOf)
		status.SecondsRemaining = maintenanceSeconds(left)
		status.LoginsBlocked = w.maintenancePending(plan) && (plan.Phase == "draining" || left <= control.ShutdownLoginCutoff)
	}
	return status
}

func (w *World) changeDistributedMaintenance(ctx context.Context, actor string, cmd control.ShutdownCommand, authorize func() bool) (control.ShutdownResult, error) {
	state := w.staffOps.distributed
	plan, code, replayed, err := state.backend.ChangeMaintenance(ctx, actor, cmd, state.channels, authorize)
	if err != nil {
		return control.ShutdownResult{}, err
	}
	// Polling remains authoritative if the response arrives after the admin
	// cancels their request or if the actor queue is busy.
	w.enqueueMaintenance(ctx, "control.maintenance.apply", plan, time.Now())
	return control.ShutdownResult{OperationID: cmd.OperationID, Code: code, Replayed: replayed, Status: w.distributedShutdownStatus(plan)}, nil
}

func (w *World) pollMaintenance() {
	state := w.staffOps.distributed
	if state == nil || !state.polling.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer state.polling.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		plan, err := state.backend.AdvanceMaintenance(ctx)
		if err != nil {
			log.Printf("channel %d: poll maintenance: %v", w.channel, err)
			return
		}
		w.enqueueMaintenance(ctx, "control.maintenance.poll", plan, time.Now())
	}()
}

// Only the actor copy ages in the command queue. Keep the database
// timestamp in the caller's response and let the database decide the drain.
func (w *World) enqueueMaintenance(ctx context.Context, label string, plan store.MaintenancePlan, received time.Time) {
	_ = w.submitStaff(ctx, label, func() {
		plan.AsOf = plan.AsOf.Add(time.Since(received))
		w.applyMaintenance(plan)
	})
}

// applyMaintenance runs on the actor. Repeated reads and late responses cannot
// regress the plan or issue a second shutdown request for this process.
func (w *World) applyMaintenance(plan store.MaintenancePlan) {
	state := w.staffOps.distributed
	if w.shuttingDown || plan.Revision <= state.revision {
		return
	}
	previous := w.staffOps.shutdown
	state.revision = plan.Revision
	if !w.maintenancePending(plan) {
		w.staffOps.shutdown = nil
		if plan.Phase == "cancelled" && previous != nil {
			w.staffNotice(func(c *World) string { return c.msg("_WG_Maintenance_Cancelled") })
		}
		return
	}
	if previous == nil || state.planID != plan.ID {
		w.staffOps.shutdown = w.localMaintenancePlan(plan)
		state.planID = plan.ID
	}
	local := w.staffOps.shutdown
	if plan.Phase == "draining" {
		if !local.requested {
			local.requested = true
			w.staffNotice(func(c *World) string { return c.msg("_NN_ServerReboot_Now") })
			go state.request(MaintenanceRequest{PlanID: plan.ID, Mode: plan.Mode})
		}
	} else if previous != local && local.lastMark > 0 {
		w.staffNotice(func(c *World) string { return c.shutdownNotice(local.mode, local.lastMark) })
	}
}

// CompleteScheduledMaintenance records a channel only after its final drain.
func (w *World) CompleteScheduledMaintenance(ctx context.Context, planID int64) error {
	return w.staffOps.distributed.backend.CompleteMaintenance(ctx, planID, w.channel)
}
