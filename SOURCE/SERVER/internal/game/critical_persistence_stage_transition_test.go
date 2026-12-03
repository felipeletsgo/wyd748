package game

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestCriticalCubeStageTransitionPublishesAfterAcknowledgement(t *testing.T) {
	for _, outcome := range []string{"commit", "rejected", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			w, leader, member, _, clock := instanceTestWorld()
			now := clock.Now()
			cfg := *instanceTestRule().Instance
			cfg.ID = "cube"
			cfg.NoCombatTimeout = true
			cfg.Stages = []model.VolatileInstanceStage{
				{Name: "First"},
				{Name: "Second", X: 2200, Y: 2200, SpawnX: 2202, SpawnY: 2200, AreaRadius: 10,
					Spawns: []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 1}}},
			}
			inst := &ItemInstance{Config: cfg, RuntimeID: "cube-normal:run", LeaderID: leader.ID,
				MemberIDs: []uint16{leader.ID, member.ID}, TransitionAt: now, TransitionDeadline: now}
			w.itemInstances[inst.RuntimeID] = inst
			w.rebuildPlayerInstanceIndex()
			claimCriticalTestPlayers(t, w, leader, member)
			players := []*Player{leader, member}
			oldPositions := [][2]uint16{{leader.X, leader.Y}, {member.X, member.Y}}
			for _, p := range players {
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
			}
			before := cloneCriticalInstanceMembership(w).itemInstances[inst.RuntimeID]
			gate, release := criticalGate(t)
			base := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
			switch outcome {
			case "rejected":
				base.failure = criticalCertifiedRejection(t)
			case "unknown":
				base.failure = errors.New("Cube stage transaction outcome unavailable")
			}
			backend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
			q := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			w.criticalAccountContainment = true

			assertUnpublished := func() {
				t.Helper()
				if !reflect.DeepEqual(inst, before) || w.itemInstances[inst.RuntimeID] != inst ||
					len(w.mobs) != 0 || len(w.mobsByID) != 0 || len(w.mobCells) != 0 {
					t.Fatalf("unconfirmed stage leaked into the world: stage=%d mobs=%d", inst.CurrentStage, len(w.mobs))
				}
				for i, p := range players {
					if [2]uint16{p.X, p.Y} != oldPositions[i] || [2]uint16{p.Char.X, p.Char.Y} != oldPositions[i] ||
						p.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("unconfirmed stage moved a participant or sent a packet")
					}
				}
			}
			w.tickItemInstances(now)
			proposal := awaitCriticalWrite(t, base.entered)
			assertUnpublished()
			wantKeys := []store.InstanceParticipant{{Channel: 1, RuntimeID: inst.RuntimeID}}
			if len(proposal.accounts) != 2 || !slices.Equal(proposal.instanceKeys, wantKeys) ||
				!w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceRuntimeReserved("another-room") {
				t.Fatalf("write did not fence exactly this runtime: %v", proposal.instanceKeys)
			}
			if len(w.criticalSummonIDs) != 1 {
				t.Fatal("prepared wave did not reserve its mob ID")
			}
			var preparedID uint16
			for preparedID = range w.criticalSummonIDs {
				w.nextMobID = preparedID
				if w.allocMobID() == preparedID {
					t.Fatal("prepared mob ID could be reallocated")
				}
			}
			w.tickItemInstances(now.Add(time.Second))
			assertUnpublished()
			if len(q.pending) != 1 {
				t.Fatal("pending transition admitted a second write")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			assertUnpublished()
			w.processCriticalCompletions(1)

			switch outcome {
			case "commit":
				if inst.CurrentStage != 1 || !inst.TransitionAt.IsZero() || inst.Remaining != 1 ||
					len(w.mobs) != 1 || w.mobsByID[preparedID] != w.mobs[0] ||
					len(w.criticalSummonIDs) != 0 || w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
					t.Fatal("commit did not install the room and its wave exactly once")
				}
				for _, p := range players {
					if chebyshev(p.X, p.Y, 2200, 2200) > 4 || p.X != p.Char.X || p.Y != p.Char.Y || !p.hasVisible(preparedID) {
						t.Fatal("participant did not move with the confirmed stage or see its mob")
					}
				}
			case "rejected":
				assertUnpublished()
				if len(w.criticalSummonIDs) != 0 || w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.shuttingDown {
					t.Fatal("rejected transition did not leave the stage ready to retry")
				}
				w.tickItemInstances(now)
				retry := awaitCriticalWrite(t, base.entered)
				if !slices.Equal(retry.instanceKeys, wantKeys) {
					t.Fatal("next tick did not retry the same runtime")
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				assertUnpublished()
			case "unknown":
				if inst.CurrentStage != 0 || w.mobsByID[preparedID] != nil || len(w.mobs) != 0 ||
					!w.criticalInstanceRuntimeReserved(inst.RuntimeID) || w.criticalInstanceRuntimeReserved("another-room") ||
					w.shuttingDown || !leader.PersistencePoisoned || !member.PersistencePoisoned {
					t.Fatal("uncertain outcome published the room or failed to contain its runtime")
				}
			}
		})
	}
}

