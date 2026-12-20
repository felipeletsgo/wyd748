package game

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
)

type shutdownStatusStore struct {
	*flushCraftStore
	statuses map[string]string
	lookups  chan string
}

func (s *shutdownStatusStore) TransactionStatusContext(_ context.Context, xid string) (string, error) {
	s.lookups <- xid
	return s.statuses[xid], nil
}

func TestQuarantineScanStopsAtActorAdmissionBarriers(t *testing.T) {
	for _, barrier := range []string{"shutdown", "handler panic", "persistence failure"} {
		t.Run(barrier, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w, finalStore := newShutdownWorld()
				st := &shutdownStatusStore{flushCraftStore: finalStore, lookups: make(chan string, 4)}
				w.store = st
				w.commands = make(chan command, 1)
				w.criticalQuarantineXID = map[uint64]string{91: "91", 92: "92", 93: "93"}
				blocked := command{apply: func() { t.Error("shutdown handled the blocked command") }}
				w.commands <- blocked
				w.checkQuarantinedCommits(w.now())
				defer w.cancelQuarantineScan()
				synctest.Wait()
				if len(st.lookups) != quarantineScanWorkers {
					t.Fatal("status workers did not reach the saturated delivery queue")
				}
				switch barrier {
				case "shutdown":
					addShutdownPlayer(w, 1, newShutdownAccount("healthy"))
					done := make(chan error, 1)
					w.handle(command{shutdown: done})
					if err := <-done; err != nil || finalStore.saves != 1 || finalStore.flushes != 1 {
						t.Fatalf("blocked scan delayed healthy final persistence: %v", err)
					}
				case "handler panic":
					w.failClosedAfterHandlerPanic()
				case "persistence failure":
					gate := make(chan struct{})
					close(gate)
					backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate, failure: errors.New("unknown completion")}
					queue := newCriticalTestQueue(t, backend, 1, 1)
					w.criticalWrites = newCriticalPersistenceOwner(queue)
					if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{{Name: "held"}}}, func(criticalPersistenceResult) error { return nil }); err != nil {
						t.Fatal(err)
					}
					w.applyCriticalCompletion(<-queue.results)
				}
				synctest.Wait()
				if !w.shuttingDown || w.quarantineCheckRunning || w.quarantineRemaining != 0 || len(w.criticalQuarantineXID) != 3 {
					t.Fatal("actor stopped consuming status results without cancelling its scan or preserving its records")
				}
				<-w.commands
				synctest.Wait()
				if len(st.lookups) != quarantineScanWorkers || len(w.commands) != 0 {
					t.Fatal("a cancelled worker started a new lookup or published a result")
				}
			})
		})
	}
}

func TestShutdownRetainsUnresolvedFencesAfterVerifiedRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, finalStore := newShutdownWorld()
		st := &shutdownStatusStore{
			flushCraftStore: finalStore,
			statuses:        map[string]string{"verified": "committed", "uncertain": "in progress"},
			lookups:         make(chan string, 4),
		}
		w.store = st
		w.criticalAccountContainment = true
		backend := &criticalTestStore{entered: make(chan criticalWrite, 2)}
		queue := newCriticalTestQueue(t, backend, 1, 2)
		w.criticalWrites = newCriticalPersistenceOwner(queue)
		verified := newShutdownAccount("verified")
		uncertain := newShutdownAccount("uncertain")
		for _, account := range []*model.Account{verified, uncertain} {
			backend.failure = &store.UnresolvedCommitError{XID: account.Name, Cause: errors.New("missing commit receipt")}
			if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{account}}, func(criticalPersistenceResult) error { return nil }); err != nil {
				t.Fatal(err)
			}
			w.applyCriticalCompletion(<-queue.results)
		}
		if !w.criticalAccountReserved(verified.Name) || !w.criticalAccountReserved(uncertain.Name) {
			t.Fatal("failed writes did not reserve both accounts")
		}
		w.checkQuarantinedCommits(w.now())
		for range 2 {
			w.handle(<-w.commands)
		}
		if w.criticalAccountReserved(verified.Name) || !w.criticalAccountReserved(uncertain.Name) || len(queue.pending) != 1 {
			t.Fatal("status handling did not release only the verified account")
		}
		addShutdownPlayer(w, 1, newShutdownAccount("healthy"))
		done := make(chan error, 1)
		w.handle(command{shutdown: done})
		if err := <-done; !errors.Is(err, errCriticalPersistenceIndeterminate) || finalStore.saves != 1 || finalStore.flushes != 1 {
			t.Fatalf("shutdown lost its unresolved outcome or skipped the healthy account: %v", err)
		}
		if w.criticalAccountReserved(verified.Name) || !w.criticalAccountReserved(uncertain.Name) || len(queue.pending) != 1 {
			t.Fatal("the terminal save changed a previously resolved or unresolved fence")
		}
	})
}

type statusStore struct {
	*batchGameStore
	mu     sync.Mutex
	status string
	asked  []string
}

