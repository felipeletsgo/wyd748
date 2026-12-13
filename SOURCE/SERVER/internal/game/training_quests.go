package game

import "wydgo/internal/model"

func isQuestWeapon(def model.ItemDef) bool {
	return def.Pos&(1<<6) != 0 && staticAbility(def, "EF_WTYPE") != 0
}

func (w *World) isTrainingWeapon(index uint16) bool {
	def := w.items[index]
	if index == 0 || !isQuestWeapon(def) || staticAbility(def, "EF_ITEMLEVEL") != 1 {
		return false
	}
	for i := range w.charTemplates {
		if w.charTemplates[i].Equip.Arma.Index == index {
			return true
		}
	}
	if galford := w.npcDefByName("Galford"); galford != nil {
		for _, stock := range galford.Vende {
			if stock.Index == index {
				return true
			}
		}
	}
	return false
}

func (w *World) refineQuestWeapon(item *model.Item, reward *model.QuestRefine) string {
	if !w.isTrainingWeapon(item.Index) {
		return "_WG_Trainer_Requires_Starter_Weapon"
	}
	if itemSanc(*item) > reward.Sanc {
		return "_WG_Trainer_Weapon_Above_Limit"
	}
	proposed := *item
	if !setItemSanc(&proposed, reward.Sanc) {
		return "_WG_Trainer_Weapon_No_Bonus_Space"
	}

	// Base magic takes precedence over physical damage, even on polearms.
	effect, value := byte(2), reward.DamageAdd // EF_DAMAGE
	if staticAbility(w.items[item.Index], "EF_MAGIC") > 0 {
		effect, value = 60, reward.MagicAdd // EF_MAGIC
	}
	slot := -1
	for i := 0; i < len(proposed.Eff); i += 2 {
		if proposed.Eff[i] == effect {
			// Never stack this reward with an existing bonus of the same type.
			proposed.Eff[i+1] = max(proposed.Eff[i+1], value)
			*item = proposed
			return ""
		}
		if proposed.Eff[i] == 0 && slot < 0 {
			slot = i
		}
	}
	if slot < 0 {
		return "_WG_Trainer_Weapon_No_Bonus_Space"
	}
	proposed.Eff[slot], proposed.Eff[slot+1] = effect, value
	*item = proposed
	return ""
}

func exchangeQuestWeapon(ch *model.Char, exchange map[uint16]uint16) string {
	item := ch.Equip[6]
	target := exchange[item.Index]
	if target == 0 || itemSanc(item) != 6 {
		return "_WG_Unicorn_Requires_Starter_Weapon"
	}
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		if ch.Inv[slot].Index != 0 {
			continue
		}
		// Put the replacement in Carry because its requirements can be higher.
		// Preserve the instance effects and any account binding on the weapon.
		item.Index = target
		ch.Inv[slot], ch.Equip[6] = item, model.Item{}
		return ""
	}
	return "_WG_Inventory_Full_3"
}
