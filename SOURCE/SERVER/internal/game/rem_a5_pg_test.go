package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRemA5MixedPostgres(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w := newZoneTestWorld()
	catalog, _ := fairyDustCatalog(t)
	w.items = catalog.Items
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	p.Account.Name, p.Account.PasswordHash, p.Char.Name = "rem5_pg", "test-only", "RemFive"
	p.Char.Equip[6] = model.Item{Index: 847, Eff: [6]byte{43, 9, 60, 24}}
	p.Char.Inv[0], p.Char.Inv[1] = model.Item{Index: 419, Eff: [6]byte{61, 27}}, model.Item{Index: 412}
	p.Char.Inv[2], p.Char.Inv[3] = model.Item{Index: 420, Eff: [6]byte{61, 30}}, model.Item{Index: 413}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	acc, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	ch := &acc.Chars[0]
	zeroUID, origWeapon, uid412, uid413 := model.Item{}.UID, ch.Equip[6], ch.Inv[1].UID, ch.Inv[3].UID
	if origWeapon.UID == zeroUID || uid412 == zeroUID || uid413 == zeroUID {
		t.Fatalf("missing UIDs: weapon=%v inv1=%v inv3=%v", origWeapon.UID, uid412, uid413)
	}
	w.refineQuestReward(ch, &model.QuestRefine{Slot: -1, Sanc: 6})
	if !planJeffiConversions(&ch.Inv, [][3]uint16{{419, 412, 10}, {420, 413, 10}}) {
		t.Fatal("planJeffiConversions returned false")
	}
	if err := st.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	reloaded, err := st.LoadAccount(acc.Name)
	if err != nil {
		t.Fatal(err)
	}
	fresh := &reloaded.Chars[0]
	if fresh.Inv[1].UID != uid412 || fresh.Inv[3].UID != uid413 {
		t.Fatalf("UIDs changed: got (%v,%v) want (%v,%v)", fresh.Inv[1].UID, fresh.Inv[3].UID, uid412, uid413)
	}
	if a1, a3 := itemStackAmount(fresh.Inv[1]), itemStackAmount(fresh.Inv[3]); a1 != 3 || a3 != 4 {
		t.Fatalf("stack amounts = (%d,%d), want (3,4)", a1, a3)
	}
	if fresh.Equip[6] != origWeapon {
		t.Fatalf("slot 6 changed: got %+v, want %+v", fresh.Equip[6], origWeapon)
	}
	if got := countCarryItem(&fresh.Inv, 419); got != 7 {
		t.Fatalf("countCarryItem(419) = %d, want 7", got)
	}
}
