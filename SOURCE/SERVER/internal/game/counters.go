package game

import (
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// kefraTicketCounter holds the character's remaining Kefra hall entries.
// Survivor exchanges item 4127 for the allowance configured in quests.json.
const kefraTicketCounter = "kefra_ticket"

// fameCounter holds character fame, granted by Warrior's Seal (4146).
// Operations spending counters and account items must persist both aggregates
// atomically, using the account/character-state transaction helpers.
const fameCounter = "fame"

// Named counters share Player.SpecialCoins, persisted by Char.UID. Loading a
// character replaces this map rather than merging another character's balance.
// Reuse this representation instead of introducing a parallel allowance field.

// counterBalance returns zero for a nil player or counter map.
func counterBalance(p *Player, name string) uint32 {
	if p == nil || p.SpecialCoins == nil {
		return 0
	}
	return p.SpecialCoins[name]
}

// hasCounters requires every requested balance and reports a missing counter
// so callers can present a specific rejection.
func hasCounters(p *Player, required map[string]uint32) (string, bool) {
	for name, amount := range required {
		if counterBalance(p, name) < amount {
			return name, false
		}
	}
	return "", true
}

// spendCounters debits all balances or none. A partial charge must not survive
// when another required counter is insufficient.
func spendCounters(p *Player, cost map[string]uint32) bool {
	if len(cost) == 0 {
		return true
	}
	if _, ok := hasCounters(p, cost); !ok {
		return false
	}
	for name, amount := range cost {
		p.SpecialCoins[name] -= amount
		// Character-state persistence omits zeros; keep the live map consistent.
		if p.SpecialCoins[name] == 0 {
			delete(p.SpecialCoins, name)
		}
	}
	return true
}

// grantCounters credits balances, saturating at the maximum without wrapping
// and preserving any already-overcap balance without mutating it.
func grantCounters(p *Player, reward map[string]uint32) {
	if p == nil || len(reward) == 0 {
		return
	}
	for name, amount := range reward {
		if amount == 0 {
			continue
		}
		if p.SpecialCoins == nil {
			p.SpecialCoins = make(map[string]uint32, len(reward))
		}
		balance := p.SpecialCoins[name]
		if balance >= model.MaxQuestCounter {
			continue
		}
		if amount > model.MaxQuestCounter-balance {
			balance = model.MaxQuestCounter
		} else {
			balance += amount
		}
		p.SpecialCoins[name] = balance
	}
}

// copyCounters takes a detached snapshot for proposals and rollback. Retaining
// the live map would alias subsequent mutations instead of preserving its state.
func copyCounters(p *Player) map[string]uint32 {
	if p == nil || p.SpecialCoins == nil {
		return nil
	}
	c := make(map[string]uint32, len(p.SpecialCoins))
	for k, v := range p.SpecialCoins {
		c[k] = v
	}
	return c
}

// canGrantItemCounters reports whether a grant_counter item can credit all
// requested counters, or grant Warrior's Seal's Elite cape with valid balances.
func canGrantItemCounters(p *Player, itemIndex uint16, rule model.VolatileRule) bool {
	if p == nil || len(rule.Counters) == 0 {
		return false
	}
	for name, amount := range rule.Counters {
		balance := counterBalance(p, name)
		if balance > model.MaxQuestCounter || amount > model.MaxQuestCounter {
			return false
		}
		if amount > model.MaxQuestCounter-balance {
			if itemIndex != warriorSealItem || name != fameCounter {
				return false
			}
			if _, ok := warriorSealCape(p.Char); !ok {
				return false
			}
		}
	}
	return true
}

// Prepare the cape before any counter or inventory mutation.
func prepareCounterCape(ch *model.Char, itemIndex uint16) (model.Item, error) {
	if itemIndex != warriorSealItem {
		return model.Item{}, nil
	}
	change, eligible := warriorSealCape(ch)
	if !eligible {
		return model.Item{}, nil
	}
	return change.materialize(ch.Equip[model.CapeSlot])
}

// rechargeCovers lets an NPC offer the exchange when its recharge can cover a
// missing counter. A zero balance must not reject a player who brought the seal.
func rechargeCovers(p *Player, ch *model.Char, quest *model.QuestDef, missing string) bool {
	r := quest.Recharge
	if r == nil || r.Counter != missing {
		return false
	}
	if countInventoryItem(ch, r.Item) < 1 {
		return false
	}
	return counterBalance(p, r.Counter)+r.Amount >= quest.ConsumeCounters[r.Counter]
}

// applyQuestRecharge exchanges one item only when its balance is exhausted.
// Players with remaining entries keep their seal until another recharge is needed.
func applyQuestRecharge(p *Player, quest *model.QuestDef) bool {
	r := quest.Recharge
	if r == nil || p == nil || p.Char == nil {
		return false
	}
	if counterBalance(p, r.Counter) > 0 {
		return false
	}
	if !consumeInventoryItem(p.Char, r.Item, 1) {
		return false
	}
	grantCounters(p, map[string]uint32{r.Counter: r.Amount})
	return true
}

func (w *World) publishWarriorSealCape(p *Player) {
	p.Session.Send(wire.SendItem(p.ID, placeEquip, model.CapeSlot, p.Char.Equip[model.CapeSlot]))
	p.Session.Send(playerScorePacket(p))
	w.refreshAppearance(p)
	p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Received_Elite_Cape")))
}
