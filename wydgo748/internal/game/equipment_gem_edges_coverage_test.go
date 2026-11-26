package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestEquipmentGemRejectsInvalidTargetContracts(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*World, *Player) (model.VolatileRule, useItemRequest)
	}{
		{name: "wrong destination type", setup: func(_ *World, _ *Player) (model.VolatileRule, useItemRequest) {
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeInv, dstPos: 1}
		}},
		{name: "reserved equipment slot", setup: func(_ *World, _ *Player) (model.VolatileRule, useItemRequest) {
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 0}
		}},
		{name: "slot outside equipment", setup: func(_ *World, _ *Player) (model.VolatileRule, useItemRequest) {
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 9}
		}},
		{name: "empty target", setup: func(_ *World, _ *Player) (model.VolatileRule, useItemRequest) {
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 1}
		}},
		{name: "catalog entry missing", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[1] = model.Item{Index: 1000}
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 1}
		}},
		{name: "blocked target", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[1] = model.Item{Index: 3500}
			w.items[3500] = model.ItemDef{Index: 3500, Pos: 2}
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 1}
		}},
		{name: "unsupported equipment position", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[1] = model.Item{Index: 1000}
			w.items[1000] = model.ItemDef{Index: 1000, Pos: 1}
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 1}
		}},
		{name: "armor below plus ten", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[1] = model.Item{Index: 1000, Eff: [6]byte{43, 9}}
			w.items[1000] = model.ItemDef{Index: 1000, Pos: 2}
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 1}
		}},
		{name: "non ancient weapon", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[6] = model.Item{Index: 2000}
			w.items[2000] = model.ItemDef{Index: 2000, Pos: 64, Grade: 4}
			return model.VolatileRule{Variant: 0}, useItemRequest{dstType: placeEquip, dstPos: 6}
		}},
		{name: "candidate index overflow", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[6] = model.Item{Index: ^uint16(0)}
			w.items[^uint16(0)] = model.ItemDef{Index: ^uint16(0), Pos: 64, Grade: 5}
			return model.VolatileRule{Variant: 3}, useItemRequest{dstType: placeEquip, dstPos: 6}
		}},
		{name: "candidate missing from catalog", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[6] = model.Item{Index: 2000}
			w.items[2000] = model.ItemDef{Index: 2000, Pos: 64, Grade: 5}
			return model.VolatileRule{Variant: 1}, useItemRequest{dstType: placeEquip, dstPos: 6}
		}},
		{name: "candidate has wrong family", setup: func(w *World, p *Player) (model.VolatileRule, useItemRequest) {
			p.Char.Equip[6] = model.Item{Index: 2000}
			w.items[2000] = model.ItemDef{Index: 2000, Pos: 64, Grade: 5}
			w.items[2001] = model.ItemDef{Index: 2001, Pos: 128, Grade: 6}
			return model.VolatileRule{Variant: 1}, useItemRequest{dstType: placeEquip, dstPos: 6}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, p, st := volatileTransformWorld()
			p.Char.Inv[0] = model.Item{Index: 3386, UID: "gem"}
			rule, request := test.setup(w, p)
			beforeTarget := p.Char.Equip
			w.useEquipmentGem(p.Session, p, &p.Char.Inv[0], 0, rule, request)
			if p.Char.Inv[0].Index != 3386 || p.Char.Equip != beforeTarget || st.saves != 0 {
				t.Fatalf("invalid gem target mutated equipment or persisted: source=%+v saves=%d", p.Char.Inv[0], st.saves)
			}
		})
	}
}
