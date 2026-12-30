package game

import (
	"errors"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// roomKillStore holds each room write until the test releases it.
type roomKillStore struct {
	*criticalInstanceRowsTestStore
	rooms chan struct{}
}

func (s *roomKillStore) SaveCriticalAccounts(...*model.Account) error { return nil }

func (s *roomKillStore) SavePlayerState(*model.GuildRegistry, *model.Account, string, *model.CharState) error {
	return nil
}

func (s *roomKillStore) SaveCriticalInstanceRows(*model.InstanceStateSnapshot, []store.InstanceParticipant, ...*model.Account) error {
	<-s.rooms
	return nil
}

// A kill does not reserve its shared room. Another player can therefore leave
// or enter while the kill commits. The death must not change the room under
// that write.
func TestRoomKillWaitsForRoomWrite(t *testing.T) {
	for _, action := range []string{"departure", "entry"} {
		t.Run(action, func(t *testing.T) {
			w, leader, member, _, clock := instanceTestWorld()
			leader.Party, member.Party = nil, nil // a party member shares the write of the kill
			clock.current = time.Date(2026, 10, 16, 12, 1, 0, 0, time.UTC)
			rule := scheduledNightmareTestRule("arcane", 0)
			rule.PartyMode = "solo"
			w.volatiles.Items[100] = rule
			member.Char.Inv[0] = model.Item{Index: 100, UID: "room-ticket"}
			inst := &ItemInstance{Config: *rule.Instance, RuntimeID: rule.Instance.ID, LeaderID: leader.ID, State: "combat",
				MemberIDs: []uint16{leader.ID}, ScheduleEnd: clock.Now().Add(time.Minute), HardDeadline: clock.Now().Add(time.Hour)}
			if action == "departure" {
				inst.MemberIDs = append(inst.MemberIDs, member.ID)
			}
			inst.CombatDeadline = inst.HardDeadline
			w.itemInstances[inst.RuntimeID] = inst
			w.rebuildPlayerInstanceIndex()
			for _, p := range []*Player{leader, member} {
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
			}
			if ok, _ := w.spawnItemInstanceStage(inst, 0, clock.Now(), false, true); !ok || len(inst.MobIDs) == 0 {
				t.Fatal("the room has no monster")
			}
			q, backend := roomWriteFixture(t, w, leader, member)

			alive := len(inst.MobIDs)
			var victim *Mob
			for id := range inst.MobIDs {
				victim = w.mobsByID[id]
				break
			}
			victim.HP = 0
			w.killMobState(leader, victim, 100, 100)
			if !victim.pendingDefeat {
				t.Fatal("the kill did not wait for its write")
			}
			awaitReadyCriticalResults(t, q, 1) // the kill committed, but World did not see it yet
			held := <-q.results
			if action == "departure" {
				w.onDisconnect(member.Session)
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				settleWrites(w) // the final save; the room row follows
			} else if err := w.queueCriticalInstanceTicket(member, 0, rule, ""); err != nil {
				t.Fatal(err)
			}
			if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
				t.Fatal("the room has no pending write")
			}
			q.results <- held
			w.processCriticalCompletions(1)
			if _, waits := inst.MobIDs[victim.ID]; !waits {
				t.Fatal("the death changed a room with a pending write")
			}
			backend.rooms <- struct{}{}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)

			if len(w.criticalQuarantine) != 0 || leader.PersistencePoisoned || member.PersistencePoisoned {
				t.Fatalf("the death isolated an account: quarantine=%d", len(w.criticalQuarantine))
			}
			if !slices.Contains(inst.MemberIDs, leader.ID) || slices.Contains(inst.MemberIDs, member.ID) != (action == "entry") {
				t.Fatalf("members=%v", inst.MemberIDs)
			}
			if _, stale := inst.MobIDs[victim.ID]; stale || len(inst.MobIDs) != alive || inst.Remaining != alive {
				t.Fatalf("the death was lost or counted twice: mobs=%v remaining=%d", inst.MobIDs, inst.Remaining)
			}
			for id := range inst.MobIDs {
				if m := w.mobsByID[id]; m == nil || m.Dead {
					t.Fatalf("monster %d is not alive", id)
				}
			}
		})
	}
}

func roomWriteFixture(t *testing.T, w *World, players ...*Player) (*criticalPersistence, *roomKillStore) {
	t.Helper()
	claimCriticalTestPlayers(t, w, players...)
	settleWrites(w)
	backend := &roomKillStore{&criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{
		&criticalTestStore{entered: make(chan criticalWrite, 8)}}}}, make(chan struct{}, 8)}
	q := newCriticalTestQueue(t, backend, 2, 8)
	t.Cleanup(func() { close(backend.rooms) })
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return q, backend
}

