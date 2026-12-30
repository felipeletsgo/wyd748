package game

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
	"wydgo/internal/control"
	"wydgo/internal/lang"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
)

func l12Plan(action string, rev int64, suffix string) control.ShutdownCommand {
	c := control.ShutdownCommand{Version: 1, Action: action, OperationID: "maintenance-l12-" + suffix, ExpectedRevision: rev, Reason: "Plan revision check"}
	if action != "cancel" {
		c.Mode = "restart"
		c.DelaySeconds = 120
	}
	return c
}
func TestL12SharedProcessPlan(t *testing.T) {
	a, p, _ := handlerTestWorld(t)
	b, q, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(40000, 0))
	a.channel, b.channel = 1, 2
	a.clock = clock
	b.clock = newFakeClock(clock.Now().Add(-time.Hour))
	WithLanguage(lang.Portuguese)(b)
	cluster := &ChannelCluster{worlds: []*World{a, b}}
	a.cluster, b.cluster = cluster, cluster
	requests := make(chan string, 4)
	a.staffOps.request = func(mode string) { requests <- mode }
	allow := func() bool { return true }
	schedule := l12Plan("schedule", 0, "one")
	r := b.shutdownCommand("staff", schedule, allow)
	if r.Code != "ok" || !r.Status.Available || r.Status.Revision <= 0 || !b.readyForAdmission() || !a.readyForAdmission() {
		t.Fatal(r)
	}
	if panelText(t, p) == panelText(t, q) {
		t.Fatal("notice locale")
	}
	drainPackets(p)
	drainPackets(q)
	if x := a.shutdownCommand("staff", schedule, allow); !x.Replayed || x.Status.Revision != r.Status.Revision || p.Session.QueuedPacketsForTest()+q.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("shared receipt", x)
	}
	if x := b.shutdownCommand("staff", schedule, func() bool { return false }); x.Code != "capability_required" {
		t.Fatal("revoked replay")
	}
	clock.Advance(time.Minute)
	if b.tickShutdownCountdown(b.now()) || !a.tickShutdownCountdown(a.now()) || a.tickShutdownCountdown(a.now()) {
		t.Fatal("duplicate cutoff")
	}
	for _, w := range []*World{a, b} {
		if w.readyForAdmission() || !w.shutdownStatus().LoginsBlocked {
			t.Fatal("admission open")
		}
		s := gameNet.NewTestSession(71, 8)
		w.onLogin(s, make([]byte, 48))
		w.authPending = map[*gameNet.Session]bool{s: true}
		w.onLoginResult(s, &loginResult{})
		if w.authPending[s] || w.players[s] != nil || s.QueuedPacketsForTest() != 2 {
			t.Fatal("login fence", w.channel)
		}
	}
	edit := l12Plan("reschedule", r.Status.Revision, "edit")
	edit.Mode = "shutdown"
	updated := a.shutdownCommand("staff", edit, allow)
	if updated.Code != "ok" || updated.Status.Revision == r.Status.Revision || !b.readyForAdmission() {
		t.Fatal(updated)
	}
	drainPackets(p)
	drainPackets(q)
	for _, action := range []string{"cancel", "reschedule"} {
		stale := l12Plan(action, r.Status.Revision, "old-"+action)
		result := b.shutdownCommand("staff", stale, allow)
		if result.Code != "stale_plan" || result.Status.Revision != updated.Status.Revision || !updated.Status.At.Equal(*result.Status.At) || p.Session.QueuedPacketsForTest()+q.Session.QueuedPacketsForTest() != 0 {
			t.Fatal(result)
		}
	}
	cancel := l12Plan("cancel", updated.Status.Revision, "clear")
	if result := b.shutdownCommand("staff", cancel, allow); result.Code != "ok" || a.shutdownStatus().Scheduled {
		t.Fatal(result)
	}
	if x := a.shutdownCommand("staff", l12Plan("schedule", 0, "second"), allow); x.Code != "ok" {
		t.Fatal(x)
	}
	if x := b.shutdownCommand("staff", cancel, allow); !x.Replayed || !x.Status.Scheduled {
		t.Fatal(x)
	}
	clock.Advance(2 * time.Minute)
	for _, w := range []*World{b, a, b, a} {
		w.tickShutdownCountdown(clock.Now())
	}
	select {
	case mode := <-requests:
		if mode != "restart" {
			t.Fatal(mode)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no request")
	}
	if len(requests) != 0 || !a.staffOps.shutdown.requested || b.staffOps.shutdown != nil {
		t.Fatal("duplicate request")
	}
}

