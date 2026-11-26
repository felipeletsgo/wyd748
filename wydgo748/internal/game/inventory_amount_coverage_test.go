package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestSetExactItemAmountRejectsInvalidStacks(t *testing.T) {
	if setExactItemAmount(nil, 1) {
		t.Fatal("nil item accepted an amount")
	}

	tests := []struct {
		name   string
		item   model.Item
		amount uint32
	}{
		{name: "zero amount", item: model.Item{Eff: [6]byte{effectAmount, 4}}, amount: 0},
		{name: "amount over byte range", item: model.Item{Eff: [6]byte{effectAmount, 4}}, amount: 256},
		{name: "not a stack", item: model.Item{Eff: [6]byte{2, 4}}, amount: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := test.item
			if setExactItemAmount(&test.item, test.amount) || test.item != before {
				t.Fatalf("invalid stack update changed item: got %+v, want %+v", test.item, before)
			}
		})
	}
}

func TestSetExactItemAmountUpdatesEachSupportedEffectSlot(t *testing.T) {
	names := []string{"first effect", "second effect", "third effect"}
	for effect := 0; effect < 3; effect++ {
		t.Run(names[effect], func(t *testing.T) {
			item := model.Item{Eff: [6]byte{1, 11, 2, 22, 3, 33}}
			item.Eff[effect*2] = effectAmount
			want := item
			want.Eff[effect*2+1] = 255
			if !setExactItemAmount(&item, 255) {
				t.Fatal("valid stack amount was rejected")
			}
			if item != want {
				t.Fatalf("amount update = %+v, want %+v", item, want)
			}
		})
	}
}
