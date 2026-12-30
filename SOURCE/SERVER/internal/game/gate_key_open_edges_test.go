package game

import (
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

func TestOpenGateWithKeyRejectsInvalidContextAndCatalog(t *testing.T) {
	t.Run("invalid context", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			mutate func(*Player, *GroundItem) (*Player, *GroundItem, bool)
		}{
			{name: "missing player", mutate: func(_ *Player, gate *GroundItem) (*Player, *GroundItem, bool) {
				return nil, gate, false
			}},
			{name: "missing character", mutate: func(p *Player, gate *GroundItem) (*Player, *GroundItem, bool) {
				p.Char = nil
				return p, gate, false
			}},
			{name: "missing account", mutate: func(p *Player, gate *GroundItem) (*Player, *GroundItem, bool) {
				p.Account = nil
				return p, gate, false
			}},
			{name: "missing gate", mutate: func(p *Player, _ *GroundItem) (*Player, *GroundItem, bool) {
				return p, nil, false
			}},
			{name: "invalid slot", mutate: func(p *Player, gate *GroundItem) (*Player, *GroundItem, bool) {
				return p, gate, true
			}},
			{name: "already open", mutate: func(p *Player, gate *GroundItem) (*Player, *GroundItem, bool) {
				gate.State = gateOpen
				return p, gate, false
			}},
		} {
			t.Run(test.name, func(t *testing.T) {
				w, gate := worldWithGate(2, 2100, 2100)
				p, session := playerWithKey(w, 451, 2100, 2100)
				before := p.Char.Inv[0]
				player, target, invalidSlot := test.mutate(p, gate)
				beforeGateState := gate.State
				slot := byte(0)
				if invalidSlot {
					slot = byte(model.PlayerCarrySlots)
				}
				if w.openGateWithKey(session, player, target, slot, true, 3) {
					t.Fatal("invalid opening context was accepted")
				}
				if gate.State != beforeGateState || p.Char != nil && p.Char.Inv[0] != before {
					t.Fatal("rejected opening changed the gate or key")
				}
			})
		}

		t.Run("missing session", func(t *testing.T) {
			w, gate := worldWithGate(2, 2100, 2100)
			p, _ := playerWithKey(w, 451, 2100, 2100)
			if w.openGateWithKey(nil, p, gate, 0, true, 3) {
				t.Fatal("opening without a session was accepted")
			}
		})
	})

	t.Run("invalid catalog", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			mutate func(*World)
		}{
			{name: "missing key definition", mutate: func(w *World) { delete(w.items, 451) }},
			{name: "missing gate definition", mutate: func(w *World) { delete(w.items, 458) }},
			{name: "event key identifier", mutate: func(w *World) {
				def := w.items[451]
				def.StaticEffects[0].Value = eventGateKeyID
				w.items[451] = def
			}},
			{name: "event gate identifier", mutate: func(w *World) {
				def := w.items[458]
				def.StaticEffects[0].Value = eventGateKeyID
				w.items[458] = def
			}},
			{name: "mismatched identifiers", mutate: func(w *World) {
				def := w.items[458]
				def.StaticEffects[0].Value = 3
				w.items[458] = def
			}},
		} {
			t.Run(test.name, func(t *testing.T) {
				w, gate := worldWithGate(2, 2100, 2100)
				p, session := playerWithKey(w, 451, 2100, 2100)
				before := p.Char.Inv[0]
				test.mutate(w)
				if w.openGateWithKey(session, p, gate, 0, true, 3) {
					t.Fatal("opening with invalid key catalog data was accepted")
				}
				if gate.State != gateClosed || p.Char.Inv[0] != before {
					t.Fatal("invalid catalog data changed the gate or key")
				}
			})
		}
	})
}

func TestOpenGateWithKeyUsesCriticalPersistenceAdmission(t *testing.T) {
	t.Run("accepted", func(t *testing.T) {
		w, p, gate, backend, queue, release := criticalGateQueueFixture(t)
		if !w.openGateWithKey(p.Session, p, gate, 0, true, 3) {
			t.Fatal("valid gate opening was not admitted")
		}
		proposal := awaitCriticalWrite(t, backend.entered)
		if gate.State != gateClosed || p.Char.Inv[0].Index != 451 ||
			proposal.accounts[0].Chars[p.CharSlot].Inv[0].Index != 0 {
			t.Fatal("admission changed live gate/key state or persisted the wrong proposal")
		}
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		if gate.State != gateOpen || p.Char.Inv[0].Index != 0 {
			t.Fatal("acknowledged gate opening did not consume the key and open the gate")
		}
	})

	t.Run("busy gate rejected and resynchronized", func(t *testing.T) {
		w, p, gate, _, _, _ := criticalGateQueueFixture(t)
		gate.criticalGate = true
		before := p.Session.QueuedPacketsForTest()
		if w.openGateWithKey(p.Session, p, gate, 0, true, 3) {
			t.Fatal("busy gate admission succeeded")
		}
		if p.Char.Inv[0].Index != 451 || gate.State != gateClosed ||
			p.Session.QueuedPacketsForTest() != before+2 {
			t.Fatal("busy gate rejection changed state or omitted key/gate resynchronization")
		}
	})
}

func TestOpenGateWithKeyRetainsConfiguredKeyAndNotifiesVisiblePlayers(t *testing.T) {
	base, gate := worldWithGate(2, 2100, 2100)
	owner, ownerSession := networkedTestPlayer(1, "GateOwner", 2100, 2100)
	owner.Char.Inv[0] = model.Item{Index: 451, UID: "persistent-gate-key"}
	observer, observerSession := networkedTestPlayer(2, "GateObserver", 2101, 2100)
	setPlayerCurHP(owner.Char, 1)
	observer.show(gate.ID)
	w := testSpatialWorld(nil, owner, observer)
	w.items, w.groundItems, w.store = base.items, base.groundItems, &craftStore{}
	w.players = map[*net.Session]*Player{ownerSession: owner, observerSession: observer}
	claimPlayers(w)
	ownerBefore, observerBefore := ownerSession.QueuedPacketsForTest(), observerSession.QueuedPacketsForTest()

	if !settled(w, w.openGateWithKey(ownerSession, owner, gate, 0, false, 0)) {
		t.Fatal("valid non-consuming gate opening failed")
	}
	if gate.State != gateOpen || owner.Char.Inv[0] != (model.Item{Index: 451, UID: "persistent-gate-key"}) {
		t.Fatal("non-consuming gate opening changed the key or left the gate closed")
	}
	if ownerSession.QueuedPacketsForTest() != ownerBefore+1 ||
		observerSession.QueuedPacketsForTest() != observerBefore+1 {
		t.Fatal("gate opening did not update the owner and visible observer")
	}
}
