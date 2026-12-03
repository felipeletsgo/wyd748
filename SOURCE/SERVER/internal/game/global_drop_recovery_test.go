package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestGlobalDropRecoversFinalReservationWithoutReleasingKill(t *testing.T) {
	for _, final := range []string{"committed", "aborted"} {
		t.Run(final, func(t *testing.T) {
			w, p, mob, _ := killRewardTestWorld(t, nil)
			claimCriticalTestPlayers(t, w, p)
			mob.Def.Carry = nil
			c := eventCommand(w, "recovery-start-0001")
			c.MaxDrops = 1
			if r := executeEvent(w, c, true); r.Code != "ok" {
				t.Fatal(r.Code)
			}
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate,
				failure: &store.UnresolvedCommitError{XID: "4242", Cause: errors.New("lost acknowledgement")}}
			q := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			statuses := &statusStore{status: "in progress"}
			w.store, w.commands = statuses, make(chan command, 2)
			w.criticalWrites, w.criticalAccountContainment = newCriticalPersistenceOwner(q), true
			w.killMobState(p, mob, 100, 100)
			proposal := awaitCriticalWrite(t, backend.entered)
			pending := w.globalDropSnapshot()
			if proposal.accounts[0].Chars[0].Inv[0].Index != 500 || p.Char.Inv[0].Index != 0 || pending.Reserved != 1 || pending.Unresolved != 0 {
				t.Fatal("the last slot was not reserved for an unpublished inventory grant")
			}
			release()
			result := awaitCriticalResult(t, q)
			w.applyCriticalCompletion(result)
			if w.criticalQuarantineXID[result.id] != "4242" {
				t.Fatal("shared kill excluded its global drop reservation from the exact outcome check")
			}
			checkOutcome := func(status string) {
				t.Helper()
				statuses.mu.Lock()
				statuses.status = status
				statuses.mu.Unlock()
				applyGlobalDropTransactionStatus(t, w)
			}
			checkOutcome("in progress")
			healthy, _ := networkedTestPlayer(2, "Healthy", mob.X, mob.Y)
			pending = w.globalDropSnapshot()
			if pending.Reserved != 1 || pending.Unresolved != 1 || len(w.planGlobalDrop(healthy, mob)) != 0 {
				t.Fatal("unknown outcome opened the reserved slot")
			}
			checkOutcome(final)
			w.onQuarantineStatus([]quarantineStatus{{id: result.id, status: final}})
			if !w.criticalAccountReserved(p.Account.Name) || !mob.Dead || w.mobsByID[mob.ID] != mob ||
				p.Char.Inv[0].Index != 0 || w.globalDrop.reserved != 0 || w.shuttingDown {
				t.Fatal("drop settlement changed shared ownership or replayed the original delivery")
			}
			s := w.globalDropSnapshot()
			if s.Reserved != 0 || s.Unresolved != 0 {
				t.Fatalf("settled grant still appears reserved: %+v", s)
			}
			if final == "committed" {
				if s.Dropped != 1 || s.Active || s.EndedBy != "quantity" {
					t.Fatalf("committed grant did not close the event once: %+v", s)
				}
			} else if s.Dropped != 0 || !s.Active || len(w.planGlobalDrop(healthy, mob)) != 1 {
				t.Fatalf("aborted grant did not reopen the final slot: %+v", s)
			}
		})
	}
}

func applyGlobalDropTransactionStatus(t *testing.T, w *World) {
	t.Helper()
	w.quarantineCheckAt = time.Time{}
	w.checkQuarantinedCommits(w.now())
	select {
	case cmd := <-w.commands:
		w.handle(cmd)
	case <-time.After(5 * time.Second):
		t.Fatal("missing exact outcome response")
	}
}

