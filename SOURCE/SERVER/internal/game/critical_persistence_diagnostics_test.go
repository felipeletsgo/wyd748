package game

import (
	"bytes"
	"errors"
	"expvar"
	"fmt"
	"log"
	"strings"
	"testing"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestPersistenceBusyDiagnostics(t *testing.T) {
	account := newShutdownAccount("PrivateOwner")
	account.Chars[0].UID = "private-character"
	key := accountSessionKey(account.Name)
	for _, resource := range []string{"account", "character", "guild", "instance"} {
		q := &criticalPersistence{capacity: 2}
		write := criticalWrite{accounts: []*model.Account{account}}
		switch resource {
		case "account":
			q.accounts = map[string]uint64{key: 1}
		case "character":
			q.failedCharacters = map[string]uint64{account.Chars[0].UID: 1}
		case "guild":
			q.guilds = 1
			write.guilds = &model.GuildRegistry{}
		case "instance":
			q.failedInstances = 1
			write.instances = &model.InstanceStateSnapshot{}
		}
		count := func() int64 {
			if value := metricCriticalBusy.Get(resource); value != nil {
				return value.(*expvar.Int).Value()
			}
			return 0
		}
		before := count()
		id, err := q.submit(write)
		if id != 0 || err != errCriticalPersistenceBusy || !errors.Is(fmt.Errorf("retry: %w", err), errCriticalPersistenceBusy) {
			t.Fatalf("%s: incorrect rejection %d %v", resource, id, err)
		}
		if count() != before+1 || q.lastID != 0 || len(q.pending) != 0 || strings.Contains(err.Error(), "account") {
			t.Fatalf("%s: incorrect accounting or admission", resource)
		}
		q.stopping = true
		if _, err := q.submit(write); err != errCriticalPersistenceStopping || count() != before+1 {
			t.Fatalf("%s: stopping admission counted as busy", resource)
		}
	}
	if strings.Contains(strings.ToLower(metricCriticalBusy.String()), "private") {
		t.Fatal("identity appeared in bounded counters")
	}
}

func TestPersistenceContainmentDiagnostics(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	for _, stopping := range []bool{false, true} {
		state := "accepting"
		if stopping {
			state = "draining"
		}
		for _, size := range []int{1, 2} {
			for _, predecessor := range []bool{false, true} {
				keys := []string{"first", "second"}[:size]
				pending := &criticalPersistencePending{keys: keys, waited: predecessor}
				q := &criticalPersistence{stopping: stopping, pending: map[uint64]*criticalPersistencePending{2: pending}, accounts: make(map[string]uint64)}
				for _, key := range keys {
					q.accounts[key] = 2
				}
				owner := &criticalPersistenceOwner{queue: q, continuations: map[uint64]*criticalContinuation{2: {reservation: pending}}}
				w := &World{criticalWrites: owner, criticalAccountContainment: true}
				held := 0
				if predecessor {
					held = 1
					prior := &criticalPersistencePending{keys: keys[:1], background: true}
					owner.continuations[1] = &criticalContinuation{reservation: prior}
					output.Reset()
					if !w.containCriticalFailureLocally(1, errors.New("unknown")) ||
						!strings.Contains(output.String(), "admission="+state+" reconciliation_required=true accounts_released=0 accounts_reserved=1") {
						t.Fatal(output.String())
					}
				}
				output.Reset()
				if !w.containCriticalFailureLocally(2, store.RejectUnsentWrite("unsent")) {
					t.Fatal("not isolated")
				}
				want := fmt.Sprintf("admission=%s reconciliation_required=false accounts_released=%d accounts_reserved=%d", state, size-held, held)
				if !strings.Contains(output.String(), want) || strings.Count(output.String(), "completion 2") != 1 ||
					len(w.criticalQuarantine) != held || q.quarantined != held || q.stopping != stopping {
					t.Fatalf("want %s, got %s", want, output.String())
				}
				if predecessor {
					if q.accounts["first"] != 1 || q.failedAccounts["first"] != 1 {
						t.Fatal("predecessor lost ownership")
					}
					output.Reset()
					if !w.releaseVerifiedQuarantine(1, "aborted") || w.releaseVerifiedQuarantine(1, "aborted") ||
						strings.Count(output.String(), "accounts_released=1 accounts_reserved=0") != 1 {
						t.Fatal(output.String())
					}
				}
				if len(q.accounts) != 0 || len(q.failedAccounts) != 0 || len(q.pending) != 0 {
					t.Fatal("remaining reservations")
				}
			}
		}
	}
}

func TestPersistenceGuardDiagnostics(t *testing.T) {
	a := newShutdownAccount("GuardOwner")
	a.Chars[0].UID = "guard-character"
	p := &Player{Account: a, Char: &a.Chars[0]}
	q := &criticalPersistence{characters: map[string]uint64{p.Char.UID: 1}, pending: map[uint64]*criticalPersistencePending{1: {background: true}}}
	w := &World{criticalWrites: &criticalPersistenceOwner{queue: q}}
	if w.criticalTradeConflict(p) != noConflict || w.criticalAccountStateConflict(a) != characterConflict {
		t.Fatal("background writes must fence saves without fencing input")
	}
	q.pending[1].quarantined = true
	if w.criticalGuildMutationConflict(p) != characterConflict || !w.criticalTradeReserved(p) {
		t.Fatal("missing character fence through trade and guild guards")
	}
	q.failedAccounts = map[string]uint64{accountSessionKey(a.Name): 1}
	if w.criticalGuildMutationConflict(p) != accountConflict || w.criticalPlayerConflict(p) != accountConflict {
		t.Fatal("account conflict must take precedence")
	}
	q.failedGuilds = 1
	if w.criticalGuildMutationConflict(p) != guildConflict || w.criticalGuildKingdomConflict(p) != guildConflict {
		t.Fatal("guild owner must take precedence")
	}
}

func TestPersistenceDrainFailureDiagnostics(t *testing.T) {
	w, p, fallback, backend, queue, release := criticalAutosaveFixture(t, 0)
	w.criticalAccountContainment = true
	terminal := &criticalAutosaveTerminalStore{batchGameStore: fallback}
	w.store = terminal
	backend.failure = errors.New("unresolved final snapshot")
	runCriticalAutosaveSlice(w, p, w.now())
	awaitCriticalWrite(t, backend.entered)
	done := make(chan error, 1)
	w.runShutdown(done)
	if !queue.stopping {
		t.Fatal("queue still open")
	}
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	w.finishShutdownIfReady()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("missing unresolved error")
		}
	default:
		t.Fatal("shutdown did not complete")
	}
	if len(terminal.final) != 0 || terminal.flushes != 1 || !queue.stopping || !p.PersistencePoisoned ||
		strings.Count(output.String(), "admission=draining reconciliation_required=true") != 1 {
		t.Fatalf("saves=%d flushes=%d log=%s", len(terminal.final), terminal.flushes, output.String())
	}
}

func TestPersistenceMetricResourceLabels(t *testing.T) {
	before := control.ReadRuntime()
	labels := map[criticalConflict]string{
		accountConflict: "account", characterConflict: "character", guildConflict: "guild",
		instanceConflict: "instance", objectConflict: "object",
	}
	for resource := range labels {
		for range int(resource) {
			err := resource.busy()
			_ = fmt.Errorf("first context: %w", err)
			_ = fmt.Errorf("second context: %w", err)
		}
	}
	_, _, point, _ := control.IntervalDiagnostics(before, control.ReadRuntime())
	if len(point.BusyByResource) != len(labels) {
		t.Fatalf("unexpected label set: %v", point.BusyByResource)
	}
	for resource, label := range labels {
		if point.BusyByResource[label] != int64(resource) {
			t.Fatalf("unexpected counts: %v", point.BusyByResource)
		}
	}
}