func TestL12DeadlineOrder(t *testing.T) {
	for _, delta := range []time.Duration{-1, 0, 1} {
		for _, first := range []bool{false, true} {
			for _, action := range []string{"cancel", "reschedule"} {
				t.Run(fmt.Sprintf("%s/%d/tick%t", action, delta, first), func(t *testing.T) {
					w := newZoneTestWorld()
					clock := newFakeClock(time.Unix(90000, 0))
					w.clock = clock
					requests := make(chan string, 3)
					w.staffOps.request = func(m string) { requests <- m }
					allow := func() bool { return true }
					r := w.shutdownCommand("staff", l12Plan("schedule", 0, "init"), allow)
					clock.Advance(120*time.Second + delta)
					if first {
						w.tickShutdownCountdown(clock.Now())
					}
					cmd := l12Plan(action, r.Status.Revision, "boundary")
					x := w.shutdownCommand("staff", cmd, allow)
					if delta < 0 && x.Code != "ok" || delta >= 0 && x.Code != "already_started" {
						t.Fatal(x)
					}
					if y := w.shutdownCommand("staff", cmd, allow); !y.Replayed || y.Code != x.Code {
						t.Fatal(y)
					}
					w.tickShutdownCountdown(clock.Now())
					if delta >= 0 {
						select {
						case <-requests:
						case <-time.After(10 * time.Second):
							t.Fatal("missing request")
						}
					}
					if len(requests) > 0 {
						t.Fatal("duplicate request")
					}
				})
			}
		}
	}
}

