package game

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestL5QuizExitReservation(t *testing.T) {
	for _, big := range []bool{false, true} {
		for _, reject := range []bool{false, true} {
			w, a, b, _, clock := instanceTestWorld()
			inst, mob := cubeQuestionTestInstance(w, a, b, clock.Now())
			a.X, a.Y, a.Char.X, a.Char.Y = 2209, 2210, 2209, 2210
			w.rebuildPlayerInstanceIndex()
			for _, p := range []*Player{a, b} {
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
			}
			claimCriticalTestPlayers(t, w, a, b)
			if big {
				inst.Config.StateMachine = "big_cube"
				inst.Remaining = 0
				if !w.startBigCubeQuestion(inst, clock.Now()) {
					t.Fatal("question")
				}
			} else {
				w.onItemInstanceMobKilled(mob, clock.Now())
			}
			gate, release := criticalGate(t)
			t.Cleanup(release)
			base := &criticalTestStore{entered: make(chan criticalWrite, 3), release: gate}
			if reject {
				base.failure = criticalCertifiedRejection(t)
			}
			backend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
			q := newCriticalTestQueue(t, backend, 1, 1)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			a.MovePublished, b.MovePublished = true, true
			clock.Advance(instanceQuestionDuration)
			w.tickItemInstances(clock.Now())
			awaitCriticalWrite(t, base.entered)
			if len(w.criticalTeleportTiles) != 2 || !a.MovePublished || !b.MovePublished || a.X != 2209 || b.X != 2210 {
				t.Fatalf("pending big=%v tiles=%v", big, w.criticalTeleportTiles)
			}
			expected := map[*Player]criticalTeleportTile{}
			for tile, p := range w.criticalTeleportTiles {
				expected[p] = tile
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if len(w.criticalTeleportTiles) != 0 {
				t.Fatal("leaked reservations")
			}
			for _, p := range []*Player{a, b} {
				if p.MovePublished != reject {
					t.Fatal("movement publication mismatch")
				}
				if !reject && criticalTile(p.X, p.Y, "") != expected[p] {
					t.Fatal("wrong exit")
				}
			}
		}
	}
}

func TestL5QuizExitNoCapacity(t *testing.T) {
	w, a, b, _, clock := instanceTestWorld()
	inst, _ := cubeQuestionTestInstance(w, a, b, clock.Now())
	w.criticalTeleportTiles = map[criticalTeleportTile]*Player{}
	for x := uint16(2097); x <= 2103; x++ {
		for y := uint16(2097); y <= 2103; y++ {
			if x != 2100 || y != 2100 {
				w.criticalTeleportTiles[criticalTile(x, y, "")] = &Player{}
			}
		}
	}
	if _, ok := w.reserveQuizDepartures(inst, instanceQuizAnswers{}); ok || len(w.criticalTeleportTiles) != 48 {
		t.Fatal("partial reservation escaped")
	}
}

var errQuizExitLostReceipt = errors.New("quiz exit commit acknowledgement lost")

type quizExitLostReceiptStore struct {
	*store.PostgresStore
	committed chan struct{}
	gate      <-chan struct{}
}

func (s quizExitLostReceiptStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if err := s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...); err != nil {
		return err
	}
	s.committed <- struct{}{}
	<-s.gate
	return errQuizExitLostReceipt
}

