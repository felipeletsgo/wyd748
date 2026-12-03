package game

import "wydgo/internal/model"

// receiveLoot stages Gold Fairy merges until the full stack can fit. A
// rejected placement leaves the inventory unchanged for ground fallback.
func (w *World) receiveLoot(ch *model.Char, item model.Item, requested int) ([]int, bool) {
	if item.Index == 0 {
		return nil, true
	}
	carry := ch.Inv[:model.PlayerCarrySlots]
	if ch.Equip[fairySlot].Index != goldFairyIndex || w.activeFairyBonus(ch) == (fairyBonus{}) || !w.isStackableItem(item.Index) {
		slot := placeReceivedLoot(carry, item, requested)
		if slot < 0 {
			return nil, false
		}
		return []int{slot}, true
	}

	var staged [model.PlayerCarrySlots]model.Item
	copy(staged[:], carry)
	rule, _, hasRule := w.volatiles.Rule(item.Index)
	// Only powders, eligible quest loot, and catalog packs group without an existing amount.
	allowsUnmarked := item.Index == 412 || item.Index == 413 || hasRule && rule.Action == "quest_reward" && rule.Consume ||
		itemAbility(model.Item{}, w.items[item.Index], "EF_AMOUNT") > 0
	for i := 0; i < model.PlayerCarrySlots && item.Index != 0; i++ {
		candidate, incoming := staged[i], item
		if candidate.Index != item.Index {
			continue
		}
		if !allowsUnmarked && itemAmountEffectSlot(item) < 0 && itemAmountEffectSlot(candidate) < 0 {
			continue
		}
		candidate, incoming = stackUnitWithAmount(candidate), stackUnitWithAmount(incoming)
		target, rest, ok := mergeStackItems(candidate, incoming)
		if ok {
			staged[i], item = target, rest
		}
	}
	if item.Index != 0 && placeReceivedLoot(staged[:], item, requested) < 0 {
		return nil, false
	}
	var changed []int
	for i := range staged {
		if carry[i] != staged[i] {
			changed = append(changed, i)
		}
	}
	copy(carry, staged[:])
	return changed, true
}

func placeReceivedLoot(carry []model.Item, item model.Item, requested int) int {
	if requested >= 0 && requested < len(carry) && carry[requested].Index == 0 {
		carry[requested] = item
		return requested
	}
	return addToCarry(carry, item)
}