// queueRoomRow starts a write that owns the room and changes nothing.
func queueRoomRow(t *testing.T, w *World, inst *ItemInstance) {
	t.Helper()
	w.markInstanceRuntimeDirty(inst.RuntimeID)
	settleWrites(w)
	w.flushInstanceStateIfDirty()
	settleWrites(w)
	if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		t.Fatal("the room has no pending write")
	}
}

// A player who returns to character selection leaves the room only after the
// save. Until then, no other write can own that room.
func TestRoomIsReservedDuringCharacterLogout(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	leader.Party, member.Party = nil, nil
	clock.current = time.Date(2026, 10, 16, 12, 1, 0, 0, time.UTC)
	rule := scheduledNightmareTestRule("arcane", 0)
	rule.PartyMode = "solo"
	w.volatiles.Items[100] = rule
	member.Char.Inv[0] = model.Item{Index: 100, UID: "room-ticket"}
	inst := &ItemInstance{Config: *rule.Instance, RuntimeID: rule.Instance.ID, LeaderID: leader.ID, State: "waiting",
		MemberIDs: []uint16{leader.ID}, ScheduleEnd: clock.Now().Add(time.Minute), HardDeadline: clock.Now().Add(time.Hour)}
	w.itemInstances[inst.RuntimeID] = inst
	w.rebuildPlayerInstanceIndex()
	q, backend := roomWriteFixture(t, w, leader, member)
	w.onCharacterLogout(leader.Session, make([]byte, 12))
	awaitReadyCriticalResults(t, q, 1)
	results := []criticalPersistenceResult{<-q.results}
	if err := w.queueCriticalInstanceTicket(member, 0, rule, ""); !errors.Is(err, errCriticalPersistenceBusy) {
		t.Errorf("entry during the logout: %v", err)
		awaitReadyCriticalResults(t, q, 1)
		results = append(results, <-q.results) // the logout completes first
	}
	for _, result := range results {
		w.applyCriticalCompletion(result)
	}
	backend.rooms <- struct{}{}
	for range 4 {
		if len(q.pending) == 0 || len(w.criticalQuarantine) != 0 {
			break
		}
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
	}
	if len(w.criticalQuarantine) != 0 || leader.PersistencePoisoned || member.PersistencePoisoned {
		t.Fatalf("the logout isolated an account: quarantine=%d", len(w.criticalQuarantine))
	}
	if leader.InWorld || slices.Contains(inst.MemberIDs, leader.ID) || member.Char.Inv[0].Index != 100 {
		t.Fatalf("in world=%v members=%v ticket=%d", leader.InWorld, inst.MemberIDs, member.Char.Inv[0].Index)
	}
}

// The transport of an isolated session can close after its account is free.
// Its room can still have a write of another player.
func TestIsolatedDisconnectWaitsForRoomWrite(t *testing.T) {
	w, leader, member, _, _ := instanceTestWorld()
	cfg := *instanceTestRule().Instance
	inst := &ItemInstance{Config: cfg, RuntimeID: cfg.ID, LeaderID: leader.ID, MemberIDs: []uint16{leader.ID, member.ID}}
	w.itemInstances[inst.RuntimeID] = inst
	w.rebuildPlayerInstanceIndex()
	q, backend := roomWriteFixture(t, w, leader, member)
	queueRoomRow(t, w, inst)
	member.PersistencePoisoned = true
	w.onDisconnect(member.Session)
	if !slices.Contains(inst.MemberIDs, member.ID) {
		t.Fatal("the disconnect changed a room with a pending write")
	}
	backend.rooms <- struct{}{}
	backend.rooms <- struct{}{}
	for range 4 {
		if len(q.pending) == 0 || len(w.criticalQuarantine) != 0 {
			break
		}
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
	}
	if slices.Contains(inst.MemberIDs, member.ID) || w.players[member.Session] != nil || len(w.criticalQuarantine) != 0 {
		t.Fatalf("members=%v quarantine=%d", inst.MemberIDs, len(w.criticalQuarantine))
	}
}

