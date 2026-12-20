package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRemL2LedgerRotation(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	p.Account.Name, p.Account.PasswordHash, p.Char.Name = "rem_l2_pg", "test-only", "RemL2Rot"
	ids := [5]uint16{412, 413, 419, 420, 411}
	for i, id := range ids {
		p.Char.Inv[i] = model.Item{Index: id, Eff: [6]byte{61, byte(i + 2)}}
	}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	acc, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	ch := &acc.Chars[0]
	zeroUID := model.Item{}.UID
	var orig [5]model.Item
	for i, id := range ids {
		orig[i] = ch.Inv[i]
		wantEff := [6]byte{61, byte(i + 2)}
		if orig[i].UID == zeroUID || orig[i].Index != id || orig[i].Eff != wantEff {
			t.Fatalf("loaded Inv[%d] = %+v, want nonzero UID, Index=%d, Eff=%v", i, orig[i], id, wantEff)
		}
	}
	for i := range ids {
		ch.Inv[(i+1)%len(ids)] = orig[i]
	}
	ch.ArchMortalUID = "00000000-0000-4000-8000-000000000035"
	if err := st.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	reloaded, err := st.LoadAccount(acc.Name)
	if err != nil {
		t.Fatal(err)
	}
	fresh := &reloaded.Chars[0]
	for i, want := range orig {
		dst := (i + 1) % len(ids)
		got := fresh.Inv[dst]
		if got.UID != want.UID || got.Index != want.Index || got.Eff != want.Eff {
			t.Fatalf("rotated Inv[%d] = %+v, want %+v", dst, got, want)
		}
	}
	if fresh.ArchMortalUID != "" {
		t.Fatalf("ArchMortalUID = %q, want empty", fresh.ArchMortalUID)
	}
}
