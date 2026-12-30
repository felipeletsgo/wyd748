package game

import (
	"context"
	"encoding/binary"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestOfficialCrystalCommitsWeaponAndAffectTogetherPostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	ctx := context.Background()
	w, p, _, request := officialCrystalServiceFixture(t, "Gold_Dragon")
	clock := newFakeClock(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	w.clock, w.rng, w.store = clock, fixedRNG{}, pg
	officialCrystalIngredients(p)
	p.Char.Equip[6] = officialCrystalWeapon(t, w, false)
	p.Char.Equip[6].ActivatedUnix = 0
	setAffectAt(p.Char, 9, w.skills[44].AffectValue, 100, 8, w.now())
	setAffectAt(p.Char, 23, 10, 1, 30, w.now())
	p.SpecialCoins = map[string]uint32{fameCounter: 9}
	w.unindexPlayerCharacter(p)
	p.Char.UID, p.Char.Equip[6].UID = "", ""
	for i := range p.Char.Inv {
		p.Char.Inv[i].UID = ""
	}
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	beforeState := buildCharState(p, w.now())
	if err := pg.SavePlayerState(nil, p.Account, p.Char.UID, beforeState); err != nil {
		t.Fatal(err)
	}
	claimCriticalTestPlayers(t, w, p)
	queue := newCriticalTestQueue(t, pg, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	before := accountStateSnapshot(p.Account)

	if _, err := conn.Exec(ctx, "ALTER TABLE character_states ADD CONSTRAINT reject_crystal_sidecar CHECK (false) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	w.onUseNPC(p.Session, request)
	rejected := awaitCriticalResult(t, queue)
	if !store.IsWriteRejected(rejected.err) {
		t.Fatalf("expected PostgreSQL to reject the sidecar write, got %v", rejected.err)
	}
	w.applyCriticalCompletion(rejected)
	assertRejectedKeptOnline(t, w, queue, p)
	if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) {
		t.Fatal("rejection changed the live account")
	}
	saved, err := pg.LoadAccount(p.Account.Name)
	if err != nil || saved == nil || saved.Chars[0].Equip[6] != before.Chars[0].Equip[6] ||
		saved.Chars[0].Inv != before.Chars[0].Inv {
		t.Fatalf("failed sidecar write did not roll back the weapon and crystals: %v", err)
	}
	state, err := pg.LoadCharState(p.Char.UID)
	if err != nil || !reflect.DeepEqual(state, beforeState) {
		t.Fatalf("rejection did not retain the prior durable effects: %v", err)
	}
	drainPlayerPackets(p)
	if _, err := conn.Exec(ctx, "ALTER TABLE character_states DROP CONSTRAINT reject_crystal_sidecar"); err != nil {
		t.Fatal(err)
	}

	w.onUseNPC(p.Session, request)
	committed := awaitCriticalResult(t, queue)
	if committed.err != nil {
		t.Fatal(committed.err)
	}
	if p.Session.QueuedPacketsForTest() != 0 || !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) {
		t.Fatal("exchange or owner timer appeared before acknowledgement")
	}
	w.onUseNPC(p.Session, request)
	if len(queue.pending) != 1 {
		t.Fatal("repeated click admitted a second exchange")
	}
	w.applyCriticalCompletion(committed)
	wantExpiry := clock.Now().Add(160 * time.Second)
	if p.Char.Equip[6] == before.Chars[0].Equip[6] || p.Char.Inv[0].Index != 421 ||
		itemStackAmount(p.Char.Inv[0]) != 2 || p.Char.Inv[0].UID != before.Chars[0].Inv[0].UID || p.Char.Inv[1].Index != 0 ||
		activePlayerAffectAt(p.Char, 23, w.now()) != nil {
		t.Fatal("commit did not exchange the crystals and remove the previous aura")
	}
	assertOfficialCrystalTimer(t, p, 20)

	// Enter through a fresh World and session using only PostgreSQL state.
	// No logout, autosave or runtime copy transfers the committed buff.
	saved, err = pg.LoadAccount(p.Account.Name)
	if err != nil || saved == nil || saved.Chars[0].Inv != p.Char.Inv || saved.Chars[0].Equip[6] != p.Char.Equip[6] {
		t.Fatalf("PostgreSQL did not retain the committed exchange: %v", err)
	}
	fresh, returning, session := newEnterWorldPlayer(t, 742, 1000)
	fresh.clock, fresh.store, fresh.items = clock, pg, w.items
	returning.Account = saved
	claimPlayers(fresh)
	clock.Advance(32 * time.Second)
	fresh.onEnterWorld(session, enterWorldPacket(0))
	if !returning.InWorld {
		t.Fatal("fresh entry failed")
	}
	wantExpiry = wantExpiry.Add(32 * time.Second) // the time offline does not spend the buff
	affect := activePlayerAffectAt(returning.Char, 9, fresh.now())
	if affect == nil || affect.Level != 200 || !affect.ExpiresAt.Equal(wantExpiry) ||
		activePlayerAffectAt(returning.Char, 23, fresh.now()) != nil || returning.SpecialCoins[fameCounter] != 9 {
		t.Fatal("fresh entry lost or extended the committed affect, or changed the other state")
	}
}

func assertOfficialCrystalTimer(t *testing.T, p *Player, units uint32) {
	t.Helper()
	count := 0
	for {
		pkt, ok := p.Session.DequeuePacketForTest()
		if !ok {
			break
		}
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid outbound packet")
		}
		if wire.ParseHeader(pkt).Type != wire.OpUpdateAffect {
			continue
		}
		for offset := 12; offset < 140; offset += 8 {
			if pkt[offset] == 9 && pkt[offset+1] == 200 && binary.LittleEndian.Uint32(pkt[offset+4:offset+8]) == units {
				count++
			}
		}
	}
	if count != 1 {
		t.Fatalf("owner got %d Magic Weapon timers with %d units", count, units)
	}
}