func TestQuizExitLostReceiptPreservesPublicLandingsPostgres(t *testing.T) {
	for _, name := range []string{"cube", "big_cube"} {
		t.Run(name, func(t *testing.T) {
			pg := newIsolatedAccountStore(t)
			w, winner, first, _, clock := instanceTestWorld()
			inst, mob := cubeQuestionTestInstance(w, winner, first, clock.Now())
			second, _ := networkedTestPlayer(3, "Second", 2210, 2209)
			second.Char.UID = "33333333333343338333333333333333"
			viewer, _ := networkedTestPlayer(4, "Viewer", 2104, 2100)
			participants := []*Player{winner, first, second}
			winner.Char.Inv[0] = model.Item{}
			for _, p := range participants {
				if err := pg.CreateAccount(p.Account); err != nil {
					t.Fatal(err)
				}
			}
			inst.MemberIDs = append(inst.MemberIDs, second.ID)
			memberIDs := slices.Clone(inst.MemberIDs)
			for _, p := range []*Player{winner, first, second, viewer} {
				w.players[p.Session], w.playersByID[p.ID] = p, p
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
			}
			w.rebuildPlayerInstanceIndex()
			claimCriticalTestPlayers(t, w, participants...)
			if name == "big_cube" {
				inst.Config.StateMachine, inst.Remaining = name, 0
				if !w.startBigCubeQuestion(inst, clock.Now()) {
					t.Fatal("Big Cube did not start")
				}
			} else {
				w.onItemInstanceMobKilled(mob, clock.Now())
			}
			for _, p := range participants {
				drainPlayerPackets(p)
			}
			oldExp := winner.Char.Exp
			oldPositions := [][2]uint16{{winner.X, winner.Y}, {first.X, first.Y}, {second.X, second.Y}}
			gate, release := criticalGate(t)
			backend := quizExitLostReceiptStore{PostgresStore: pg, committed: make(chan struct{}, 1), gate: gate}
			q := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.store, w.criticalWrites = backend, newCriticalPersistenceOwner(q)
			w.criticalAccountContainment = true
			clock.Advance(instanceQuestionDuration)
			w.tickItemInstances(clock.Now())
			select {
			case <-backend.committed:
			case <-time.After(2 * time.Second):
				if result, ok := q.poll(); ok {
					t.Fatalf("quiz write failed before commit: %v", result.err)
				}
				t.Fatal("quiz transaction did not reach PostgreSQL")
			}
			reserved := maps.Clone(w.criticalTeleportTiles)
			checkHeld := func() {
				t.Helper()
				if len(reserved) != 2 || !maps.Equal(w.criticalTeleportTiles, reserved) ||
					!slices.Equal(inst.MemberIDs, memberIDs) || winner.Char.Exp != oldExp ||
					!w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceRuntimeReserved("other-room") {
					t.Fatal("quiz changed the live result or lost its scoped landing reservations")
				}
				for tile, p := range reserved {
					x, y := tile.xy()
					if (p != first && p != second) || !w.positionOccupiedExcept(x, y, nil, viewer) {
						t.Fatal("public observer could claim an unresolved quiz exit")
					}
				}
				for i, p := range participants {
					if [2]uint16{p.X, p.Y} != oldPositions[i] || p.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("participant received or occupied an unconfirmed destination")
					}
				}
				if viewer.Session.IsClosed() || viewer.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("public observer received an unconfirmed quiz result")
				}
			}
			checkHeld()
			release()
			result := awaitCriticalResult(t, q)
			if !errors.Is(result.err, errQuizExitLostReceipt) {
				t.Fatalf("expected lost acknowledgement after commit: %v", result.err)
			}
			w.applyCriticalCompletion(result)
			if !q.pending[result.id].quarantined || w.shuttingDown || w.releaseVerifiedQuarantine(result.id, "committed") {
				t.Fatal("unknown quiz exit released its shared scope or stopped the World")
			}
			for _, p := range participants {
				if !p.PersistencePoisoned || !p.Session.IsClosed() {
					t.Fatal("quiz participant escaped uncertain-write containment")
				}
			}
			clock.Advance(time.Second)
			w.tickItemInstances(clock.Now())
			checkHeld()
			if len(q.pending) != 1 || len(backend.committed) != 0 {
				t.Fatal("quarantined quiz submitted another write")
			}
			for _, p := range participants {
				saved, err := pg.LoadAccount(p.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				wantExp := p.Char.Exp
				if p == winner {
					wantExp += inst.Config.Stages[0].Quiz.RewardExp
				}
				if saved.Chars[0].Exp != wantExp {
					t.Fatalf("durable quiz reward for %s = %d, want %d", p.Char.Name, saved.Chars[0].Exp, wantExp)
				}
			}
			fresh := worldWithNetworkedPlayers()
			fresh.clock, fresh.store = clock, pg
			if err := fresh.restoreInstanceState(); err != nil || fresh.itemInstances[inst.RuntimeID] != nil {
				t.Fatalf("new World did not honor the process-local quiz lifetime: %v", err)
			}
		})
	}
}
