package game

import (
	"testing"
	"wydgo/internal/model"
)

func TestRemA6KingWithForeignCape(t *testing.T) {
	w, p, backend, queue, release := criticalCelestialQueueFixture(t, 399)
	prepareKingIdealRecipe(p)
	p.Char.Equip[model.CapeSlot].Index = 3192
	wantCape := p.Char.Equip[model.CapeSlot]
	p.Char.Inv[20] = model.Item{Index: 5337}
	king := remA2RegisterKing(w, p, 1147, "King_Harabard", 15)
	w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})
	proposal := awaitCriticalWrite(t, backend.entered)
	proposed := proposal.accounts[0].Chars[p.CharSlot]
	if countInventoryItem(&proposed, idealStoneItem) != 1 ||
		countInventoryItem(&proposed, 5334) != 0 || countInventoryItem(&proposed, 5335) != 0 ||
		countInventoryItem(&proposed, 5336) != 0 || countInventoryItem(&proposed, 5337) != 1 ||
		proposed.Equip[model.CapeSlot] != wantCape {
		t.Fatal("proposed Ideal Stone write left unexpected inventory or cape")
	}
	settleCriticalCelestialWrite(t, w, queue, release)
	if countInventoryItem(p.Char, idealStoneItem) != 1 ||
		countInventoryItem(p.Char, 5334) != 0 || countInventoryItem(p.Char, 5335) != 0 ||
		countInventoryItem(p.Char, 5336) != 0 || countInventoryItem(p.Char, 5337) != 1 ||
		p.Char.Equip[10].Index != 0 || p.Char.Equip[sefirotSlot].Index != 0 ||
		p.Char.Equip[model.CapeSlot] != wantCape || len(backend.entered) != 0 {
		t.Fatal("committed Ideal Stone write left unexpected inventory, cape, or extra writes")
	}
}

func TestRemA6CarryChain(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.items[mysteriousStoneItem] = model.ItemDef{Index: mysteriousStoneItem}
	lac := model.Item{Index: 413, UID: "carry-413", Eff: [6]byte{7, 8, 61, 21, 9, 4}}
	p.Char.Inv[15] = lac
	for _, slots := range [][2]int8{{0, 1}, {2, 3}} {
		p.Char.Inv[slots[0]], p.Char.Inv[slots[1]] = model.Item{Index: 5113}, model.Item{Index: 5119}
		req := combineRequest{Pos: [combineSlots]int8{slots[0], slots[1], 15}}
		req.Items[0], req.Items[1], req.Items[2] = p.Char.Inv[slots[0]], p.Char.Inv[slots[1]], p.Char.Inv[15]
		if !w.applyEhreMysteriousStone(p, req, map[int]struct{}{}) {
			t.Fatalf("applyEhreMysteriousStone failed for slots %v", slots)
		}
	}
	for _, slot := range []int{0, 2} {
		if out := p.Char.Inv[slot]; out.Index != mysteriousStoneItem || itemStackAmount(out) != 10 {
			t.Fatalf("slot %d unexpected output: %+v qty=%d", slot, out, itemStackAmount(out))
		}
	}
	wantEff := [6]byte{7, 8, 61, 1, 9, 4}
	if rem := p.Char.Inv[15]; rem.Index != 413 || rem.UID != lac.UID || rem.Eff != wantEff || itemStackAmount(rem) != 1 {
		t.Fatalf("unexpected remainder: %+v", rem)
	}
}
