package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func nonCriticalGroundPickupFixture(t *testing.T, item model.Item) (*World, *Player, *GroundItem, *craftStore) {
	t.Helper()
	w, p, backend := handlerTestWorld(t)
	ground := &GroundItem{ID: 10001, Item: item, X: p.X, Y: p.Y, Expire: time.Now().Add(time.Minute)}
	w.registerGroundItem(ground)
	settleWrites(w)
	return w, p, ground, backend
}

func TestGroundCurrencyPickupCommitsOrRollsBack(t *testing.T) {
	for _, tc := range []struct {
		name       string
		gold       uint32
		value      uint32
		saveErr    error
		wantGold   uint32
		wantSaved  int
		wantGround bool
	}{
		{name: "commit", gold: 100, value: 400, wantGold: 500, wantSaved: 1},
		{name: "save failure", gold: 100, value: 400, saveErr: errors.New("disk full"), wantGold: 100, wantSaved: 1, wantGround: true},
		{name: "zero value", gold: 100, value: 0, wantGold: 100, wantGround: true},
		{name: "overflow", gold: maxCharacterGold - 100, value: 101, wantGold: maxCharacterGold - 100, wantGround: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, ground, backend := nonCriticalGroundPickupFixture(t, model.Item{Index: 454})
			w.items[454] = model.ItemDef{Index: 454, Price: tc.value}
			w.volatiles = model.VolatileCatalog{
				Items:     map[uint16]model.VolatileRule{454: {Action: "ground_gold", ValueSource: "price"}},
				ItemCodes: map[uint16]int{454: 1},
			}
			p.Char.Gold = tc.gold
			for slot := range model.PlayerCarrySlots {
				p.Char.Inv[slot] = model.Item{Index: 201}
			}
			beforeInv := p.Char.Inv
			backend.err = tc.saveErr

			w.onGetItem(p.Session, criticalPickupRequest(ground.ID, 0))
			settleWrites(w)

			if p.Char.Inv != beforeInv {
				t.Fatal("currency pickup changed the full inventory")
			}
			if p.Char.Gold != tc.wantGold || backend.saves != tc.wantSaved {
				t.Fatalf("gold=%d saves=%d, want gold=%d saves=%d", p.Char.Gold, backend.saves, tc.wantGold, tc.wantSaved)
			}
			if _, exists := w.groundItems[ground.ID]; exists != tc.wantGround {
				t.Fatalf("ground item exists=%t, want %t", exists, tc.wantGround)
			}
		})
	}
}

func TestGroundPickupRejectsFullInventoryWithoutMutation(t *testing.T) {
	w, p, ground, backend := nonCriticalGroundPickupFixture(t, model.Item{Index: 412, UID: "11111111111141118111111111111111"})
	for slot := range model.PlayerCarrySlots {
		p.Char.Inv[slot] = model.Item{Index: uint16(500 + slot)}
	}
	before := p.Char.Inv

	w.onGetItem(p.Session, criticalPickupRequest(ground.ID, 7))

	if p.Char.Inv != before || backend.saves != 0 || w.groundItems[ground.ID] != ground {
		t.Fatal("full inventory pickup changed the account, saved state, or removed ground loot")
	}
}