func TestL12QueuedMaintenanceSnapshot(t *testing.T) {
	w := newZoneTestWorld()
	w.channel = 1
	w.clock = newFakeClock(time.Unix(20000, 0))
	w.commands = make(chan command, 8)
	issued := make(chan MaintenanceRequest, 4)
	WithDistributedMaintenance(func(r MaintenanceRequest) { issued <- r })(w)
	base := time.Unix(99000, 0)
	at := base.Add(64 * time.Second)
	plan := store.MaintenancePlan{ID: 11, Revision: 11, At: &at, AsOf: base, Phase: "scheduled", Mode: "restart", Channels: []int16{1}}
	deliver := func(label string, age time.Duration, cancelled bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		done := make(chan struct{})
		go func(p store.MaintenancePlan) {
			defer close(done)
			w.enqueueMaintenance(ctx, label, p, time.Now().Add(-age))
		}(plan)
		select {
		case c := <-w.commands:
			if cancelled {
				cancel()
			}
			w.handleStaff(c.staff)
		case <-ctx.Done():
			t.Fatal("missing command")
		}
		<-done
	}
	deliver("control.maintenance.apply", 5*time.Second, false)
	if !w.shutdownLoginsBlocked(w.now()) || plan.AsOf != base || w.distributedShutdownStatus(plan).LoginsBlocked {
		t.Fatal("queue age or shared snapshot")
	}
	deadline := w.staffOps.shutdown.at
	deliver("control.maintenance.poll", 0, false)
	plan.Revision--
	deliver("control.maintenance.apply", 0, false)
	if !deadline.Equal(w.staffOps.shutdown.at) {
		t.Fatal("late delivery changed deadline")
	}
	plan.Revision, plan.ID = 12, 12
	deliver("control.maintenance.poll", 70*time.Second, true)
	if w.staffOps.distributed.revision != 11 {
		t.Fatal("cancelled apply")
	}
	deliver("control.maintenance.poll", 70*time.Second, false)
	if w.tickShutdownCountdown(w.now()) || !w.shutdownLoginsBlocked(w.now()) || len(issued) != 0 {
		t.Fatal("drain without database")
	}
	plan.Revision, plan.Phase = 13, "draining"
	deliver("control.maintenance.poll", 0, false)
	plan.Revision++
	deliver("control.maintenance.apply", 0, false)
	select {
	case r := <-issued:
		if r.PlanID != 12 {
			t.Fatal(r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("missing drain")
	}
	if len(issued) != 0 {
		t.Fatal("duplicate drain")
	}
}

func TestL12MaintenanceRevisionPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	type response struct {
		p      store.MaintenancePlan
		code   string
		replay bool
		err    error
	}
	apply := func(c control.ShutdownCommand, allow bool) response {
		p, code, replay, err := db.ChangeMaintenance(ctx, "owner", c, []int16{1, 2}, func() bool { return allow })
		return response{p, code, replay, err}
	}
	start := time.Now()
	r := apply(l12Plan("schedule", 0, "db-start"), true)
	t.Log("initial database transaction duration", time.Since(start))
	if r.err != nil || r.code != "ok" {
		t.Fatal(r)
	}
	rev := r.p.Revision
	edit := l12Plan("reschedule", rev, "db-edit")
	edit.Mode = "shutdown"
	ch := make(chan response, 2)
	for range 2 {
		go func() { ch <- apply(edit, true) }()
	}
	a, b := <-ch, <-ch
	if a.err != nil || b.err != nil || a.code != "ok" || b.code != "ok" || a.replay == b.replay || a.p.Revision != rev+1 || a.p.Revision != b.p.Revision {
		t.Fatal(a, b)
	}
	if denied := apply(edit, false); denied.code != "capability_required" {
		t.Fatal(denied)
	}
	for _, action := range []string{"cancel", "reschedule"} {
		stale := l12Plan(action, rev, "db-stale-"+action)
		s := apply(stale, true)
		if s.code != "stale_plan" || s.p.ID != a.p.ID || !s.p.At.Equal(*a.p.At) || s.p.Mode != "shutdown" {
			t.Fatal(s)
		}
		if retry := apply(stale, true); !retry.replay || retry.code != s.code {
			t.Fatal(retry)
		}
		stale.ExpectedRevision = a.p.Revision
		if conflict := apply(stale, true); conflict.code != "operation_conflict" {
			t.Fatal(conflict)
		}
	}
	cancelPlan := l12Plan("cancel", a.p.Revision, "db-cancel")
	if c := apply(cancelPlan, true); c.code != "ok" || c.p.Phase != "cancelled" {
		t.Fatal(c)
	}
	replacement := apply(l12Plan("schedule", 0, "db-next"), true)
	if replacement.code != "ok" {
		t.Fatal(replacement)
	}
	cancelPlan.OperationID += "2"
	if stale := apply(cancelPlan, true); stale.code != "stale_plan" || stale.p.ID != replacement.p.ID {
		t.Fatal(stale)
	}
}

func TestL12DeadlineSnapshotPrecision(t *testing.T) {
	w := newZoneTestWorld()
	w.channel = 2
	clock := newFakeClock(time.Unix(40000, 900000001))
	w.clock = clock
	for _, left := range []time.Duration{-1, 0, 1, time.Second - 1, time.Second, time.Second + 1} {
		at := clock.Now().Add(left)
		w.staffOps.shutdown = &shutdownPlan{at: at, mode: "shutdown"}
		w.staffOps.shutdownRevision = 99
		peer := w.distributedShutdownStatus(store.MaintenancePlan{Revision: 99, Channels: []int16{1, 2}, Completed: []int16{2}, AsOf: clock.Now(), At: &at, Phase: "draining", Mode: "shutdown"})
		local := w.shutdownStatus()
		expected := int64(0)
		if left > 0 {
			expected = 1
		}
		if left > time.Second {
			expected = 2
		}
		if local.SecondsRemaining != expected || peer.SecondsRemaining != expected || peer.LoginsBlocked || !local.LoginsBlocked || local.Revision != peer.Revision {
			t.Fatal(left, local, peer)
		}
	}
}
