package game

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestL7MountCatalogRefinement(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	for _, id := range []uint16{3990, 3991, 3992} {
		if _, exists := catalog.Items[id]; exists {
			t.Fatalf("retired mount %d appeared in the catalog", id)
		}
	}
	w, p, _, _, _, _, _ := criticalTreasuryFixture(t, 0)
	w.items = catalog.Items
	rule := model.VolatileRule{Action: "refine", Consume: true, RefineMax: 9}
	p.Char.Inv[0] = model.Item{Index: 413, Eff: [6]byte{effectAmount, 5}, UID: "powder"}
	var timed, family int
	for id, def := range catalog.Items {
		if model.IsMountEgg(id) || model.IsMount(id) || (id >= 3980 && id <= 3989) {
			family++
		} else if def.Pos == 1<<mountSlot && staticAbility(def, "EF_WDAY") > 0 && staticAbility(def, premiumTimedMarker) == 1 {
			timed++
		} else {
			continue
		}
		original := model.Item{Index: id, UID: "protected", Eff: [6]byte{7, 1, 8, 2, 0, 0}}
		p.Char.Equip[mountSlot] = original
		if !refinementLocked(def) || w.refineQuestReward(p.Char, &model.QuestRefine{Slot: mountSlot, Sanc: 6}) || p.Char.Equip[mountSlot] != original {
			t.Fatalf("quest admitted %d", id)
		}

		before := p.Char.Inv
		err := w.queueEquipmentConsumable(p, 0, useItemRequest{dstType: placeEquip, dstPos: mountSlot}, rule)
		var refused *nativeConsumableRejection
		if !errors.As(err, &refused) || p.Char.Inv != before || w.criticalAccountReserved(p.Account.Name) {
			t.Fatalf("powder admitted %d: %v", id, err)
		}
	}
	t.Logf("protected catalog rows: %d mount family, %d timed", family, timed)
	if timed < 99 || family < 97 {
		t.Fatal("catalog coverage incomplete")
	}
}

func TestL7IncubationPayment(t *testing.T) {
	for _, outcome := range []string{"commit", "reject", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			w, p, _, clock := incubationWorld(t, 3, 0)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("session")
			}
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			if outcome == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			if outcome == "unknown" {
				backend.failure = errors.New("missing incubation receipt")
			}
			q := newCriticalTestQueue(t, backend, 1, 4)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			p.Char.Inv[0] = model.Item{Index: 100, UID: "powder", Eff: [6]byte{effectAmount, 3}}
			before := *p.Char
			w.onUseItem(p.Session, incubationUsePacket(0))
			next := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
			egg := next.Equip[mountSlot]
			if eggProgress(egg) != 1 || eggDelay(egg) != 6 || egg.UID != before.Equip[mountSlot].UID || itemStackAmount(next.Inv[0]) != 2 || next.Inv[0].UID != "powder" {
				t.Fatalf("wrong proposal %+v %+v", egg, next.Inv[0])
			}
			clock.Advance(2 * time.Hour)
			w.onUseItem(p.Session, incubationUsePacket(0))
			if p.Char.Inv != before.Inv || p.Char.Equip != before.Equip || !p.NextEggIncubationTick.IsZero() {
				t.Fatal("early incubation")
			}
			release()
			result := awaitCriticalResult(t, q)
			w.applyCriticalCompletion(result)
			if (result.err == nil) != (outcome == "commit") || w.criticalAccountReserved(p.Account.Name) != (outcome == "unknown") {
				t.Fatalf("wrong settlement %v", result.err)
			}
			if outcome == "commit" {
				w.onUseItem(p.Session, incubationUsePacket(0))
				if p.Char.Inv != next.Inv || p.Char.Equip != next.Equip || !p.NextEggIncubationTick.Equal(clock.Now().Add(time.Hour)) || w.criticalAccountReserved(p.Account.Name) {
					t.Fatal("delayed egg consumed another powder")
				}
			} else if p.Char.Inv != before.Inv || p.Char.Equip != before.Equip || !p.NextEggIncubationTick.IsZero() {
				t.Fatal("unconfirmed incubation")
			}
		})
	}
}

