package game

import (
	"errors"
	"testing"

	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
)

// An account is isolated when the result of its write is unknown. After the
// result is known, its disconnect must leave the room and release the account.
func TestIsolatedInstanceMemberDisconnects(t *testing.T) {
	for _, keyed := range []bool{true, false} {
		name := "whole snapshot"
		if keyed {
			name = "room row"
		}
		t.Run(name, func(t *testing.T) {
			w, leader, member, _, _ := instanceTestWorld()
			cfg := *instanceTestRule().Instance
			inst := &ItemInstance{Config: cfg, RuntimeID: cfg.ID, LeaderID: leader.ID,
				MemberIDs: []uint16{leader.ID, member.ID}, MobIDs: map[uint16]struct{}{}}
			w.itemInstances[inst.RuntimeID] = inst
			claimCriticalTestPlayers(t, w, leader, member)
			for _, p := range []*Player{leader, member} {
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
			}
			w.rebuildPlayerInstanceIndex()
			w.criticalAccountContainment = true
			gate := make(chan struct{})
			close(gate)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			atomic := &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}
			var st store.Store = atomic
			if keyed {
				st = &criticalInstanceRowsTestStore{atomic}
			}
			q := newCriticalTestQueue(t, st, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(q)

			backend.failure = &store.UnresolvedCommitError{XID: "4242", Cause: errors.New("commit acknowledgement lost")}
			id, err := w.queueCriticalAccountWriteID(member, accountStateSnapshot(member.Account), criticalWrite{}, "test", "", func() {}, func() {}, false, criticalAccountMutationHooks{})
			if err != nil {
				t.Fatal(err)
			}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if !member.PersistencePoisoned || !member.Session.IsClosed() {
				t.Fatal("the unknown result did not isolate the account")
			}
			w.onDisconnect(member.Session) // the account is still reserved
			backend.failure = nil
			w.onQuarantineStatus([]quarantineStatus{{id: id, status: "committed"}})
			w.resumeCriticalDisconnects(1)
			w.queueInstanceState()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)

			if len(w.criticalQuarantine) != 0 || w.criticalInstanceAdmissionErr != nil || w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.shuttingDown {
				t.Fatalf("the room stays reserved: quarantine=%d admission=%v", len(w.criticalQuarantine), w.criticalInstanceAdmissionErr)
			}
			if itemInstanceHasMember(inst, member.ID) || !itemInstanceHasMember(inst, leader.ID) || w.players[member.Session] != nil {
				t.Fatalf("the isolated member is still connected: members=%v", inst.MemberIDs)
			}
			if !w.claimAccountSession(gameNet.NewTestSession(77, 8), member.Account.Name) {
				t.Fatal("the account cannot sign in again")
			}
		})
	}
}
