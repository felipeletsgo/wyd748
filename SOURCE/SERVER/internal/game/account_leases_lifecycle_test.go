package game

import (
	"context"
	"errors"
	"expvar"
	"log"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/store"
)

type accountLeaseLifecycleStore struct {
	store.Store
	process           string
	registerErr       error
	claimOwner        string
	claimErr          error
	reconcileErr      error
	releaseErr        error
	processReleaseErr error
	cancelTicketErr   error
	ticketSlot        int
	ticketErr         error
	heartbeatResults  chan error
	heartbeatCalls    chan error
	processReleases   chan string
	accountReleases   chan leaseCall
	reconciled        chan []string
	cancelledTickets  chan []byte
}

func newAccountLeaseLifecycleStore() *accountLeaseLifecycleStore {
	return &accountLeaseLifecycleStore{
		process:          "process-1",
		processReleases:  make(chan string, 1),
		accountReleases:  make(chan leaseCall, 1),
		cancelledTickets: make(chan []byte, 1),
	}
}

func (s *accountLeaseLifecycleStore) RegisterGameProcess() (string, error) {
	return s.process, s.registerErr
}

func (s *accountLeaseLifecycleStore) HeartbeatGameProcess(ctx context.Context, _ string) error {
	if s.heartbeatResults == nil {
		return nil
	}
	select {
	case err := <-s.heartbeatResults:
		s.heartbeatCalls <- err
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *accountLeaseLifecycleStore) ClaimAccountLease(string, string, byte, int64, store.LeaseOrigin) (string, error) {
	return s.claimOwner, s.claimErr
}

func (s *accountLeaseLifecycleStore) ReleaseAccountLease(account, _ string, session int64) error {
	s.accountReleases <- leaseCall{account: account, session: session}
	return s.releaseErr
}

func (s *accountLeaseLifecycleStore) ReconcileAccountLeases(_ string, held []string) error {
	if s.reconciled != nil {
		s.reconciled <- append([]string(nil), held...)
	}
	return s.reconcileErr
}

func (s *accountLeaseLifecycleStore) ReleaseProcessLeases(process string) error {
	s.processReleases <- process
	return s.processReleaseErr
}

func (s *accountLeaseLifecycleStore) ReserveChannelTicket(context.Context, store.ChannelTicketReservation, time.Duration) error {
	return nil
}

func (s *accountLeaseLifecycleStore) ActivateChannelTicket(context.Context, store.ChannelTicketReservation, time.Duration) error {
	return nil
}

func (s *accountLeaseLifecycleStore) ChannelTicketValid([]byte, string, byte) (bool, error) {
	return true, nil
}

func (s *accountLeaseLifecycleStore) ClaimAccountLeaseWithTicket(string, string, byte, int64, []byte, store.LeaseOrigin) (int, error) {
	return s.ticketSlot, s.ticketErr
}

func (s *accountLeaseLifecycleStore) CancelChannelTicket(ticket []byte) error {
	s.cancelledTickets <- append([]byte(nil), ticket...)
	return s.cancelTicketErr
}

type accountLeaseLogBuffer struct {
	mu  sync.Mutex
	log strings.Builder
}

func (b *accountLeaseLogBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.log.Write(data)
}

func (b *accountLeaseLogBuffer) contains(value string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Contains(b.log.String(), value)
}

func TestNewAccountLeasesHandlesOptionalAndFailedBackends(t *testing.T) {
	if got, err := NewAccountLeases(nil); got != nil || err != nil {
		t.Fatalf("nil backend: leases=%v err=%v", got, err)
	}
	if got, err := NewAccountLeases(&accountLeaseUnsupportedStore{}); got != nil || err != nil {
		t.Fatalf("backend without leases: leases=%v err=%v", got, err)
	}

	registerErr := errors.New("registration unavailable")
	backend := newAccountLeaseLifecycleStore()
	backend.registerErr = registerErr
	if got, err := NewAccountLeases(backend); got != nil || !errors.Is(err, registerErr) {
		t.Fatalf("registration failure: leases=%v err=%v", got, err)
	}

	backend.registerErr = nil
	leases, err := NewAccountLeases(backend)
	if err != nil || leases == nil || leases.Process() != backend.process || leases.tickets != backend {
		t.Fatalf("registered leases=%v err=%v", leases, err)
	}
	if (*AccountLeases)(nil).Process() != "" {
		t.Fatal("nil lease client returned a process name")
	}
}

type accountLeaseUnsupportedStore struct{ store.Store }

func TestAccountLeasesLifecycleOptionsAndShutdown(t *testing.T) {
	if WithAccountLeases(nil) == nil {
		t.Fatal("lease option is nil")
	}
	leases := &AccountLeases{process: "process-1", store: newFakeLeaseStore()}
	w := inlineWorld(&World{})
	WithAccountLeases(leases)(w)
	if w.leases != leases {
		t.Fatal("world option did not install its lease client")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	leases.Run(ctx)
	(*AccountLeases)(nil).Run(ctx)
	leases.Close()
	(*AccountLeases)(nil).Close()
}

func TestAccountLeasesRunCountsFailuresAndStopsWhenRevoked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backend := newAccountLeaseLifecycleStore()
		backend.heartbeatResults = make(chan error, 3)
		heartbeatFailure := errors.New("heartbeat unavailable")
		backend.heartbeatResults <- heartbeatFailure
		backend.heartbeatResults <- nil
		backend.heartbeatResults <- store.ErrGameProcessFenced
		backend.heartbeatCalls = make(chan error, 3)
		leases := &AccountLeases{store: backend, process: backend.process}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- leases.Run(ctx) }()

		awaitHeartbeat := func(wantErr error) {
			t.Helper()
			select {
			case got := <-backend.heartbeatCalls:
				if !errors.Is(got, wantErr) {
					t.Fatalf("heartbeat error=%v want %v", got, wantErr)
				}
				synctest.Wait()
			case <-time.After(accountLeaseHeartbeat + 2*time.Second):
				t.Fatal("account lease heartbeat was not sent on schedule")
			}
		}
		awaitHeartbeat(heartbeatFailure)
		if got := leases.heartbeatFailures.Load(); got != 1 {
			t.Fatalf("consecutive heartbeat failures=%d want 1", got)
		}
		awaitHeartbeat(nil)
		if got := leases.heartbeatFailures.Load(); got != 0 {
			t.Fatalf("successful heartbeat did not reset failure count: %d", got)
		}

		awaitHeartbeat(store.ErrGameProcessFenced)
		select {
		case err := <-done:
			if !errors.Is(err, store.ErrGameProcessFenced) {
				t.Fatalf("heartbeat exit: %v", err)
			}
		default:
			t.Fatal("lease heartbeat loop continued after revocation")
		}
	})
}

