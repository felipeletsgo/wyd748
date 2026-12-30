package game

import (
	"strings"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

var soulRecipes = [10][3]uint16{
	{2442, 2443, 2444}, {2442, 2441, 2443}, {2444, 2441, 2443},
	{2443, 2442, 2444}, {2441, 2441, 2441}, {2442, 2442, 2442},
	{2443, 2443, 2443}, {2444, 2444, 2444}, {2441, 2442, 2443},
	{2441, 2443, 2444},
}

var secretStoneRecipes = [4][8]uint16{
	{5126, 5127, 5121, 5114, 5125, 5111, 5118, 5334},
	{5131, 5113, 5115, 5116, 5125, 5112, 5114, 5335},
	{5110, 5124, 5117, 5129, 5114, 5125, 5128, 5336},
	{5122, 5119, 5132, 5120, 5130, 5133, 5123, 5337},
}

const (
	odinSecretStoneGoldCost      = uint32(2_000_000)
	odinSecretStoneCorrectChance = 95
	odinSecretStoneRandomChance  = 5
)

func advancedEvolution(ch *model.Char, values ...string) bool {
	if ch == nil {
		return false
	}
	for _, value := range values {
		if strings.EqualFold(ch.Evolution, value) {
			return true
		}
	}
	return false
}

// validCraftAmount accepts one unmarked unit or one stack. Zero units and two
// amount effects are ambiguous.
func validCraftAmount(item model.Item) bool {
	amounts := 0
	for pair := 0; pair+1 < len(item.Eff); pair += 2 {
		if item.Eff[pair] == effectAmount {
			amounts++
			if amounts > 1 || item.Eff[pair+1] == 0 {
				return false
			}
		}
	}
	return true
}

// validAdvancedCombineStacks accepts stacks of materials. The purified item is
// a target: refining a whole stack for one price is refused.
func validAdvancedCombineStacks(req combineRequest, artisan string) bool {
	if artisan != "Ehre" && artisan != "Odin" {
		return true
	}
	isRune := func(index uint16) bool { return index >= 5110 && index <= 5133 }
	ehreLacExempt := artisan == "Ehre" && isRune(req.Items[0].Index) && isRune(req.Items[1].Index) && req.Items[2].Index == 413
	odinBlessedTarget := artisan == "Odin" && req.Items[0].Index == 4043 && req.Items[1].Index == 4043
	for i, item := range req.Items {
		if item.Index == 0 {
			continue
		}
		if i == 2 && (ehreLacExempt || odinBlessedTarget) {
			continue
		}
		target := artisan == "Ehre" && i == 2 && (item.Index == 3338 || item.Index == 633)
		if !validCraftAmount(item) || target && itemStackAmount(item) > 1 {
			return false
		}
	}
	return true
}

func exactRecipe(req combineRequest, recipe []uint16) bool {
	for i := 0; i < combineSlots; i++ {
		expected := uint16(0)
		if i < len(recipe) {
			expected = recipe[i]
		}
		if req.Items[i].Index != expected {
			return false
		}
	}
	return true
}

func (w *World) putCraftResult(p *Player, preferred int, item model.Item, changed map[int]struct{}) bool {
	if _, exists := w.items[item.Index]; !exists {
		return false
	}
	item, err := materializeItem(item)
	if err != nil {
		return false
	}
	if preferred >= 0 && preferred < model.PlayerCarrySlots && p.Char.Inv[preferred].Index == 0 {
		p.Char.Inv[preferred] = item
		changed[preferred] = struct{}{}
		return true
	}
	for i := 0; i < model.PlayerCarrySlots; i++ {
		if p.Char.Inv[i].Index == 0 {
			p.Char.Inv[i] = item
			changed[i] = struct{}{}
			return true
		}
	}
	return false
}

const ehreMysteriousStoneLacCost = uint32(10)

// ehreMysteriousStoneFits reports whether the ten stones have a slot after the
// recipe spends two runes and ten powders.
func ehreMysteriousStoneFits(ch *model.Char, req combineRequest) bool {
	return itemStackAmount(req.Items[2]) == ehreMysteriousStoneLacCost || craftHasRoom(ch, req, 0, 1)
}

// debitEhreLacPowder validates and debits ten Lac powders from one stack.
// It requires a single unambiguous EF_AMOUNT pair in any effect slot, updates
// that pair in place (including a remainder of one) while preserving UID and
// unrelated metadata, and clears an exhausted stack.
func debitEhreLacPowder(item model.Item) (remainder model.Item, exhausted bool, ok bool) {
	if item.Index != 413 {
		return model.Item{}, false, false
	}
	sig, amount, valid := stackSignature(item)
	if !valid || amount < ehreMysteriousStoneLacCost {
		return model.Item{}, false, false
	}
	if amount == ehreMysteriousStoneLacCost {
		return model.Item{}, true, true
	}
	rem := item
	want := amount - ehreMysteriousStoneLacCost
	if !setExactItemAmount(&rem, want) {
		return model.Item{}, false, false
	}
	remSig, remAmount, remValid := stackSignature(rem)
	if !remValid || remSig != sig || remAmount != want || itemStackAmount(rem) != want {
		return model.Item{}, false, false
	}
	return rem, false, true
}

func (w *World) applyEhreMysteriousStone(target *Player, req combineRequest, changed map[int]struct{}) bool {
	if target == nil || target.Char == nil {
		return false
	}
	pos2 := int(req.Pos[2])
	if pos2 < 0 || pos2 >= model.PlayerCarrySlots || target.Char.Inv[pos2] != req.Items[2] {
		return false
	}
	rem, exhausted, ok := debitEhreLacPowder(target.Char.Inv[pos2])
	if !ok {
		return false
	}
	result := stackUnitWithAmount(model.Item{Index: mysteriousStoneItem})
	if !setExactItemAmount(&result, ehreMysteriousStoneLacCost) ||
		itemStackAmount(result) != ehreMysteriousStoneLacCost {
		return false
	}
	preferred := pos2
	consumeCombineItems(target.Char, req, 0, 1, changed)
	if exhausted {
		target.Char.Inv[pos2], changed[pos2] = model.Item{}, struct{}{}
	} else {
		target.Char.Inv[pos2] = rem
		changed[pos2] = struct{}{}
		preferred = int(req.Pos[0])
	}
	return w.putCraftResult(target, preferred, result, changed)
}

func (w *World) onCombineEhre(s *net.Session, pkt []byte) {
	p, req, ok := w.beginCombine(s, pkt, "Ehre")
	if !ok {
		return
	}
	if !validAdvancedCombineStacks(req, "Ehre") {
		w.sendCombineResult(p, 0)
		return
	}

	w.admitAdvancedComposition(p, req, "Ehre")
}

func odinTargetBlocked(index uint16) bool {
	if index == 540 || index == 541 || index == 633 || index == 1738 || index >= 551 && index <= 570 ||
		index >= 591 && index <= 595 || index >= 661 && index <= 663 {
		return true
	}
	return false
}

func odinRefineBonus(level int) int {
	switch level {
	case 11:
		return 5
	case 12:
		return 3
	case 13:
		return 2
	case 14:
		return 1
	default:
		return 0
	}
}

func odinRune(index uint16) bool {
	return index >= 5110 && index <= 5133
}

func sevenOdinRunes(req combineRequest) bool {
	if req.Items[7].Index != 0 {
		return false
	}
	for i := 0; i < 7; i++ {
		if !odinRune(req.Items[i].Index) {
			return false
		}
	}
	return true
}

func (w *World) onCombineOdin(s *net.Session, pkt []byte) {
	p, req, ok := w.beginCombine(s, pkt, "Odin")
	if !ok {
		return
	}
	if !validAdvancedCombineStacks(req, "Odin") {
		w.sendCombineResult(p, 0)
		return
	}
	w.admitAdvancedComposition(p, req, "Odin")
}
