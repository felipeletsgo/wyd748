package game

import (
	"testing"
	"wydgo/internal/model"
)

func TestRemA3LacMetaDebit(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	if w.items == nil {
		w.items = map[uint16]model.ItemDef{}
	}
	w.items[mysteriousStoneItem] = model.ItemDef{Index: mysteriousStoneItem}
	lac := model.Item{Index: 413, UID: "9001", Eff: [6]uint8{7, 3, 8, 4, 61, 11}}
	dup := model.Item{Index: 413, UID: "9001", Eff: [6]uint8{61, 10, 8, 4, 61, 1}}
	if _, _, ok := debitEhreLacPowder(dup); ok {
		t.Fatalf("duplicate EF_AMOUNT should fail")
	}
	if _, _, ok := debitEhreLacPowder(model.Item{Index: 412, Eff: lac.Eff}); ok {
		t.Fatalf("wrong index should fail")
	}
	if _, _, ok := debitEhreLacPowder(model.Item{Index: 413, Eff: [6]uint8{7, 3, 8, 4, 61, 9}}); ok {
		t.Fatalf("short stack should fail")
	}
	req := combineRequest{Pos: [combineSlots]int8{4, 6, 9}}
	req.Items[0], req.Items[1], req.Items[2] = model.Item{Index: 5113}, model.Item{Index: 5119}, dup
	p.Char.Inv[4], p.Char.Inv[6], p.Char.Inv[9] = req.Items[0], req.Items[1], req.Items[2]
	if w.applyEhreMysteriousStone(p, req, map[int]struct{}{}) {
		t.Fatalf("applyEhreMysteriousStone accepted duplicate EF_AMOUNT")
	}
	req.Items[2], p.Char.Inv[9] = lac, lac
	if !w.applyEhreMysteriousStone(p, req, map[int]struct{}{}) {
		t.Fatalf("applyEhreMysteriousStone failed on valid stack")
	}
	wantEffects := [6]uint8{7, 3, 8, 4, 61, 1}
	if rem := p.Char.Inv[9]; rem.Index != 413 || rem.UID != lac.UID || rem.Eff != wantEffects || itemStackAmount(rem) != 1 {
		t.Fatalf("unexpected remainder: %+v", rem)
	}
	if out := p.Char.Inv[4]; out.Index != mysteriousStoneItem || itemStackAmount(out) != ehreMysteriousStoneLacCost {
		t.Fatalf("unexpected output: %+v qty=%d", out, itemStackAmount(out))
	}
}
