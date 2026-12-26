package staffcontent

import (
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestBootReferencesKeepChannelAndAuthoredSlots(t *testing.T) {
	catalog := model.Catalog{Items: map[uint16]model.ItemDef{419: {Index: 419, Name: "A"}, 420: {Index: 420, Name: "B"}}}
	gen := []model.NPCGener{{Index: 1, Enabled: true, Leader: "Seller", Follower: "Seller"}, {Index: 2, Enabled: true, Leader: "Wolf", Follower: "Wolf"}}
	defs := []model.NPCDef{
		{Name: "Seller", Tipo: model.TipoNPC, Score: &model.Score{Merchant: 3}, Vende: []model.Item{{Index: 419}, {Index: 420}}},
		{Name: "Wolf", Tipo: model.TipoMonstro, Score: &model.Score{Level: 20}, Carry: []model.Item{{Index: 419}}},
		{Name: "Unused", Tipo: model.TipoMonstro, Score: &model.Score{Level: 20}, Carry: []model.Item{{Index: 420}}},
	}
	build := func() *Index {
		return Build(defs, gen, catalog, model.QuestFile{}, model.QuestZoneFile{}, [model.MaxCarry]int{}, 100, map[int]string{2: "rune_track"}, time.Unix(100, 0))
	}
	ix := build()
	ix.AttachBootChannel(1, defs, map[string]bool{"Seller": true}, build())
	defs[0].Vende[0], defs[0].Vende[1] = defs[0].Vende[1], defs[0].Vende[0]
	defs[1].Carry[0].Index = 420
	ix.AttachBootChannel(2, defs, map[string]bool{"Seller": true}, build())
	a, _ := ix.Item(419)
	if len(a.Boot) != 3 || a.SoldBy[0].Slot != 0 || a.Boot[0].Channel != 1 || a.Boot[0].Slot != 0 || a.Boot[0].Source != "referenced" || a.Boot[2].Channel != 2 || a.Boot[2].Slot != 1 {
		t.Fatalf("stock %+v", a)
	}
	wolf, _ := ix.Mob("Wolf")
	if len(wolf.Boot) != 2 || wolf.Boot[0].Source != "reserved" || wolf.Boot[0].Owners[0] != "rune_track" || wolf.Boot[1].ItemID != 420 || wolf.Drops[0].ItemID != 419 {
		t.Fatalf("drops %+v", wolf)
	}
	unused, _ := ix.Mob("Unused")
	if unused.Boot[0].Source != "unreferenced" {
		t.Fatal(unused)
	}
}