func TestL7TimedMountPowderPostgres(t *testing.T) {
	st := final3Database(t)
	w, p, _ := useItemWorld(model.VolatileRule{Action: "refine", Consume: true, RefineMax: 9})
	clock := newFakeClock(time.Unix(1800000000, 0))
	w.clock = clock
	w.rng = fixedRNG{}
	catalog, _ := fairyDustCatalog(t)
	w.items[4200] = catalog.Items[4200]
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	p.Char.Equip[mountSlot] = model.Item{Index: 4200, UID: "44444444444444448444444444444444", ActivatedUnix: clock.Now().Unix(), ExpiresUnix: clock.Now().Add(time.Minute).Unix()}
	p.Char.Inv[0] = model.Item{Index: 100, Eff: [6]byte{effectAmount, 3}}
	p.Char.Equip[2] = model.Item{Index: 200}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	load := func() *model.Account {
		a, err := st.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := load()
	p.Account, p.Char = a, &a.Chars[p.CharSlot]
	w.indexPlayerCharacter(p)
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("session")
	}
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	before := *p.Char
	w.onUseItem(p.Session, incubationUsePacket(0))
	settleWrites(w)
	if p.Char.Equip != before.Equip || p.Char.Inv != before.Inv || w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("timed mount consumed powder")
	}
	settle := func() model.Char {
		if !w.criticalAccountReserved(p.Account.Name) {
			t.Fatal("missing write")
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		saved := load().Chars[p.CharSlot]
		w.applyCriticalCompletion(result)
		if p.Char.Equip != saved.Equip || p.Char.Inv != saved.Inv {
			t.Fatal("publication mismatch")
		}
		return saved
	}
	w.onUseItem(p.Session, l7ArmorPacket())
	settleWrites(w)
	saved := settle()
	if saved.Equip[mountSlot] != before.Equip[mountSlot] || itemStackAmount(saved.Inv[0]) != 2 || itemSanc(saved.Equip[2]) != 1 || saved.Equip[2].UID != before.Equip[2].UID {
		t.Fatal("wrong eligible charge")
	}
	clock.Advance(time.Minute)
	w.tickTimedItems(clock.Now())
	expired := settle()
	if expired.Equip[mountSlot].Index != 0 || expired.Inv != saved.Inv {
		t.Fatal("expiry changed powder or armor")
	}
}

func TestL7MountExpiryAcrossArmorWritePostgres(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w, p, _ := useItemWorld(model.VolatileRule{Action: "refine", Consume: true, RefineMax: 9})
	clock := newFakeClock(time.Unix(1800000000, 0))
	w.clock = clock
	w.rng = fixedRNG{}
	catalog, _ := fairyDustCatalog(t)
	w.items[4196] = catalog.Items[4196]
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	horse := model.Item{Index: 4196, UID: "55555555555545558555555555555555", ActivatedUnix: clock.Now().Unix(), ExpiresUnix: clock.Now().Add(2 * time.Second).Unix()}
	p.Char.Equip[mountSlot] = horse
	p.Char.Inv[0] = model.Item{Index: 100, Eff: [6]byte{effectAmount, 4}}
	p.Char.Equip[2] = model.Item{Index: 200}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	reload := func() *model.Account {
		a, err := st.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := reload()
	p.Account, p.Char = a, &a.Chars[p.CharSlot]
	w.indexPlayerCharacter(p)
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("session")
	}
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	before := *p.Char
	w.onUseItem(p.Session, incubationUsePacket(0))
	settleWrites(w)
	if w.criticalAccountReserved(p.Account.Name) || p.Char.Inv != before.Inv || p.Char.Equip != before.Equip {
		t.Fatal("mount admitted")
	}
	w.onUseItem(p.Session, l7ArmorPacket())
	if !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("armor rejected")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	clock.Advance(3 * time.Second)
	w.tickTimedItems(clock.Now())
	saved := reload().Chars[p.CharSlot]
	if p.Char.Inv != before.Inv || saved.Equip[mountSlot] != horse || itemStackAmount(saved.Inv[0]) != 3 || itemSanc(saved.Equip[2]) != 1 || saved.Equip[2].UID != before.Equip[2].UID {
		t.Fatal("incorrect armor write")
	}
	w.applyCriticalCompletion(result)
	clock.Advance(timedItemSweepInterval)
	w.tickTimedItems(clock.Now())
	if !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("missing expiration")
	}
	result = awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	fresh := reload().Chars[p.CharSlot]
	if fresh.Inv != saved.Inv || fresh.Equip[mountSlot].Index != 0 || p.Char.Equip[mountSlot] != horse {
		t.Fatal("premature or incomplete expiration")
	}
	w.applyCriticalCompletion(result)
	if p.Char.Equip != fresh.Equip || p.Char.Inv != fresh.Inv {
		t.Fatal("expiration publication mismatch")
	}
}

