package account

import "wydgo/internal/model"

const starterStackAmount = 61 // EF_AMOUNT

var starterItems = [...]model.Item{
	{Index: 3980}, // The three-day Shire Horse uses its catalog binding.
	{Index: 3314, Eff: [6]byte{starterStackAmount, 5, model.EffectNoTrade, 1}},
	{Index: 3915, Eff: [6]byte{model.EffectNoTrade, 1, model.EffectWDay, 1}},
}

func fillStarterCargo(acc *model.Account) error {
	for slot, item := range starterItems {
		uid, err := model.NewItemUID()
		if err != nil {
			return err
		}
		item.UID = uid
		acc.Cargo[slot] = item
	}
	return nil
}

// ValidStarterCargo recognizes the server-issued cargo in a registration payload.
func ValidStarterCargo(cargo *[model.MaxCargo]model.Item) bool {
	for slot, expected := range starterItems {
		item := cargo[slot]
		uid, err := model.NormalizeItemUID(item.UID)
		if err != nil || uid == "" || uid != item.UID {
			return false
		}
		item.UID = ""
		if item != expected {
			return false
		}
	}
	for _, item := range cargo[len(starterItems):] {
		if item != (model.Item{}) {
			return false
		}
	}
	return true
}
