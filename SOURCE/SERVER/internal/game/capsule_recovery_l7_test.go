package game

import (
	"path/filepath"
	"reflect"
	"testing"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL7CapsuleCustody(t *testing.T) {
	catalog, err := lang.Load(filepath.Join("..", "..", lang.DefaultDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*model.Char)
	}{
		{"gold", func(ch *model.Char) { ch.Gold = 1 }},
		{"gear", func(ch *model.Char) { ch.Equip[4] = model.Item{Index: 200, UID: "gear"} }},
		{"hidden", func(ch *model.Char) { ch.Inv[model.PlayerCarrySlots] = model.Item{Index: 413, UID: "hidden"} }},
		{"carry", func(ch *model.Char) { ch.Inv[62] = model.Item{Index: 412, UID: "powder"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, a, b, _, _, q, _ := criticalTradeFixture(t, 0, 1, "b")
			w.messages, w.language = catalog, lang.Portuguese
			tc.mutate(&b.Account.CelestialCapsules[0].Character)
			beforeA, beforeB := accountStateSnapshot(a.Account), accountStateSnapshot(b.Account)
			err := w.validateTradeCapsules(b.Account, b.Trade.Items)
			if err == nil || w.trFor(b, err.Error()) != w.msgFor(b, "_WG_Spirits_Seal_Recovery_Required") {
				t.Fatal("missing localized custody refusal")
			}
			w.commitTrade(a, b)
			if a.Trade != nil || b.Trade != nil || len(q.pending) != 0 || !reflect.DeepEqual(beforeA, accountStateSnapshot(a.Account)) || !reflect.DeepEqual(beforeB, accountStateSnapshot(b.Account)) {
				t.Fatal("legacy trade changed ownership or payment")
			}
			for _, language := range []lang.Language{lang.English, lang.Portuguese} {
				world, p, _ := celestialExtractionFixture(t)
				world.messages, world.language = catalog, language
				tc.mutate(&p.Account.CelestialCapsules[0].Character)
				before := accountStateSnapshot(p.Account)
				world.onPutoutSeal(p.Session, putoutSealPacket(placeInv, 0, 2100, 2100, "Held"))
				if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || world.store.(*craftStore).saves != 0 {
					t.Fatal("legacy extraction changed account")
				}
				assertCriticalPickupPacket(t, p, wire.MessagePanel(world.msgFor(p, "_WG_Spirits_Seal_Recovery_Required")))
			}
		})
	}
}

func TestL7SealUniqueness(t *testing.T) {
	w, p, seal := celestialExtractionFixture(t)
	p.Account.Cargo[7] = seal
	before := accountStateSnapshot(p.Account)
	w.onPutoutSeal(p.Session, putoutSealPacket(placeInv, 0, 2100, 2100, "Unique"))
	if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || w.store.(*craftStore).saves != 0 {
		t.Fatal("duplicate seal extracted")
	}
	p.Account.Cargo[7] = model.Item{}
	w.onPutoutSeal(p.Session, putoutSealPacket(placeInv, 0, 2100, 2100, "Unique"))
	if len(p.Account.CelestialCapsules) != 0 || p.Account.Chars[0].Inv[0].Index != 0 || len(p.Account.Chars) != 2 || p.Account.Chars[1].Name != "Unique" {
		t.Fatal("single owned seal failed")
	}
}

func TestL7SealBeforeAdmission(t *testing.T) {
	catalog, err := lang.Load(filepath.Join("..", "..", lang.DefaultDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []lang.Language{lang.English, lang.Portuguese} {
		w, p, _, q, _ := criticalCelestialQueueFixture(t, 399)
		w.messages, w.language = catalog, language
		p.Char.Evolution = "celestial"
		p.Char.Inv[0] = model.Item{Index: model.CelestialSealItem, UID: "empty"}
		for step := 0; step < 3; step++ {
			p.Char.Gold = 0
			p.Char.Inv[62], p.Char.Equip[8] = model.Item{}, model.Item{}
			switch step {
			case 0:
				p.Char.Gold = 1
			case 1:
				p.Char.Inv[62] = model.Item{Index: 413, UID: "stored"}
			case 2:
				p.Char.Equip[8] = model.Item{Index: 200, UID: "gear"}
			}
			before := accountStateSnapshot(p.Account)
			w.useCelestialCapsule(p.Session, p, &p.Char.Inv[0], 0)
			if len(q.pending) != 0 || !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) {
				t.Fatal("occupied seal mutated account")
			}
			assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 0, p.Char.Inv[0]))
			assertCriticalPickupPacket(t, p, wire.MessagePanel(w.msgFor(p, "_WG_Move_Items_Gold_To_Cargo")))
		}
	}
}

func TestL7SealSaleAndExtractionPostgres(t *testing.T) {
	st := final3Database(t)
	a, _ := networkedTestPlayer(1, "L7Seller", 2100, 2100)
	b, _ := networkedTestPlayer(2, "L7Buyer", 2101, 2100)
	w, _ := economyWorld(a, b)
	w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
	w.charSpawn = model.CharacterSpawn{X: 2100, Y: 2100}
	w.charNames = map[string]struct{}{"l7seller": {}, "l7buyer": {}}
	seal := tradeCapsuleFixture(t, a, 7, 5)
	capsule := &a.Account.CelestialCapsules[0]
	capsule.Character.Name = "OldCel"
	capsule.Character.Equip[0] = model.Item{Index: 17}
	capsule.Character.Equip[model.CapeSlot] = model.Item{Index: 3191}
	uid := capsule.SourceUID
	a.Char.Gold, b.Char.Gold = 100, 800
	load := func(p *Player) *model.Account {
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return acc
	}
	for _, p := range []*Player{a, b} {
		w.unindexPlayerCharacter(p)
		p.Char.UID = ""
		if err := st.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		acc := load(p)
		p.Account, p.Char = acc, &acc.Chars[p.CharSlot]
	}
	claimCriticalTestPlayers(t, w, a, b)
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	confirmedCapsuleTrade(a, b, seal, 5)
	b.Trade.Gold = 325
	w.commitTrade(a, b)
	receive := func() criticalPersistenceResult {
		if len(q.pending) != 1 {
			t.Fatalf("expected single transaction, pending=%d", len(q.pending))
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		return result
	}
	result := receive()
	seller, buyer := load(a), load(b)
	if seller.Chars[0].Gold != 425 || buyer.Chars[0].Gold != 475 || seller.Chars[0].Inv[5].Index != 0 || len(seller.CelestialCapsules) != 0 || len(buyer.CelestialCapsules) != 1 || buyer.CelestialCapsules[0].SourceUID != uid || !accountOwnsCapsuleSeal(buyer, &buyer.CelestialCapsules[0]) || a.Char.Inv[5] != seal || b.Char.Gold != 800 {
		t.Fatal("sale receipt or premature publication")
	}
	w.applyCriticalCompletion(result)
	if a.Char.Gold != 425 || b.Char.Gold != 475 || a.Trade != nil || b.Trade != nil {
		t.Fatal("sale publication")
	}
	slot := -1
	for i, it := range b.Char.Inv {
		if it.UID == seal.UID {
			slot = i
		}
	}
	if slot < 0 {
		t.Fatal("seal lost")
	}
	w.onPutoutSeal(b.Session, putoutSealPacket(placeInv, uint32(slot), 2101, 2100, "RebornSeven"))
	result = receive()
	final := load(b)
	restored := final.Chars[1]
	if restored.Name != "RebornSeven" || restored.UID == "" || restored.UID == uid || restored.Gold != 0 || restored.Equip[0].Index != 17 || restored.Equip[model.CapeSlot].Index != 3191 || restored.ArchMortalUID != "" || len(final.CelestialCapsules) != 0 || final.Chars[0].Inv[slot].Index != 0 || final.Chars[0].Gold != 475 || b.Char.Inv[slot].UID != seal.UID {
		t.Fatal("invalid extraction receipt")
	}
	w.applyCriticalCompletion(result)
	if b.InWorld || len(b.Account.CelestialCapsules) != 0 || b.Account.Chars[1].UID != restored.UID || a.Char.Gold != 425 {
		t.Fatal("extraction publication")
	}
}

func TestL7SelectionCustodyPostgres(t *testing.T) {
	st := final3Database(t)
	w, p, seal := celestialExtractionFixture(t)
	w.unindexPlayerCharacter(p)
	capsule := &p.Account.CelestialCapsules[0]
	capsule.Character.Equip[0] = model.Item{Index: 17}
	capsule.Character.Equip[model.CapeSlot] = model.Item{Index: 3191}
	capsule.Character.ArchMortalLevel = 327
	capsule.Character.ArchMortalUID = p.Char.UID
	source := capsule.SourceUID
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	load := func() *model.Account {
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		return acc
	}
	initial := load()
	p.Account, p.Char = initial, &initial.Chars[p.CharSlot]
	claimCriticalTestPlayers(t, w, p)
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	if ch := p.Account.CelestialCapsules[0].Character; ch.ArchMortalUID != "" || ch.ArchMortalLevel != 327 {
		t.Fatal("stale origin retained or level lost")
	}
	selectPacket := inboundPacket(wire.OpSealSelectionV1, 28)
	selectPacket[12], selectPacket[16] = 1, 44
	wire.PutItem(selectPacket, 20, seal)
	send := func(pkt []byte) { w.handle(command{s: p.Session, pkt: pkt}) }
	refuse := func() {
		send(selectPacket)
		if p.sealSelection.token != 0 || len(q.pending) != 0 {
			t.Fatal("unauthorized selection")
		}
		if _, ok := p.Session.DequeuePacketForTest(); !ok {
			t.Fatal("missing refusal")
		}
	}
	p.Char.Inv[0].UID = "other"
	refuse()
	p.Char.Inv[0] = seal
	p.Account.Cargo[2] = seal
	refuse()
	p.Account.Cargo[2] = model.Item{}
	p.Account.CelestialCapsules[0].Character.Gold = 100
	refuse()
	p.Account.CelestialCapsules[0].Character.Gold = 0
	selectValid := func() []byte {
		send(selectPacket)
		reply, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(reply) || len(reply) != 36 {
			t.Fatal("selection response")
		}
		pkt := inboundPacket(wire.OpSealExtractV1, 60)
		copy(pkt[12:52], putoutSealPacket(placeInv, 0, 2100, 2100, "OriginFree")[12:])
		copy(pkt[52:], reply[28:])
		return pkt
	}
	delayed := selectValid()
	p.Account.Cargo[2] = seal
	send(delayed)
	if len(q.pending) != 0 || p.sealSelection.token != 0 {
		t.Fatal("stale ownership accepted")
	}
	p.Session.DequeuePacketForTest()
	p.Account.Cargo[2] = model.Item{}
	send(selectValid())
	if len(q.pending) != 1 {
		t.Fatal("no extraction submitted")
	}
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	saved := load()
	ch := saved.Chars[1]
	if len(saved.CelestialCapsules) != 0 || saved.Chars[0].Inv[0].Index != 0 || ch.Name != "OriginFree" || ch.UID == "" || ch.UID == source || ch.ArchMortalUID != "" || ch.ArchMortalLevel != 327 || ch.Equip[0].Index != 17 || ch.Equip[model.CapeSlot].Index != 3191 || p.Char.Inv[0] != seal {
		t.Fatal("wrong extraction receipt")
	}
	w.applyCriticalCompletion(result)
	if p.InWorld || len(p.Account.CelestialCapsules) != 0 || p.Account.Chars[1].UID != ch.UID {
		t.Fatal("wrong live publication")
	}
}
