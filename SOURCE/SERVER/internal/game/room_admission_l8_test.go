package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func l8RoomHold(t *testing.T, w *World, id string) (*criticalTestStore, *criticalPersistence, func()) {
	t.Helper()
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 8), release: gate}
	q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 2, 6)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	write := criticalWrite{instances: &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}}
	if id != "" {
		write.instanceKeys = []store.InstanceParticipant{{Channel: w.instanceRowChannel(), RuntimeID: id}}
		settleWrites(w)
	}
	if _, err := w.criticalWrites.submit(write, func(r criticalPersistenceResult) error { return r.err }); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, base.entered)
	return base, q, release
}

func l8RoomFinish(t *testing.T, w *World, q *criticalPersistence, release func(), n int) {
	t.Helper()
	release()
	for i := 0; i < n; i++ {
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		w.applyCriticalCompletion(result)
		settleWrites(w)
	}
	if w.shuttingDown || len(q.pending) != 0 || w.criticalInstanceReserved() {
		t.Fatal("room did not settle")
	}
}

func TestL8RuneRoomAdmission(t *testing.T) {
	for _, id := range []string{"water-independent", "uxmal:0", ""} {
		t.Run("hold-"+id, func(t *testing.T) {
			w, p, member, _ := runeTrackRegistrationWorld(t)
			claimCriticalTestPlayers(t, w, p, member)
			base, q, release := l8RoomHold(t, w, id)
			ticket := p.Char.Inv[0]
			w.startUxmal(p.Session, p)
			if p.Char.Inv[0] != ticket {
				t.Fatal("premature ticket charge")
			}
			if id != "water-independent" {
				if len(q.pending) != 1 || w.itemInstances["uxmal:0"] != nil {
					t.Fatal("overlap admitted")
				}
				l8RoomFinish(t, w, q, release, 1)
				return
			}
			if len(q.pending) != 2 {
				t.Fatal("unrelated room blocked registration")
			}
			write := awaitCriticalWrite(t, base.entered)
			if len(write.accounts) != 2 || len(write.instanceKeys) != 1 || write.instanceKeys[0].RuntimeID != "uxmal:0" || !w.criticalPlayerReserved(member) {
				t.Fatal("registration scope")
			}
			w.startUxmal(p.Session, p)
			if len(q.pending) != 2 {
				t.Fatal("duplicate admission")
			}
			l8RoomFinish(t, w, q, release, 2)
			inst := w.itemInstances["uxmal:0"]
			if inst == nil || len(inst.RuneTrack.Parties) != 1 || p.Char.Inv[0].Index != 0 {
				t.Fatal("registration missing")
			}
			p.Char.Inv[0] = ticket
			setItemSanc(&p.Char.Inv[0], 1)
			w.startUxmal(p.Session, p)
			if len(q.pending) != 0 || p.Char.Inv[0].Index == 0 || w.itemInstances["uxmal:1"] != nil {
				t.Fatal("same member admitted across rooms")
			}
		})
	}
}

func TestL8OXIndependentPayment(t *testing.T) {
	w, clock := colosseumWorld(t, time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
	runOXEvent(w, "start", true)
	winner := oxTestPlayer(w, 1, 1340, 1460)
	loser := oxTestPlayer(w, 2, 1338, 1460)
	enterOXTest(t, w, winner)
	enterOXTest(t, w, loser)
	placeOXTest(w, winner, 1366, 1500)
	placeOXTest(w, loser, 1315, 1500)
	clock.Advance(time.Minute)
	w.tickOXEvent(clock.Now())
	base, q, release := l8RoomHold(t, w, "unrelated-rune")
	occupied := addPvPTestPlayer(w, 3, "ExitOccupied", oxExitX, oxExitY)
	clock.Advance(10 * time.Second)
	w.tickOXEvent(clock.Now())
	if len(q.pending) != 2 || !w.ox.settling || len(w.criticalTeleportTiles) != 1 {
		t.Fatal("unrelated room blocked OX")
	}
	write := awaitCriticalWrite(t, base.entered)
	if len(write.accounts) != 2 {
		t.Fatal("missing participant")
	}
	for tile := range w.criticalTeleportTiles {
		x, y := tile.xy()
		if x == occupied.X && y == occupied.Y {
			t.Fatal("occupied exit reserved")
		}
	}
	clock.Advance(time.Minute)
	w.tickOXEvent(clock.Now())
	if winner.Char.Exp != 0 || len(q.pending) != 2 {
		t.Fatal("early or repeated payment")
	}
	l8RoomFinish(t, w, q, release, 2)
	if winner.Char.Exp != 8000 || loser.Char.Exp != 0 || w.isOXMember(loser) || !w.isOXMember(winner) || len(w.criticalTeleportTiles) != 0 || w.ox.deadline.Sub(clock.Now()) != 50*time.Second {
		t.Fatal("invalid round payment or deadline")
	}
}