func TestCriticalCubeStageTransitionPostgres(t *testing.T) {
	const suffix = "cube"
	cluster, backend, conn := newInstanceIsolationCluster(t, suffix)
	w, peer := cluster.worlds[0], cluster.worlds[1]
	runtimeID := "water-sd-healthy-" + suffix
	p, _ := seedInstanceIsolationPlayer(t, w, backend, 1, "sd"+suffix+"c", "")
	_, peerRoom := seedInstanceIsolationPlayer(t, peer, backend, 1, "sd"+suffix+"p", runtimeID)
	now := w.now()
	inst := &ItemInstance{
		Config: model.VolatileInstance{ID: "cube", NoCombatTimeout: true,
			Stages: []model.VolatileInstanceStage{{Name: "First"},
				{Name: "Second", X: 2200, Y: 2200, AreaRadius: 10}}},
		RuntimeID: runtimeID, LeaderID: p.ID, MemberIDs: []uint16{p.ID},
		TransitionAt: now, TransitionDeadline: now,
	}
	w.itemInstances = map[string]*ItemInstance{runtimeID: inst}
	w.rebuildPlayerInstanceIndex()
	w.indexPlayerCharacter(p)
	w.updatePlayerSpatial(p)
	p.Char.X, p.Char.Y, p.Char.Gold = p.X, p.Y, 123

	gate, release := criticalGate(t)
	defer release()
	backend.release = gate
	cluster.enter(w)
	w.tickItemInstances(now)
	select {
	case keys := <-backend.entered:
		if !slices.Equal(keys, []store.InstanceParticipant{{Channel: 1, RuntimeID: runtimeID}}) {
			t.Fatalf("transition declared wrong participant keys: %v", keys)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("transition did not reach the keyed PostgreSQL store")
	}
	assertGold := func(want uint32) {
		t.Helper()
		account, err := backend.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		if account.Chars[0].Gold != want {
			t.Fatalf("stored gold = %d, want %d", account.Chars[0].Gold, want)
		}
	}
	assertGold(0)
	if inst.CurrentStage != 0 || p.X != 2100 || p.Session.QueuedPacketsForTest() != 0 ||
		!w.criticalInstanceRuntimeReserved(runtimeID) || peer.criticalInstanceRuntimeReserved(runtimeID) {
		t.Fatal("pending transition exposed state or fenced the same runtime ID on the peer channel")
	}
	release()
	result := awaitCriticalResult(t, cluster.owner.queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	assertGold(123)
	if inst.CurrentStage != 0 {
		t.Fatal("actor installed the new stage before delivering acknowledgement")
	}
	w.applyCriticalCompletion(result)
	if inst.CurrentStage != 1 || p.X != 2200 || w.criticalInstanceRuntimeReserved(runtimeID) ||
		p.Session.QueuedPacketsForTest() == 0 {
		t.Fatal("confirmed transition did not install the stage or release its fence")
	}
	var channelOneRows, peerStage int
	if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM instance_runtime_state
		WHERE channel=1 AND runtime_id=$1`, runtimeID).Scan(&channelOneRows); err != nil || channelOneRows != 0 {
		t.Fatalf("process-local Cube created durable runtime rows: count=%d, err=%v", channelOneRows, err)
	}
	if err := conn.QueryRow(context.Background(), `SELECT (payload->>'currentStage')::int FROM instance_runtime_state
		WHERE channel=2 AND runtime_id=$1`, runtimeID).Scan(&peerStage); err != nil || peerStage != peerRoom.CurrentStage {
		t.Fatalf("peer channel row changed: stage=%d, err=%v", peerStage, err)
	}
}

func TestCriticalBigCubeStageQuestionWaitsForAcknowledgement(t *testing.T) {
	w, player, _, _, clock := instanceTestWorld()
	now := clock.Now()
	inst := &ItemInstance{
		Config: model.VolatileInstance{ID: "big-cube", StateMachine: "big_cube",
			Stages: []model.VolatileInstanceStage{{Name: "First"},
				{Name: "Second", X: 2200, Y: 2200, AreaRadius: 10,
					Quiz: &model.VolatileInstanceQuiz{Question: "Second question", DurationSeconds: 10}}}},
		RuntimeID: "big-cube:run", LeaderID: player.ID, MemberIDs: []uint16{player.ID},
		TransitionAt: now, TransitionDeadline: now,
	}
	w.itemInstances[inst.RuntimeID] = inst
	w.rebuildPlayerInstanceIndex()
	claimCriticalTestPlayers(t, w, player)
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	backend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
	q := newCriticalTestQueue(t, backend, 1, 1)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	w.tickItemInstances(now)
	awaitCriticalWrite(t, base.entered)
	clock.Advance(12 * time.Second)
	w.tickItemInstances(clock.Now())
	if !inst.QuizAt.IsZero() || player.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("next question opened before the move was confirmed")
	}
	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if inst.CurrentStage != 1 || !inst.QuizDeadline.Equal(clock.Now().Add(instanceQuestionDuration)) ||
		player.Session.QueuedPacketsForTest() == 0 {
		t.Fatal("confirmed stage did not publish the next question with a full answer window")
	}
}
