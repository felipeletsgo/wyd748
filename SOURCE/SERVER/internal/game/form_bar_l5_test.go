package game

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestL5FormBarSwitch(t *testing.T) {
	for _, class := range []byte{0, 3} {
		w, p, _, backend, queue, _, _, release := criticalTinyFixture(t, true, true)
		first, second := configureCelestialShortcutForms(p, 0, class)
		w.advanceForm(p)
		rev := p.formRevision
		first[1], first[11] = 5, 0
		w.onSetShortSkill(p.Session, wire.FormBar(p.ID, first, rev))
		if p.Char.ShortSkill != first {
			t.Fatal("first pages")
		}
		stale := wire.FormBar(p.ID, emptyShortSkills(), rev)
		if err := w.queueCelestialConsumable(p, 0, "celestial_switch"); err != nil {
			t.Fatal(err)
		}
		awaitCriticalWrite(t, backend.entered)
		if !w.deferCriticalCommand(command{s: p.Session, pkt: stale}) {
			t.Fatal("edit bypassed reservation")
		}
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		w.resumeCriticalDeferredCommands(1)
		if w.criticalDeferredCount != 0 || p.formRevision == rev || p.Char.ShortSkill != second {
			t.Fatal("deferred edit crossed forms")
		}
		for p.Session.QueuedPacketsForTest() > 0 {
			p.Session.DequeuePacketForTest()
		}
		w.onSetShortSkill(p.Session, stale)
		reply, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(reply) || len(reply) != 36 || wire.ParseHeader(reply).Type != wire.OpFormBarV1 || binary.LittleEndian.Uint32(reply[32:]) != p.formRevision || [20]byte(reply[12:32]) != second {
			t.Fatal("missing authoritative response")
		}
		second[2], second[11] = 3, 7
		w.onSetShortSkill(p.Session, wire.FormBar(p.ID, second, p.formRevision))
		if err := w.queueAccountAutoSave(p, time.Now()); err != nil {
			t.Fatal(err)
		}
		saved := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
		if saved.ShortSkill != second || saved.AlternateCelestial.ShortSkill != first {
			t.Fatal("autosave mixed bars")
		}
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
	}
}

func TestL5FormBarFrame(t *testing.T) {
	if n, ok := exactInboundPacketSize(wire.OpFormBarV1); !ok || n != 36 {
		t.Fatal(n)
	}
	if _, ok := exactInboundPacketSize(wire.OpSetShortSkill); ok {
		t.Fatal("legacy update admitted")
	}
}

var errFormSwitchLostReceipt = errors.New("form switch commit acknowledgement lost")

type formSwitchLostReceiptStore struct{ *store.PostgresStore }

func (s formSwitchLostReceiptStore) SavePlayerStateBatch(guilds *model.GuildRegistry, uid string, state *model.CharState, accounts ...*model.Account) error {
	if err := s.PostgresStore.SavePlayerStateBatch(guilds, uid, state, accounts...); err != nil {
		return err
	}
	return errFormSwitchLostReceipt
}