func TestCriticalReservationCleanupPanicKeepsAccountQuarantined(t *testing.T) {
	for _, outcome := range []string{"confirmed apply failure", "verified transaction"} {
		t.Run(outcome, func(t *testing.T) {
			w, p, backend, queue, release := criticalCelestialQueueFixture(t, 399)
			w.criticalAccountContainment = true
			if outcome == "verified transaction" {
				backend.failure = &store.UnresolvedCommitError{XID: "4242", Cause: errors.New("missing commit receipt")}
			}
			calls, remaining := 0, 2
			id, err := w.queueCriticalAccountWriteID(p, accountStateSnapshot(p.Account), criticalWrite{},
				"fixture operation", "", func() { panic("synthetic installation fault") }, nil, false,
				criticalAccountMutationHooks{releaseQuarantine: func(string) {
					calls++
					remaining--
					panic("synthetic cleanup fault")
				}})
			if err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, backend.entered)
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			if outcome == "verified transaction" {
				if w.criticalQuarantineXID[id] != "4242" || calls != 0 {
					t.Fatal("an unknown transaction attempted cleanup before verification")
				}
				w.onQuarantineStatus([]quarantineStatus{{id: id, status: "committed"}})
			}
			w.onQuarantineStatus([]quarantineStatus{{id: id, status: "committed"}})
			if w.releaseVerifiedQuarantine(id, "committed") {
				t.Fatal("repeated release discarded a fence after partial cleanup")
			}
			if calls != 1 || remaining != 1 || w.shuttingDown || !w.criticalAccountReserved(p.Account.Name) ||
				!p.PersistencePoisoned || !p.Session.IsClosed() || queue.quarantined != 1 || queue.pending[id] == nil ||
				w.quarantineLastStatus[id] != "committed" || w.criticalQuarantineXID[id] != "" {
				t.Fatal("partial cleanup lost its fence, attempted replay, or blocked healthy admission")
			}
			status := w.persistenceRecoverySnapshot()
			if len(status.Quarantined) != 1 || status.Quarantined[0].Checkable || status.Quarantined[0].LastStatus != "committed" {
				t.Fatal("the staff view did not preserve the known outcome without offering another lookup")
			}
			backend.failure = nil
			peer, _ := networkedTestPlayer(2, "HealthyPeer", p.X+1, p.Y)
			w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
			claimCriticalTestPlayers(t, w, peer)
			proposed := accountStateSnapshot(peer.Account)
			proposed.Chars[0].Gold = 71
			if err := w.queueCriticalAccountMutation(peer, proposed, "healthy progression", "", func() {
				peer.Char.Gold = proposed.Chars[0].Gold
			}, nil); err != nil {
				t.Fatal(err)
			}
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 1 || write.accounts[0].Name != peer.Account.Name || write.accounts[0].Chars[0].Gold != 71 {
				t.Fatal("healthy operation did not reach its write independently")
			}
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			if peer.Char.Gold != 71 || w.criticalAccountReserved(peer.Account.Name) || !w.criticalAccountReserved(p.Account.Name) {
				t.Fatal("healthy settlement did not preserve the failed account's quarantine")
			}
		})
	}
}

func (s *statusStore) TransactionStatus(xid string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, xid)
	return s.status, nil
}

// W4: an account-only quarantine keeps its fences while the exact transaction
// is unresolved and releases them once PostgreSQL reports a final status.
func TestVerifiedQuarantineReleaseNeedsFinalTransactionStatus(t *testing.T) {
	for _, final := range []string{"committed", "aborted"} {
		t.Run(final, func(t *testing.T) {
			w, p, fallback, backend, queue, release := criticalAutosaveFixture(t, 0)
			release()
			w.criticalAccountContainment = true
			statuses := &statusStore{batchGameStore: fallback, status: "in progress"}
			w.store, w.commands = statuses, make(chan command, 4)
			backend.failure = &store.UnresolvedCommitError{XID: "4242", Cause: errors.New("commit acknowledgement lost")}
			runCriticalAutosaveSlice(w, p, w.now())
			awaitCriticalWrite(t, backend.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			key := accountSessionKey(p.Account.Name)
			if queue.quarantined != 1 || queue.failedAccounts[key] == 0 || w.criticalQuarantineXID == nil || !p.Session.IsClosed() {
				t.Fatalf("unresolved commit was not quarantined with its transaction: quarantined=%d xid=%v", queue.quarantined, w.criticalQuarantineXID)
			}
			check := func(status string) {
				t.Helper()
				statuses.mu.Lock()
				statuses.status = status
				statuses.mu.Unlock()
				w.quarantineCheckAt = time.Time{}
				w.checkQuarantinedCommits(w.now())
				select {
				case cmd := <-w.commands:
					w.handle(cmd)
				case <-time.After(2 * time.Second):
					t.Fatal("quarantine status was not delivered")
				}
			}
			check("in progress")
			if queue.quarantined != 1 || queue.failedAccounts[key] == 0 {
				t.Fatal("an in-progress transaction released the quarantine")
			}
			check(final)
			if queue.quarantined != 0 || queue.failedAccounts[key] != 0 || len(queue.pending) != 0 || len(w.criticalQuarantineXID) != 0 {
				t.Fatalf("final status %q did not release the account fences", final)
			}
			w.onDisconnect(p.Session)
			if w.criticalAccountReserved(p.Account.Name) || !w.claimAccountSession(gameNet.NewTestSession(77, 8), p.Account.Name) {
				t.Fatal("the account could not sign in again after verified release")
			}
			if fallback.saves != 0 || fallback.batchSaves != 0 {
				t.Fatal("discarded RAM was saved after the release")
			}
		})
	}
}