func TestAccountLeasesRunCancelsAnInFlightHeartbeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backend := newAccountLeaseLifecycleStore()
		backend.heartbeatResults = make(chan error)
		leases := &AccountLeases{store: backend, process: backend.process}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- leases.Run(ctx) }()
		time.Sleep(accountLeaseHeartbeat + time.Second)
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("cancelled heartbeat: %v", err)
			}
		default:
			t.Fatal("cancellation did not stop the in-flight heartbeat")
		}
	})
}

func TestAccountLeaseLifecycleTranslatesClaimAndTicketOutcomes(t *testing.T) {
	backend := newAccountLeaseLifecycleStore()
	leases, err := NewAccountLeases(backend)
	if err != nil {
		t.Fatal(err)
	}

	if err := leases.claim("account", 1, 10, store.LeaseOrigin{}); err != nil {
		t.Fatalf("successful claim: %v", err)
	}
	backend.claimOwner = "other-process"
	if err := leases.claim("account", 1, 10, store.LeaseOrigin{}); !errors.Is(err, errAccountLeaseHeld) {
		t.Fatalf("held claim: %v", err)
	}
	backend.claimOwner = ""
	backend.claimErr = store.ErrChannelTransferPending
	if err := leases.claim("account", 2, 11, store.LeaseOrigin{}); !errors.Is(err, errAccountTransferPending) {
		t.Fatalf("pending transfer claim: %v", err)
	}
	backend.claimErr = errors.New("database unavailable")
	if err := leases.claim("account", 1, 12, store.LeaseOrigin{}); err == nil || err.Error() != "database unavailable" {
		t.Fatalf("backend claim failure: %v", err)
	}

	backend.ticketSlot = 3
	if slot, err := leases.claimWithTicket("account", 2, 13, []byte("valid"), store.LeaseOrigin{}); err != nil || slot != 3 {
		t.Fatalf("ticket claim slot=%d err=%v", slot, err)
	}
	backend.ticketErr = store.ErrChannelTicketInvalid
	if slot, err := leases.claimWithTicket("account", 2, 14, []byte("invalid"), store.LeaseOrigin{}); slot != 0 || !errors.Is(err, errChannelTicketInvalid) {
		t.Fatalf("invalid ticket slot=%d err=%v", slot, err)
	}
	backend.ticketErr = errors.New("database unavailable")
	if _, err := leases.claimWithTicket("account", 2, 15, []byte("retry"), store.LeaseOrigin{}); err == nil || err.Error() != "database unavailable" {
		t.Fatalf("ticket backend failure: %v", err)
	}
}

