package game

import (
	"testing"

	"wydgo/internal/model"
)

// A sapphire pack pays ten sapphires for each slot. Its catalog quantity must
// not let a player split one pack into ten, or merge two packs into one.
func TestSapphirePackIsNeverAStack(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	w, p, st := handlerTestWorld(t)
	w.items = catalog.Items
	pack := model.Item{Index: model.SapphirePack}
	if err := seedShopItemAmount(&pack, w.items[model.SapphirePack]); err != nil {
		t.Fatal(err)
	}
	pack, err := materializeItem(pack)
	if err != nil || itemStackAmount(pack) != 10 {
		t.Fatalf("shop pack: %+v %v", pack, err)
	}
	p.Char.Inv = [model.MaxCarry]model.Item{5: pack}
	before := sapphireCount(p.Char)
	w.onSplitItem(p.Session, splitItemPacket(5, model.SapphirePack, 1))
	settleWrites(w)
	if got := sapphireCount(p.Char); st.saves != 0 || got != before {
		t.Errorf("a split changed %d sapphires into %d", before, got)
	}

	other := pack
	other.UID = "22222222222242228222222222222222"
	if _, _, ok := w.mergeInventoryStackItems(pack, other); ok {
		t.Error("two packs became one")
	}
	unmarked := model.Item{Index: model.SapphirePack, UID: other.UID}
	if _, _, ok := w.mergeInventoryStackItems(model.Item{Index: model.SapphirePack, UID: pack.UID}, unmarked); ok {
		t.Error("two unmarked packs became one")
	}

	var req combineRequest
	req.Items[0], req.Pos[0] = pack, 5
	p.Char.Inv[5] = pack
	consumeCombineItems(p.Char, req, 0, 0, map[int]struct{}{})
	if p.Char.Inv[5].Index != 0 {
		t.Errorf("a recipe left a pack that still pays ten sapphires: %+v", p.Char.Inv[5])
	}
}
