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
	for i := 0; i < model.PlayerCarrySlots && item.Index != 0; i++ {
		candidate, incoming := staged[i], item
		if candidate.Index != item.Index {
			continue
		}
		// Mob drops carry no quantity effect. Each unmarked item is one unit.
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
