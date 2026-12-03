package game

import (
	"bytes"
	"context"
	"encoding/binary"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestTimedMountExpiryDuringReservedWritePostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	w, p, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	w.items[4200] = premiumTestDef(4200, mountSlot)
	w.nextAutoSave = clock.Now().Add(time.Hour)
	w.nextTimedItemSweep = clock.Now().Add(timedItemSweepInterval)

	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	p.Char.Equip[mountSlot] = model.Item{Index: 4200, UID: "44444444444444448444444444444444",
		ActivatedUnix: clock.Now().Unix(), ExpiresUnix: clock.Now().Add(time.Second).Unix()}
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	account, err := pg.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	p.Account, p.Char = account, &account.Chars[0]
	p.Char.X, p.Char.Y = p.X, p.Y
	claimCriticalTestPlayers(t, w, p)
	w.recalcPlayer(p.Char)
	mount := p.Char.Equip[mountSlot]
	base := cloneCharacterState(p.Char)
	base.Equip[mountSlot] = model.Item{}
	w.recalcPlayer(&base)
	wantScore := wire.EncodeClientScore(effectiveScore(&base))

	observer, _ := networkedTestPlayer(2, "MountObserver", p.X+1, p.Y)
	w.players[observer.Session], w.playersByID[observer.ID] = observer, observer
	w.updatePlayerSpatial(observer)
	observer.Visible[p.ID] = struct{}{}

	gate, release := criticalGate(t)
	backend := &criticalHeldPostgresStore{PostgresStore: pg, entered: make(chan criticalWrite, 3), release: gate}
	queue := newCriticalTestQueue(t, backend, 1, 3)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	proposed := accountStateSnapshot(p.Account)
	proposed.Chars[0].Gold++
	if err := w.queueCriticalAccountMutation(p, proposed, "test gold write", "", func() {
		p.Char.Gold = proposed.Chars[0].Gold
	}, nil); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, backend.entered)
	before := accountStateSnapshot(p.Account)
	clock.Advance(time.Second)
	w.tick()
	if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || len(queue.pending) != 1 {
		t.Fatal("runtime expiry changed the retained account or admitted another write")
	}

	ownerScore, observerEquip := false, false
	for pkt, ok := p.Session.DequeuePacketForTest(); ok; pkt, ok = p.Session.DequeuePacketForTest() {
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid owner packet")
		}
		switch wire.ParseHeader(pkt).Type {
		case wire.OpUpdateScore:
			ownerScore = bytes.Equal(pkt[12:152], wantScore[:])
		case wire.OpSendItem:
			t.Fatal("mount slot changed while the unrelated write was held")
		}
	}
	for pkt, ok := observer.Session.DequeuePacketForTest(); ok; pkt, ok = observer.Session.DequeuePacketForTest() {
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid observer packet")
		}
		if wire.ParseHeader(pkt).Type == wire.OpUpdateEquip {
			observerEquip = binary.LittleEndian.Uint16(pkt[12+2*mountSlot:]) == 0
		}
	}
	create := playerCreatePacket(p)
	if !ownerScore || !observerEquip || binary.LittleEndian.Uint16(create[34+2*mountSlot:]) != 0 ||
		!bytes.Equal(create[140:280], wantScore[:]) {
		t.Fatal("expired mount reached an owner score, existing view or fresh view")
	}

	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if w.shuttingDown || p.Char.Gold != proposed.Chars[0].Gold || p.expiredMountScore != nil ||
		playerAttack(p.Char) != playerAttack(&base) || playerMagicAttack(p.Char) != playerMagicAttack(&base) ||
		playerAttackRun(p.Char) != playerAttackRun(&base) || p.Char.Equip[mountSlot] != mount {
		t.Fatal("unrelated acknowledgement failed or restored expired bonuses")
	}

	ctx := context.Background()
	if _, err := conn.Exec(ctx, "ALTER TABLE accounts ADD CONSTRAINT reject_mount_expiry CHECK (name_key <> 'handleraccount') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(timedItemSweepInterval)
	w.tick()
	awaitCriticalWrite(t, backend.entered)
	rejected := awaitCriticalResult(t, queue)
	if !store.IsWriteRejected(rejected.err) || p.Char.Equip[mountSlot] != mount {
		t.Fatalf("expected certified rejection with equip intact, got %v", rejected.err)
	}
	w.applyCriticalCompletion(rejected)
	w.onSwapItem(p.Session, timedSwapPacket(placeEquip, mountSlot, placeInv, 1))
	if p.Char.Equip[mountSlot] != mount || p.Char.Inv[1].Index != 0 || len(queue.pending) != 0 ||
		playerAttack(p.Char) != playerAttack(&base) {
		t.Fatal("rejection restored a bonus or let the expired mount leave equip")
	}

	if _, err := conn.Exec(ctx, "ALTER TABLE accounts DROP CONSTRAINT reject_mount_expiry"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(timedItemSweepInterval)
	w.tick()
	awaitCriticalWrite(t, backend.entered)
	committed := awaitCriticalResult(t, queue)
	if committed.err != nil || p.Char.Equip[mountSlot] != mount {
		t.Fatalf("retry changed live equipment before acknowledgement: %v", committed.err)
	}
	live, err := pg.LoadAccount(p.Account.Name)
	if err != nil || live.Chars[0].Equip[mountSlot].Index != 0 {
		t.Fatalf("durable cleanup failed: %v", err)
	}
	w.applyCriticalCompletion(committed)
	if p.Char.Equip[mountSlot].Index != 0 || len(queue.pending) != 0 || p.expiredMountDeadline != 0 {
		t.Fatal("actor did not finish the durable expiry")
	}
}
