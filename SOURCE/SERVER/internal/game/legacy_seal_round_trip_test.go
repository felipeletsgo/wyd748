package game

import (
	"bytes"
	"reflect"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestLegacySealRecoveryThenExtractionPostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	copyStore, copyConn := newIsolatedAccountStoreWithConn(t)
	ctx := t.Context()
	w, p, seal := celestialExtractionFixture(t)
	w.unindexPlayerCharacter(p)
	p.Account.Cargo[0] = model.Item{Index: 412}
	p.Account.CargoGold = 100
	capsule := &p.Account.CelestialCapsules[0]
	capsule.Character.Gold = 777
	capsule.Character.Equip[0] = model.Item{Index: 17}
	capsule.Character.Equip[model.CapeSlot] = model.Item{Index: 3191}
	capsule.Character.Inv[5] = model.Item{Index: 3314, Eff: [6]byte{61, 2, 111, 1}}
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	load := func(st *store.PostgresStore) *model.Account {
		t.Helper()
		account, err := st.LoadAccount(p.Account.Name)
		if err != nil || account == nil {
			t.Fatalf("load account: %v", err)
		}
		return account
	}
	before := load(pg)
	if err := copyStore.CreateAccount(accountStateSnapshot(before)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(load(copyStore), before) {
		t.Fatal("the test requires an identical account in the second schema")
	}
	asset := before.CelestialCapsules[0].Character.Inv[5]
	original := before.CelestialCapsules[0].Character
	preview, err := store.RecoverLegacySeal(ctx, conn, before.Name, capsule.ID, "")
	if err != nil || preview.Items != 1 || preview.Gold != 777 {
		t.Fatalf("recoverable legacy assets: %+v, %v", preview, err)
	}
	if _, err := store.RecoverLegacySeal(ctx, copyConn, before.Name, capsule.ID, preview.Digest); err == nil {
		t.Fatal("a preview on the original schema authorized recovery on its copy")
	}
	if !reflect.DeepEqual(load(copyStore), before) {
		t.Fatal("the rejected recovery changed the copied account")
	}
	if _, err := store.RecoverLegacySeal(ctx, conn, before.Name, capsule.ID, preview.Digest); err != nil {
		t.Fatal(err)
	}

	w.store = pg
	p.Account = load(pg)
	p.Char = &p.Account.Chars[p.CharSlot]
	claimCriticalTestPlayers(t, w, p)
	queue := newCriticalTestQueue(t, pg, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	recoveredCargo := p.Account.Cargo
	if recoveredCargo[0] != before.Cargo[0] || recoveredCargo[1] != asset || p.Account.CargoGold != 877 {
		t.Fatal("recovery did not return the original item and gold to Cargo")
	}
	selection := inboundPacket(wire.OpSealSelectionV1, 28)
	selection[12], selection[16] = 1, 77
	wire.PutItem(selection, 20, seal)
	w.handle(command{s: p.Session, pkt: selection})
	reply := nextPacket(t, p)
	if len(reply) != 36 || wire.ParseHeader(reply).Type != wire.OpSealSelectionV1 || !bytes.Equal(reply[12:28], selection[12:]) {
		t.Fatal("recovered seal could not be selected through the current contract")
	}
	extract := inboundPacket(wire.OpSealExtractV1, 60)
	copy(extract[12:52], putoutSealPacket(placeInv, 0, 2100, 2100, "RecoveredOne")[12:])
	copy(extract[52:], reply[28:])
	w.handle(command{s: p.Session, pkt: extract})
	w.handle(command{s: p.Session, pkt: extract})
	if len(queue.pending) != 1 {
		t.Fatal("extraction request and replay must submit exactly one write")
	}
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	if !p.InWorld || len(p.Account.CelestialCapsules) != 1 || p.Char.Inv[0] != seal {
		t.Fatal("extraction changed the live account before World acknowledgement")
	}
	saved := load(pg)
	if len(saved.Chars) != 2 || len(saved.CelestialCapsules) != 0 || saved.Chars[0].Inv[0].Index != 0 ||
		saved.Cargo != recoveredCargo || saved.CargoGold != 877 {
		t.Fatal("extraction consumed the wrong seal or changed the recovered assets")
	}
	created := saved.Chars[1]
	if created.Name != "RecoveredOne" || created.UID == original.UID || created.UID == "" || created.Gold != 0 ||
		created.Equip[0] != original.Equip[0] || created.Equip[model.CapeSlot] != original.Equip[model.CapeSlot] {
		t.Fatal("extraction changed the retained face or cape or reused the old identity")
	}
	w.applyCriticalCompletion(result)
	if p.InWorld || p.Account.Chars[1].UID != created.UID || len(queue.pending) != 0 {
		t.Fatal("acknowledgement did not publish the recovered character once")
	}
	var itemCount int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM item_instances WHERE uid=$1::text::uuid AND location='cargo[1]'`, asset.UID).Scan(&itemCount); err != nil || itemCount != 1 {
		t.Fatalf("recovered item ledger lost its original identity: %d, %v", itemCount, err)
	}
}