func TestAccountLeaseLifecycleReleasesAndCancelsAsynchronously(t *testing.T) {
	backend := newAccountLeaseLifecycleStore()
	leases, err := NewAccountLeases(backend)
	if err != nil {
		t.Fatal(err)
	}

	leases.release("account", 21)
	select {
	case got := <-backend.accountReleases:
		if got != (leaseCall{account: "account", session: 21}) {
			t.Fatalf("account release=%+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("account lease release did not reach the store")
	}

	ticket := []byte("undelivered")
	leases.cancelTicket(ticket)
	select {
	case got := <-backend.cancelledTickets:
		if string(got) != string(ticket) {
			t.Fatalf("cancelled ticket=%q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ticket cancellation did not reach the store")
	}
	(*AccountLeases)(nil).release("account", 22)
	(*AccountLeases)(nil).cancelTicket(ticket)

	leases.Close()
	select {
	case got := <-backend.processReleases:
		if got != backend.process {
			t.Fatalf("released process=%q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("process leases were not released on shutdown")
	}
}

func TestAccountLeaseLifecycleReportsDeferredPersistenceFailures(t *testing.T) {
	oldWriter := log.Writer()
	logs := &accountLeaseLogBuffer{}
	log.SetOutput(logs)
	defer log.SetOutput(oldWriter)

	backend := newAccountLeaseLifecycleStore()
	backend.releaseErr = errors.New("account release unavailable")
	backend.cancelTicketErr = errors.New("ticket cancellation unavailable")
	backend.processReleaseErr = errors.New("process release unavailable")
	leases, err := NewAccountLeases(backend)
	if err != nil {
		t.Fatal(err)
	}

	releaseFailures := accountLeaseMetricValue("release_failed")
	leases.release("account", 31)
	select {
	case got := <-backend.accountReleases:
		if got != (leaseCall{account: "account", session: 31}) {
			t.Fatalf("account release=%+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("failed account release did not reach the store")
	}
	waitFor(t, func() bool {
		return accountLeaseMetricValue("release_failed") > releaseFailures &&
			logs.contains("release account=\"account\" failed")
	})

	leases.cancelTicket([]byte("expired"))
	select {
	case got := <-backend.cancelledTickets:
		if string(got) != "expired" {
			t.Fatalf("cancelled ticket=%q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("failed ticket cancellation did not reach the store")
	}
	waitFor(t, func() bool { return logs.contains("cancel channel ticket failed") })

	leases.Close()
	select {
	case got := <-backend.processReleases:
		if got != backend.process {
			t.Fatalf("released process=%q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("failed process release did not reach the store")
	}
	waitFor(t, func() bool { return logs.contains("release at shutdown failed") })
}

func TestReleaseAccountLeaseIgnoresMissingLeaseOrSession(t *testing.T) {
	(inlineWorld(&World{})).releaseAccountLease(nil, "account")

	backend := newAccountLeaseLifecycleStore()
	leases, err := NewAccountLeases(backend)
	if err != nil {
		t.Fatal(err)
	}
	(inlineWorld(&World{leases: leases})).releaseAccountLease(nil, "account")
	select {
	case got := <-backend.accountReleases:
		t.Fatalf("released a lease without a session: %+v", got)
	default:
	}
}

func TestReconcileAccountLeasesHonorsCadenceAndPrimaryWorld(t *testing.T) {
	now := time.Unix(2_000_000_000, 0)
	(inlineWorld(&World{})).reconcileAccountLeases(now)

	backend := newAccountLeaseLifecycleStore()
	backend.reconciled = make(chan []string, 1)
	backend.reconcileErr = errors.New("lease reconcile unavailable")
	leases, err := NewAccountLeases(backend)
	if err != nil {
		t.Fatal(err)
	}
	primary := inlineWorld(&World{
		leases:          leases,
		accountSessions: map[string]*net.Session{"held-account": nil},
	})
	secondary := inlineWorld(&World{leases: leases})
	cluster := &ChannelCluster{worlds: []*World{primary, secondary}}
	primary.cluster, secondary.cluster = cluster, cluster

	secondary.reconcileAccountLeases(now)
	primary.leaseReconcileAt = now.Add(time.Second)
	primary.reconcileAccountLeases(now)
	select {
	case held := <-backend.reconciled:
		t.Fatalf("reconcile ran before the primary cadence: held=%v", held)
	default:
	}

	primary.leaseReconcileAt = time.Time{}
	reconcileFailures := accountLeaseMetricValue("reconcile_failed")
	primary.reconcileAccountLeases(now)
	select {
	case held := <-backend.reconciled:
		if len(held) != 1 || held[0] != "held-account" {
			t.Fatalf("reconciled held leases=%v", held)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("primary world did not reconcile account leases")
	}
	waitFor(t, func() bool {
		return accountLeaseMetricValue("reconcile_failed") > reconcileFailures
	})
}

func accountLeaseMetricValue(key string) int64 {
	value := metricAccountLeases.Get(key)
	if value == nil {
		return 0
	}
	counter, ok := value.(*expvar.Int)
	if !ok {
		return 0
	}
	return counter.Value()
}