func l7ArmorPacket() []byte {
	pkt := useItemPacket(0, 2)
	binary.LittleEndian.PutUint32(pkt[20:], placeEquip)
	return pkt
}

func TestL7MountedArmorAndCargoPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, database := isolatedAuditProcessSchema(t, ctx)
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	w, p, _ := useItemWorld(model.VolatileRule{Action: "refine", Consume: true, RefineMax: 9})
	clock := newFakeClock(time.Unix(1800000000, 0))
	w.clock = clock
	w.rng = fixedRNG{}
	catalog, _ := fairyDustCatalog(t)
	w.items[4198] = catalog.Items[4198]
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	horse := model.Item{Index: 4198, UID: "66666666666646668666666666666666", ActivatedUnix: clock.Now().Unix(), ExpiresUnix: clock.Now().Add(time.Minute).Unix()}
	p.Char.Equip[mountSlot] = horse
	spare := horse
	spare.UID = "77777777777747778777777777777777"
	spare.ExpiresUnix += 3600
	p.Account.Cargo[1] = spare
	p.Char.Inv[0] = model.Item{Index: 100, Eff: [6]byte{effectAmount, 5}}
	p.Char.Equip[2] = model.Item{Index: 200}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	reload := func() *model.Account {
		a, err := st.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := reload()
	p.Account, p.Char = a, &a.Chars[p.CharSlot]
	claimCriticalTestPlayers(t, w, p)
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	before := *p.Char
	w.onUseItem(p.Session, incubationUsePacket(0))
	settleWrites(w)
	if w.criticalAccountReserved(p.Account.Name) || p.Char.Inv != before.Inv || p.Char.Equip != before.Equip {
		t.Fatal("mount admitted")
	}
	w.onUseItem(p.Session, l7ArmorPacket())
	if !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("equipped armor rejected")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	saved := reload().Chars[p.CharSlot]
	if p.Char.Inv != before.Inv || saved.Equip[mountSlot] != horse || itemStackAmount(saved.Inv[0]) != 4 || itemSanc(saved.Equip[2]) != 1 || saved.Equip[2].UID != before.Equip[2].UID {
		t.Fatal("incorrect armor write")
	}
	w.applyCriticalCompletion(result)
	clock.Advance(time.Minute)
	w.tickTimedItems(clock.Now())
	if !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("missing expiration")
	}
	result = awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	fresh := reload()
	ch := fresh.Chars[p.CharSlot]
	if ch.Inv != saved.Inv || ch.Equip[2] != saved.Equip[2] || ch.Equip[mountSlot].Index != 0 || p.Char.Equip[mountSlot] != horse || fresh.Cargo[1] != spare {
		t.Fatal("incorrect expiry scope")
	}
	w.applyCriticalCompletion(result)
	if p.Char.Equip != ch.Equip || p.Char.Inv != ch.Inv || p.Account.Cargo[1] != spare {
		t.Fatal("expiry publication mismatch")
	}
}
