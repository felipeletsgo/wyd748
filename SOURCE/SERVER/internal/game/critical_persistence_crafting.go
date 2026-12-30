package game

import (
	"errors"
	"log"
	"maps"
	"slices"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// combineIngredientsMatch reports whether each ingredient of the request is the
// item that its inventory slot holds, and no slot is used twice.
func combineIngredientsMatch(ch *model.Char, req combineRequest) bool {
	used := make(map[int]bool, combineSlots)
	for i, item := range req.Items {
		if item.Index == 0 {
			continue
		}
		pos := int(req.Pos[i])
		if pos < 0 || pos >= model.PlayerCarrySlots || used[pos] || ch.Inv[pos] != item ||
			item.Index == blockedCombineItem {
			return false
		}
		used[pos] = true
	}
	return true
}

// Tiny changes inventory and gold only. Plan once on a detached aggregate;
// neither admission nor a worker may mutate live state or publish the roll.
func (w *World) queueTinyCraft(p *Player, req combineRequest, resultItem model.Item, roll percentRoll) error {
	return w.queueInventoryComposition(p, req, resultItem, roll, "Tiny")
}

// Inventory-only artisans share persistence ownership, not recipe semantics.
// Tiny and skill crafting cancel trade only after acknowledgement; other
// artisans retain it.
func (w *World) queueInventoryComposition(p *Player, req combineRequest, resultItem model.Item, roll percentRoll, artisan string) error {
	if !p.controlsCharacter() {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	if !combineIngredientsMatch(p.Char, req) {
		return errors.New("critical composition: stale or invalid ingredient")
	}
	var expected model.Item
	var chance, from, to int
	var cost uint32
	var valid bool
	var breakdown string
	skill := artisan == "Alquimia"
	var skillInputs [4]uint32
	if skill {
		if !skillCraftAllowed(p, 84) {
			return errCriticalPersistenceIdentity
		}
		skillInputs = [4]uint32{uint32(p.Char.Class), p.Char.LearnedSkill,
			p.Char.SecondaryLearnedSkill, uint32(playerMastery(p.Char, 2))}
	}
	switch artisan {
	case "Tiny":
		var err error
		expected, chance, err = w.tinyRecipe(req)
		valid, from, to, cost = err == nil, 2, 7, tinyGoldCost
	case "Compositor":
		expected, chance, breakdown, valid = w.compositorRecipe(req)
		from, to = 0, 7
	case "Agatha":
		expected, chance, valid = w.agathaRecipe(req)
		from, to = 2, 5
	case "Aylin":
		expected, chance, valid = w.aylinRecipe(req)
		from, to, cost = 2, 6, aylinGoldCost
	case "Alquimia":
		expected, chance, valid = alchemyResult(p, req)
		from, to = 0, 7
	default:
		return errors.New("critical composition: unsupported artisan")
	}
	success := roll.Roll <= roll.Chance
	if !valid || expected != resultItem || roll.Chance != clampInt(chance, 0, 100) || roll.Roll < 1 || roll.Roll > 100 ||
		roll.Success != success || p.Char.Gold < cost {
		return errors.New("critical composition: invalid prepared result or balance")
	}
	if skill && !craftHasRoom(p.Char, req, from, to) {
		return errors.New("critical composition: no inventory room for the result")
	}
	oldInv, oldGold := p.Char.Inv, p.Char.Gold
	proposed := accountStateSnapshot(p.Account)
	prepared := &proposed.Chars[p.CharSlot]
	changed := make(map[int]struct{}, combineSlots)
	consumeCombineItems(prepared, req, from, to, changed)
	if artisan == "Agatha" {
		main := int(req.Pos[0])
		prepared.Inv[main] = model.Item{}
		changed[main] = struct{}{}
	}
	code := uint32(2)
	if roll.Success {
		main, donor := int(req.Pos[0]), int(req.Pos[1])
		if skill {
			if !w.placeAlchemyResult(prepared, main, resultItem, changed) {
				return errors.New("critical composition: the result cannot be placed")
			}
		} else {
			prepared.Inv[main] = resultItem
			changed[main] = struct{}{}
		}
		if !skill && artisan != "Compositor" {
			prepared.Inv[donor] = model.Item{}
			changed[donor] = struct{}{}
		}
		code = 1
	}
	prepared.Gold = goldAfterCost(prepared.Gold, cost)
	positions := slices.Sorted(maps.Keys(changed))

	participants := []*Player{p}
	accounts := []*model.Account{proposed}
	retainedTrade, validTrade := w.retainTradeState(p)
	if !validTrade {
		return errCriticalPersistenceIdentity
	}
	if retainedTrade.peer != nil {
		participants = append(participants, retainedTrade.peer)
		accounts = append(accounts, retainedTrade.account)
	}
	check := func() error {
		// Validate the same economic and trade preimage on commit or rollback.
		if skill && (p.Char.Score == nil || skillInputs != [4]uint32{uint32(p.Char.Class),
			p.Char.LearnedSkill, p.Char.SecondaryLearnedSkill, uint32(playerMastery(p.Char, 2))}) {
			return errCriticalPersistenceIdentity
		}
		if p.Char.Inv != oldInv || p.Char.Gold != oldGold || !retainedTrade.unchanged(p) {
			return errCriticalPersistenceIdentity
		}
		return nil
	}
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: accounts, economy: economy(model.EconomyReasonCraft, artisan)}, participants, false,
		func(criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			for _, pos := range positions {
				p.Char.Inv[pos] = prepared.Inv[pos]
			}
			p.Char.Gold = prepared.Gold
			return nil
		}, func(criticalPersistenceResult) error {
			// Acknowledgement and publication share one actor delivery. No tick,
			// trade completion or disconnect cleanup can interleave here.
			if retainedTrade.trade != nil && (artisan == "Tiny" || skill) {
				w.closeTradeContext(p, "crafting")
			}
			if !p.Session.IsClosed() {
				for _, pos := range positions {
					p.Session.Send(wire.SendItem(p.ID, placeInv, byte(pos), prepared.Inv[pos]))
				}
				p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
				w.sendCombineResultMessage(p, code, roll.message())
			}
			if artisan == "Tiny" {
				logCraftResult(p.Session, roll, p.Char.Gold)
			} else if artisan == "Compositor" {
				log.Printf("[#%d] CRAFT Compositor success=%t roll=%d/%d (base %d + %s)",
					p.Session.ID, roll.Success, roll.Roll, roll.Chance, w.gameplay.CompositorBaseChance, breakdown)
			}
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			// No ingredient, gold or trade change was published. Cancel the
			// prepared roll and restore the client's original inventory view.
			if !p.Session.IsClosed() {
				w.resendInventory(p)
				w.sendCombineResultMessage(p, 0, "Save failed. The inventory was not changed.")
			}
			log.Printf("[#%d] %s composition canceled after certified rejection: %v", p.Session.ID, artisan, result.err)
			return nil
		})
	if err == nil && !skill {
		p.pendingComposition = true
	}
	return err
}
