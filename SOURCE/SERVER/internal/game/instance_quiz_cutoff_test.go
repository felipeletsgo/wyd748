package game

import (
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestInstanceQuizRetainsCutoffAnswerAfterFailedWrite(t *testing.T) {
	for _, bigCube := range []bool{false, true} {
		for _, failure := range []string{"full", "rejection", "late-tick", "late-command", "late-completion", "late-movement"} {
			name := "cube"
			if bigCube {
				name = "big-cube"
			}
			t.Run(name+"/"+failure, func(t *testing.T) {
				w, leader, member, _, clock := instanceTestWorld()
				inst, mob := cubeQuestionTestInstance(w, leader, member, clock.Now())
				member.X, member.Y, member.Char.X, member.Char.Y = 2196, 2199, 2196, 2199
				w.rebuildPlayerInstanceIndex()
				for _, p := range []*Player{leader, member} {
					w.indexPlayerCharacter(p)
					w.updatePlayerSpatial(p)
				}
				claimCriticalTestPlayers(t, w, leader, member)
				if bigCube {
					inst.Config.StateMachine = "big_cube"
					inst.Remaining = 0
					if !w.startBigCubeQuestion(inst, clock.Now()) {
						t.Fatal("Big Cube did not open a question")
					}
				} else {
					w.onItemInstanceMobKilled(mob, clock.Now())
				}
				oldExp := leader.Char.Exp
				gate, release := criticalGate(t)
				base := &criticalTestStore{entered: make(chan criticalWrite, 3), release: gate}
				backend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
				q := newCriticalTestQueue(t, backend, 1, 1)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(q)

				switch failure {
				case "full":
					if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{{Name: "unrelated"}}},
						func(result criticalPersistenceResult) error { return result.err }); err != nil {
						t.Fatal(err)
					}
					awaitCriticalWrite(t, base.entered)
				case "rejection":
					base.failure = criticalCertifiedRejection(t)
				}

				switch failure {
				case "late-tick", "late-command", "late-completion", "late-movement":
					// The first step enters the answer tile at the cutoff.
					// The second leaves it before the next world tick.
					leader.X, leader.Y, leader.Char.X, leader.Char.Y = 2196, 2197, 2196, 2197
					w.updatePlayerSpatial(leader)
					interval := movementStepInterval(leader)
					clock.Advance(instanceQuestionDuration - interval)
					w.beginPlayerMovement(leader, leader.X, leader.Y, 2197, 2196,
						[]byte("62"), []byte("62"), 0, clock.Now())
					clock.Advance(2 * interval)
					switch failure {
					case "late-tick":
						w.tick()
					case "late-command":
						w.handle(command{s: leader.Session, pkt: inboundPacket(wire.OpPing, wire.HeaderSize)})
						w.tickItemInstances(clock.Now())
					case "late-movement":
						// Position promotion may cross the cutoff after
						// the enclosing command has started.
						w.advancePlayerMovement(leader, clock.Now())
						w.tickItemInstances(clock.Now())
					case "late-completion":
						if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{{Name: "unrelated"}}},
							func(result criticalPersistenceResult) error {
								w.advancePlayerMovement(leader, clock.Now())
								return result.err
							}); err != nil {
							t.Fatal(err)
						}
						awaitCriticalWrite(t, base.entered)
						release()
						w.applyCriticalCompletion(awaitCriticalResult(t, q))
						w.tickItemInstances(clock.Now())
					}
				default:
					clock.Advance(instanceQuestionDuration)
					w.tickItemInstances(clock.Now())
					if failure == "rejection" {
						awaitCriticalWrite(t, base.entered)
						release()
						awaitReadyCriticalResults(t, q, 1)
						w.processCriticalCompletions(1)
						base.failure = nil
					}
					if leader.Char.Exp != oldExp || inst.QuizAt.IsZero() {
						t.Fatal("initial write failure published an answer")
					}
					w.beginPlayerMovement(leader, leader.X, leader.Y, 2201, 2200,
						[]byte("6"), []byte("6"), 0, clock.Now())
					w.beginPlayerMovement(member, member.X, member.Y, 2197, 2199,
						[]byte("6"), []byte("6"), 0, clock.Now())
					clock.Advance(movementStepInterval(leader))
					w.advancePlayerMovement(leader, clock.Now())
					w.advancePlayerMovement(member, clock.Now())
					if leader.X != 2201 || member.X != 2197 {
						t.Fatal("valid movement did not take both players to their new tiles")
					}
					if failure == "full" {
						release()
						awaitReadyCriticalResults(t, q, 1)
						w.processCriticalCompletions(1)
					}
					w.tickItemInstances(clock.Now())
				}
				awaitCriticalWrite(t, base.entered)
				release()
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				if !inst.QuizAt.IsZero() || !slices.Equal(inst.MemberIDs, []uint16{leader.ID}) || leader.Char.Exp <= oldExp {
					t.Fatalf("answer used a position after the cutoff: members=%v, exp=%d (started at %d)",
						inst.MemberIDs, leader.Char.Exp, oldExp)
				}
			})
		}
	}
}

func TestInstanceQuizCutoffDuringRuntimeWritePostgres(t *testing.T) {
	const suffix = "quizcut"
	cluster, backend, _ := newInstanceIsolationCluster(t, suffix)
	w := cluster.worlds[0]
	clock := newFakeClock(w.now())
	w.clock = clock
	leader, _ := seedInstanceIsolationPlayer(t, w, backend, 1, "sd"+suffix+"l", "")
	member, _ := seedInstanceIsolationPlayer(t, w, backend, 2, "sd"+suffix+"m", "")
	w.itemInstances = make(map[string]*ItemInstance)
	inst, mob := cubeQuestionTestInstance(w, leader, member, clock.Now())
	w.rebuildPlayerInstanceIndex()
	for _, p := range []*Player{leader, member} {
		w.indexPlayerCharacter(p)
		w.updatePlayerSpatial(p)
	}
	w.onItemInstanceMobKilled(mob, clock.Now())
	oldExp := leader.Char.Exp
	gate, release := criticalGate(t)
	defer release()
	backend.release = gate
	cluster.enter(w)
	key := store.InstanceParticipant{Channel: w.channel, RuntimeID: inst.RuntimeID}
	queue := w.criticalWrites.queue
	if _, err := w.criticalWrites.submit(criticalWrite{instances: w.instanceStateSnapshot(),
		instanceKeys: []store.InstanceParticipant{key}}, func(result criticalPersistenceResult) error { return result.err }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-backend.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the prior write did not reach the PostgreSQL store")
	}
	clock.Advance(instanceQuestionDuration)
	w.tick()
	if !w.criticalInstanceRuntimeReserved(inst.RuntimeID) || leader.Char.Exp != oldExp {
		t.Fatal("answer escaped the prior runtime fence")
	}
	w.beginPlayerMovement(leader, leader.X, leader.Y, 2201, 2200,
		[]byte("6"), []byte("6"), 0, clock.Now())
	clock.Advance(movementStepInterval(leader))
	w.advancePlayerMovement(leader, clock.Now())
	if leader.X != 2201 {
		t.Fatal("the player did not leave the answer tile")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	w.tickItemInstances(clock.Now())
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	stored, err := backend.LoadAccount(leader.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(inst.MemberIDs, []uint16{leader.ID}) || stored.Chars[0].Exp <= oldExp ||
		stored.Chars[0].Exp != leader.Char.Exp {
		t.Fatal("the actor and database did not settle the answer recorded at cutoff")
	}
}