func TestFormBarRoundTripAcrossCelestialSwitchesPostgres(t *testing.T) {
	for _, mode := range []struct {
		name       string
		otherClass byte
		reject     bool
		lost       bool
	}{
		{name: "same-class-with-rejection", otherClass: 0, reject: true},
		{name: "different-class", otherClass: 3},
		{name: "lost-receipt", otherClass: 3, lost: true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			w, p, _ := handlerTestWorld(t)
			w.clock, w.channel = newFakeClock(time.Unix(1_800_000_000, 0)), 2
			w.volatiles = model.VolatileCatalog{Items: map[uint16]model.VolatileRule{mysteriousStoneItem: {Action: "celestial_switch", Consume: true}},
				ItemCodes: map[uint16]int{mysteriousStoneItem: 1}}
			w.items[mysteriousStoneItem] = model.ItemDef{Index: mysteriousStoneItem}
			primary, alternate := configureCelestialShortcutForms(p, 0, mode.otherClass)
			initialPrimary := primary
			p.Char.UID = ""
			if err := pg.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			claimCriticalTestPlayers(t, w, p)
			var backend store.Store = pg
			if mode.lost {
				backend = formSwitchLostReceiptStore{pg}
				w.criticalAccountContainment = true
			}
			w.store = backend
			queue := newCriticalTestQueue(t, backend, 1, 3)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.formBar(p)
			primaryToken := p.formRevision

			edit := func(bar [20]byte, token uint32) {
				pkt := wire.FormBar(p.ID, bar, token)
				binary.LittleEndian.PutUint16(pkt[:2], uint16(len(pkt)))
				w.handle(command{s: p.Session, pkt: pkt})
			}
			useStone := func() {
				t.Helper()
				pkt := useItemPacket(0, 0)
				binary.LittleEndian.PutUint16(pkt[:2], uint16(len(pkt)))
				binary.LittleEndian.PutUint16(pkt[4:6], wire.OpUseItem)
				w.handle(command{s: p.Session, pkt: pkt})
				if len(queue.pending) != 1 || !w.criticalPlayerReserved(p) {
					t.Fatal("stone use did not enter critical persistence")
				}
			}
			checkBar := func(want [20]byte, token uint32, count int) {
				t.Helper()
				var received int
				for _, pkt := range readPvPTestPackets(t, p) {
					header := wire.ParseHeader(pkt)
					if header.Type != wire.OpFormBarV1 {
						continue
					}
					received++
					if len(pkt) != wire.FormBarSize || header.ID != p.ID || [20]byte(pkt[12:32]) != want || binary.LittleEndian.Uint32(pkt[32:]) != token {
						t.Fatalf("unexpected shortcut bar: %x", pkt)
					}
				}
				if received != count {
					t.Fatalf("received %d shortcut bars, want %d", received, count)
				}
			}
			load := func(active, inactive [20]byte, evolution string, class, otherClass byte, stones uint32) {
				t.Helper()
				account, err := pg.LoadAccount(p.Account.Name)
				if err != nil || account == nil || len(account.Chars) != 1 {
					t.Fatalf("reopen account: %v", err)
				}
				stored := &account.Chars[0]
				if stored.Class != class || stored.Evolution != evolution || stored.ShortSkill != active || stored.AlternateCelestial == nil ||
					stored.AlternateCelestial.Class != otherClass || stored.AlternateCelestial.ShortSkill != inactive || itemStackAmount(stored.Inv[0]) != stones {
					t.Fatalf("stored form=%s class=%d stones=%d bar=%v alternate=%+v", stored.Evolution, stored.Class,
						itemStackAmount(stored.Inv[0]), stored.ShortSkill, stored.AlternateCelestial)
				}
			}
			settle := func() criticalPersistenceResult {
				t.Helper()
				result := awaitCriticalResult(t, queue)
				if result.err != nil {
					t.Fatal(result.err)
				}
				return result
			}

			primary[1], primary[11] = 5, 12
			if mode.reject {
				if _, err := conn.Exec(context.Background(), `ALTER TABLE accounts ADD CONSTRAINT reject_form_switch CHECK (name_key <> 'handleraccount') NOT VALID`); err != nil {
					t.Fatal(err)
				}
				useStone()
				edit(primary, primaryToken)
				if p.Char.ShortSkill != initialPrimary || w.criticalDeferredCount != 1 {
					t.Fatal("source edit bypassed the pending switch")
				}
				result := awaitCriticalResult(t, queue)
				if !store.IsWriteRejected(result.err) {
					t.Fatalf("expected a certified PostgreSQL rejection: %v", result.err)
				}
				load(initialPrimary, alternate, "celestial", 0, mode.otherClass, 10)
				w.applyCriticalCompletion(result)
				if _, err := conn.Exec(context.Background(), `ALTER TABLE accounts DROP CONSTRAINT reject_form_switch`); err != nil {
					t.Fatal(err)
				}
			} else {
				edit(primary, primaryToken)
			}
			checkBar(primary, primaryToken, 1)
			if p.Char.ShortSkill != primary || p.Char.Class != 0 || w.criticalDeferredCount != 0 || itemStackAmount(p.Char.Inv[0]) != 10 {
				t.Fatal("a fresh source edit was lost or a rejected use changed the source form")
			}

			useStone()
			edit(emptyShortSkills(), primaryToken)
			if p.Char.ShortSkill != primary || p.formRevision != primaryToken || w.criticalDeferredCount != 1 {
				t.Fatal("unacknowledged switch changed the source bar or allowed an early edit")
			}
			checkBar(primary, primaryToken, 0)
			result := awaitCriticalResult(t, queue)
			load(alternate, primary, "subcelestial", mode.otherClass, 0, 9)
			if mode.lost {
				if !errors.Is(result.err, errFormSwitchLostReceipt) {
					t.Fatalf("expected lost receipt after durable commit: %v", result.err)
				}
				w.applyCriticalCompletion(result)
				if !p.PersistencePoisoned || !w.criticalPlayerReserved(p) || w.criticalDeferredCount != 0 ||
					p.Char.ShortSkill != primary || p.formRevision != primaryToken || len(w.criticalQuarantine) != 1 {
					t.Fatal("lost receipt published a new form or released the stale edit")
				}
				checkBar(primary, primaryToken, 0)
				load(alternate, primary, "subcelestial", mode.otherClass, 0, 9)
				return
			}
			if result.err != nil {
				t.Fatal(result.err)
			}
			w.applyCriticalCompletion(result)
			alternateToken := p.formRevision
			if alternateToken == primaryToken || byte(alternateToken>>30) != mode.otherClass || p.Char.ShortSkill != alternate || w.criticalDeferredCount != 0 {
				t.Fatal("stale source edit crossed the committed switch")
			}
			checkBar(alternate, alternateToken, 2)
			alternate[2], alternate[12] = 7, 19
			edit(alternate, alternateToken)
			checkBar(alternate, alternateToken, 1)
			if err := w.queueAccountAutoSave(p, w.now()); err != nil {
				t.Fatal(err)
			}
			w.applyCriticalCompletion(settle())
			load(alternate, primary, "subcelestial", mode.otherClass, 0, 9)

			useStone()
			w.applyCriticalCompletion(settle())
			returnToken := p.formRevision
			if returnToken == primaryToken || returnToken == alternateToken || byte(returnToken>>30) != 0 || p.Char.ShortSkill != primary {
				t.Fatal("return switch did not restore the original form with a new token")
			}
			checkBar(primary, returnToken, 1)
			edit(emptyShortSkills(), primaryToken)
			edit(emptyShortSkills(), alternateToken)
			checkBar(primary, returnToken, 2)
			if err := w.queueAccountAutoSave(p, w.now()); err != nil {
				t.Fatal(err)
			}
			w.applyCriticalCompletion(settle())
			load(primary, alternate, "celestial", 0, mode.otherClass, 8)
		})
	}
}
