package game

import (
	"log"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Stack compatibility excludes identity but preserves all other instance data.
// EF_AMOUNT is quantity except on mounts, where effect 61 holds mount HP.
func stackSignature(item model.Item) ([256]int16, uint32, bool) {
	var signature [256]int16
	if item.Index == 0 || item.Index >= 2330 && item.Index <= 2389 {
		return signature, 0, false
	}
	var amount uint32
	for pair := 0; pair < 3; pair++ {
		id, value := item.Eff[pair*2], item.Eff[pair*2+1]
		if id == 0 {
			if value != 0 {
				return signature, 0, false
			}
			continue
		}
		if signature[id] != 0 {
			return signature, 0, false
		}
		signature[id] = int16(value) + 1
		if id == effectAmount {
			amount = uint32(value)
			signature[id] = 1
		}
	}
	return signature, amount, amount > 0
}

// Native 0x376 names the clicked target first and the dragged origin second.
// A full target is handled without swapping the stacks. Residual quantity and
// its UID stay in the origin; a consumed origin is cleared in the same write.
func mergeStackItems(target, origin model.Item) (model.Item, model.Item, bool) {
	targetSignature, targetAmount, targetOK := stackSignature(target)
	originSignature, originAmount, originOK := stackSignature(origin)
	if !targetOK || !originOK || target.Index != origin.Index || targetSignature != originSignature ||
		target.ActivatedUnix != origin.ActivatedUnix || target.ExpiresUnix != origin.ExpiresUnix ||
		target.PausedUnix != origin.PausedUnix ||
		target.UID != "" && target.UID == origin.UID {
		return target, origin, false
	}
	transfer := minU32(255-targetAmount, originAmount)
	if transfer == 0 {
		return target, origin, true
	}
	setExactItemAmount(&target, targetAmount+transfer)
	if transfer == originAmount {
		origin = model.Item{}
	} else {
		setExactItemAmount(&origin, originAmount-transfer)
	}
	return target, origin, true
}

func stackUnitWithAmount(item model.Item) model.Item {
	if itemAmountEffectSlot(item) >= 0 {
		return item
	}
	for pair := 0; pair < 3; pair++ {
		if item.Eff[pair*2] == 0 && item.Eff[pair*2+1] == 0 {
			item.Eff[pair*2], item.Eff[pair*2+1] = effectAmount, 1
			break
		}
	}
	return item
}

func (w *World) isStackableItem(index uint16) bool {
	def := w.items[index]
	// A sapphire pack pays ten sapphires for each slot, so its catalog quantity
	// is not a stack: a split would multiply it and a merge would destroy it.
	if index == 0 || index == model.SapphirePack || def.Pos != 0 || model.IsMount(index) || model.IsMountEgg(index) {
		return false
	}
	// W2PP _MSG_TradingItem lists the legacy IDs. Its broad 5752–6500 range
	// overlaps unrelated items in the active 7.48 catalog.
	switch index {
	case 412, 413, 415, 419, 420, 697, 777, 787, 1774, 3140, 3173, 3182,
		3326, 3336, 4010, 4011, 4046, 4097, 4140, 4146:
		return true
	// The official KR 7.70 client catalog also stacks these IDs.
	case 410, 473, 699, 3324, 3325, 3330, 4139, 4141:
		return true
	// The active NPC shops explicitly sell these IDs in packs.
	case 3314, 3322, 3323:
		return true
	}
	// Official lists: BR 7.59 stacks lottery tickets and treasure boxes, KR 7.70
	// stacks runes. Each recipe spends one unit from a staged stack.
	if index >= 3210 && index <= 3220 || index >= 4900 && index <= 4904 || index >= 5110 && index <= 5133 {
		return true
	}
	// The project also groups basic potions (400-409) and premium Repliction (4021-4025).
	return index >= 400 && index <= 409 || index >= 2390 && index <= 2419 || index >= 2441 && index <= 2444 ||
		index >= 3027 && index <= 3030 || index >= 3200 && index <= 3209 ||
		index >= 4016 && index <= 4025 || index >= 4026 && index <= 4029 ||
		index >= 4051 && index <= 4055 || index >= 4117 && index <= 4121 ||
		index >= 5811 && index <= 5817 || itemAbility(model.Item{}, def, "EF_AMOUNT") > 0
}

func (w *World) mergeInventoryStackItems(target, origin model.Item) (model.Item, model.Item, bool) {
	if target.Index != origin.Index || !w.isStackableItem(target.Index) {
		return target, origin, false
	}
	// Add quantity to copies. A rejected merge or full target keeps the original cells.
	targetUnit, originUnit := stackUnitWithAmount(target), stackUnitWithAmount(origin)
	merged, rest, ok := mergeStackItems(targetUnit, originUnit)
	if !ok || merged == targetUnit && rest == originUnit {
		return target, origin, ok
	}
	return merged, rest, true
}

func (w *World) tryStackMerge(p *Player, st, sp, dt, dp byte, targetID uint16) bool {
	if (st != placeInv && st != placeStorage) || (dt != placeInv && dt != placeStorage) || st == dt && sp == dp {
		return false
	}
	src, dst := playerSlotOf(p, st, sp), playerSlotOf(p, dt, dp)
	if src == nil || dst == nil {
		return false
	}
	target, origin, compatible := w.mergeInventoryStackItems(*src, *dst)
	if !compatible {
		return false
	}
	resync := func() {
		p.Session.Send(wire.SendItem(p.ID, st, sp, *src))
		p.Session.Send(wire.SendItem(p.ID, dt, dp, *dst))
	}
	publish := func() {
		// The native acknowledgement swaps local cells and finishes the cursor.
		// Authoritative snapshots must follow it, never precede that local swap.
		p.Session.Send(wire.SwapItem(p.ID, st, sp, dt, dp, targetID))
		resync()
	}
	if target == *src && origin == *dst {
		publish()
		return true
	}
	// Economic mutations require the S2 coordinator. Never fall back to an
	// inline save whose uncertain outcome could publish or undo a committed merge.
	if w.criticalWrites == nil {
		resync()
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Item_Stacking_Unavailable_Please_Try_Again")))
		return true
	}
	proposed := accountStateSnapshot(p.Account)
	planned := &Player{Account: proposed, Char: &proposed.Chars[p.CharSlot]}
	*playerSlotOf(planned, st, sp), *playerSlotOf(planned, dt, dp) = target, origin
	err := w.queueCriticalAccountWrite(p, proposed, criticalWrite{}, "stack merge",
		"Save failed. The items were not stacked.", func() {
			*src, *dst = target, origin
		}, publish, true, criticalAccountMutationHooks{reject: resync})
	if err != nil {
		resync()
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Item_Stacking_Unavailable_Please_Try_Again")))
		log.Printf("[#%d] stack merge admission rejected: %v", p.Session.ID, err)
	}
	return true
}