func TestGlobalDropCountsConfirmedGrantOnActorApplyFailure(t *testing.T) {
	w, p, mob, _ := killRewardTestWorld(t, nil)
	claimCriticalTestPlayers(t, w, p)
	mob.Def.Carry = nil
	c := eventCommand(w, "apply-failure-start-01")
	c.MaxDrops = 1
	if r := executeEvent(w, c, true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
	q := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites, w.criticalAccountContainment = newCriticalPersistenceOwner(q), true
	w.killMobState(p, mob, 100, 100)
	proposal := awaitCriticalWrite(t, backend.entered)
	if proposal.accounts[0].Chars[0].Inv[0].Index != 500 {
		t.Fatal("missing inventory grant in write proposal")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	mob.Dead = false // Cause the actor's retained kill identity check to fail.
	w.applyCriticalCompletion(result)
	if s := w.globalDropSnapshot(); s.Active || s.Dropped != 1 || s.Reserved != 0 || s.Unresolved != 0 || s.EndedBy != "quantity" {
		t.Fatalf("actor apply failure lost the confirmed grant: %+v", s)
	}
	if !w.criticalAccountReserved(p.Account.Name) || p.Char.Inv[0].Index != 0 || len(w.groundItems) != 0 {
		t.Fatal("reservation settlement replayed the failed apply or released containment")
	}
}

func TestGlobalDropRecoversCommittedInventoryPostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	w, p, mob, _ := killRewardTestWorld(t, nil)
	p.Account.Name, p.Char.UID = "pgdrop", ""
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	claimCriticalTestPlayers(t, w, p)
	mob.Def.Carry = nil
	c := eventCommand(w, "pg-recovery-start-01")
	c.MaxDrops = 1
	if r := executeEvent(w, c, true); r.Code != "ok" {
		t.Fatal(r.Code)
	}
	// Capture the exact XID inside the account transaction in the test schema.
	_, err := conn.Exec(ctx, `
		CREATE TABLE drop_write_xid (xid text NOT NULL);
		CREATE FUNCTION capture_drop_write_xid() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			INSERT INTO drop_write_xid VALUES (pg_current_xact_id()::text);
			RETURN NULL;
		END; $$;
		CREATE TRIGGER capture_drop_write_xid AFTER UPDATE ON accounts
			FOR EACH ROW EXECUTE FUNCTION capture_drop_write_xid();`)
	if err != nil {
		t.Fatal(err)
	}
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	q := newCriticalTestQueue(t, backend, 1, 2)
	t.Cleanup(release)
	w.store, w.commands = pg, make(chan command, 2)
	w.criticalWrites, w.criticalAccountContainment = newCriticalPersistenceOwner(q), true
	w.killMobState(p, mob, 100, 100)
	proposal := awaitCriticalWrite(t, backend.entered)
	if err := pg.SaveCriticalAccounts(proposal.accounts...); err != nil {
		t.Fatal(err)
	}
	var xid string
	if err := conn.QueryRow(ctx, `SELECT xid FROM drop_write_xid`).Scan(&xid); err != nil || xid == "" {
		t.Fatalf("failed to capture committed account transaction: %v", err)
	}
	// Simulate loss of the acknowledgement after the real database commit.
	backend.failure = &store.UnresolvedCommitError{XID: xid, Cause: errors.New("lost acknowledgement")}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if s := w.globalDropSnapshot(); !s.Active || s.Dropped != 0 || s.Reserved != 1 || s.Unresolved != 1 {
		t.Fatalf("game did not hold the slot for exact verification: %+v", s)
	}
	operations := w.persistenceRecoverySnapshot().Quarantined
	if len(operations) != 1 || !operations[0].Shared || !operations[0].Checkable {
		t.Fatalf("shared kill is not checkable while reserved: %+v", operations)
	}
	applyGlobalDropTransactionStatus(t, w)
	if s := w.globalDropSnapshot(); s.Active || s.Dropped != 1 || s.Reserved != 0 || s.Unresolved != 0 || s.EndedBy != "quantity" {
		t.Fatalf("database outcome did not settle the final slot: %+v", s)
	}
	operations = w.persistenceRecoverySnapshot().Quarantined
	if len(operations) != 1 || !operations[0].Shared || operations[0].Checkable || operations[0].LastStatus != "committed" ||
		!w.criticalAccountReserved(p.Account.Name) || !mob.Dead || w.mobsByID[mob.ID] != mob || p.Char.Inv[0].Index != 0 {
		t.Fatalf("verified grant replayed actor state or changed shared containment: %+v", operations)
	}
	loaded, err := pg.LoadAccount(p.Account.Name)
	if err != nil || loaded == nil || loaded.Chars[0].Inv[0].Index != 500 {
		t.Fatalf("confirmed inventory grant missing in PostgreSQL: %v", err)
	}
}

func TestGlobalDropUnknownKillReleasesOnlyUndeliveredGround(t *testing.T) {
	for _, ground := range []bool{false, true} {
		t.Run(map[bool]string{false: "inventory", true: "ground"}[ground], func(t *testing.T) {
			w, p, mob, _ := killRewardTestWorld(t, nil)
			claimCriticalTestPlayers(t, w, p)
			mob.Def.Carry = nil
			if ground {
				for slot := range model.PlayerCarrySlots {
					p.Char.Inv[slot] = model.Item{Index: 500}
				}
			}
			c := eventCommand(w, "unknown-start-0001")
			c.MaxDrops = 1
			executeEvent(w, c, true)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), failure: errors.New("unknown write without transaction ID")}
			q := newCriticalTestQueue(t, backend, 1, 2)
			w.criticalWrites, w.criticalAccountContainment = newCriticalPersistenceOwner(q), true
			w.killMobState(p, mob, 100, 100)
			awaitCriticalWrite(t, backend.entered)
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			healthy, _ := networkedTestPlayer(2, "Healthy", mob.X, mob.Y)
			wantReserved := 1
			if ground {
				wantReserved = 0
			}
			if s := w.globalDropSnapshot(); s.Dropped != 0 || s.Reserved != wantReserved || s.Unresolved != wantReserved || !s.Active || len(w.groundItems) != 0 ||
				w.shuttingDown || (len(w.planGlobalDrop(healthy, mob)) == 1) != ground {
				t.Fatalf("unknown outcome changed the wrong reservation: %+v", s)
			}
		})
	}
}