// Poison can kill a Rune Track monster after its owner left the world.
func TestRuneTrackDeathWithoutPlayerWaitsForRoomWrite(t *testing.T) {
	w, leader, member, _, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, leader, clock, 0)
	clock.Advance(31 * time.Second)
	w.tickItemInstances(clock.Now())
	q, backend := roomWriteFixture(t, w, leader, member)
	var victim *Mob
	for id := range inst.RuneTrack.Generators {
		if m := w.mobsByID[id]; m != nil && !m.Dead {
			victim = m
			break
		}
	}
	if inst.State != "combat" || victim == nil {
		t.Fatal("the fixture has no monster in combat")
	}
	queueRoomRow(t, w, inst)
	w.killMobWithoutPlayer(victim)
	if _, waits := inst.RuneTrack.Generators[victim.ID]; !victim.Dead || !waits {
		t.Fatalf("dead=%v: the death changed a room with a pending write", victim.Dead)
	}
	backend.rooms <- struct{}{}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if _, stale := inst.RuneTrack.Generators[victim.ID]; stale || len(w.pendingRoomDeaths) != 0 || len(w.criticalQuarantine) != 0 {
		t.Fatalf("the death was lost: tracked=%v waiting=%d quarantine=%d", stale, len(w.pendingRoomDeaths), len(w.criticalQuarantine))
	}
	if _, stale := inst.MobIDs[victim.ID]; stale {
		t.Fatal("the room still tracks the dead monster")
	}
}

// The logout writes only the account. A lost receipt must not close the room
// for its other members, and the exact transaction decides the account.
func TestUnknownLogoutKeepsSharedRoomOpen(t *testing.T) {
	for _, status := range []string{"committed", "aborted"} {
		t.Run(status, func(t *testing.T) {
			w, leader, member, _, _ := instanceTestWorld()
			cfg := *instanceTestRule().Instance
			inst := &ItemInstance{Config: cfg, RuntimeID: cfg.ID, LeaderID: leader.ID, MemberIDs: []uint16{leader.ID, member.ID}}
			w.itemInstances[inst.RuntimeID] = inst
			w.rebuildPlayerInstanceIndex()
			q, backend := roomWriteFixture(t, w, leader, member)
			w.onCharacterLogout(member.Session, make([]byte, 12))
			awaitReadyCriticalResults(t, q, 1)
			result := <-q.results
			if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
				t.Fatal("the logout does not reserve its room")
			}
			result.err = &store.UnresolvedCommitError{XID: "4242", Cause: errors.New("missing commit receipt")}
			w.applyCriticalCompletion(result)
			if w.criticalInstanceRuntimeReserved(inst.RuntimeID) || !w.criticalAccountReserved(member.Account.Name) || leader.PersistencePoisoned {
				t.Fatalf("room reserved=%v account reserved=%v leader isolated=%v", w.criticalInstanceRuntimeReserved(inst.RuntimeID),
					w.criticalAccountReserved(member.Account.Name), leader.PersistencePoisoned)
			}
			if w.criticalQuarantineXID[result.id] != "4242" {
				t.Fatal("the transaction is not checkable")
			}
			// Another write of the room continues while the account waits.
			queueRoomRow(t, w, inst)
			backend.rooms <- struct{}{}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			w.onDisconnect(member.Session)
			w.onQuarantineStatus([]quarantineStatus{{id: result.id, status: status}})
			backend.rooms <- struct{}{}
			for range 4 {
				if len(q.pending) == 0 {
					break
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
			}
			if w.criticalAccountReserved(member.Account.Name) || len(w.criticalQuarantine) != 0 || slices.Contains(inst.MemberIDs, member.ID) {
				t.Fatalf("account reserved=%v quarantine=%d members=%v", w.criticalAccountReserved(member.Account.Name),
					len(w.criticalQuarantine), inst.MemberIDs)
			}
		})
	}
}

// A player kill reserves its Rune Track room from admission to publication.
// Therefore no other room write can be active when the kill changes the room.
func TestRuneTrackPlayerKillReservesRoom(t *testing.T) {
	w, leader, member, _, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, leader, clock, 0)
	clock.Advance(31 * time.Second)
	w.tickItemInstances(clock.Now())
	q, _ := roomWriteFixture(t, w, leader, member)
	var victim *Mob
	for id := range inst.RuneTrack.Generators {
		if m := w.mobsByID[id]; m != nil && !m.Dead {
			victim = m
			break
		}
	}
	victim.HP = 0
	w.killMobState(leader, victim, 100, 100)
	if !victim.pendingDefeat || !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		t.Fatalf("pending=%v: the kill does not own its room", victim.pendingDefeat)
	}
	w.onCharacterLogout(member.Session, make([]byte, 12))
	w.markInstanceRuntimeDirty(inst.RuntimeID)
	w.flushInstanceStateIfDirty()
	if len(q.pending) != 1 {
		t.Fatalf("%d writes own the room of the kill", len(q.pending))
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if _, stale := inst.RuneTrack.Generators[victim.ID]; stale || len(w.criticalQuarantine) != 0 {
		t.Fatalf("tracked=%v quarantine=%d", stale, len(w.criticalQuarantine))
	}
}
