package game

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
)

// The ledger compares totals. This file compares who holds the value and what
// each item is. A transfer between two players and an improved item both keep
// the totals, so each one needs its own reason.
const economyFloor = economyPlayers // the holder of the items on the ground

type economyHolding struct {
	owner int
	item  model.Item
}

type economyTradeSide struct {
	peer  uint16
	items [maxTradeItems]model.Item
	gold  uint32
}

type economyHoldingState struct {
	items  map[string]economyHolding
	expire map[string]time.Time // the free objects on the ground
	count  [economyPlayers + 1]map[uint16]int64
	gold   [economyPlayers]int64
	trades [economyPlayers]*economyTradeSide
	shops  [economyPlayers]*GhostShop
	sealed [economyPlayers]map[uint16][]model.Item // the items of each sealed character
}

func (e *economySimulation) holdings() economyHoldingState {
	state := economyHoldingState{items: map[string]economyHolding{}, expire: map[string]time.Time{}}
	hold := func(owner int, item *model.Item) {
		if item.Index != 0 {
			if item.UID != "" {
				state.items[item.UID] = economyHolding{owner, *item}
			}
			state.count[owner][item.Index] += int64(e.units(*item))
		}
	}
	state.count[economyFloor] = map[uint16]int64{}
	for i, p := range e.players {
		state.count[i] = map[uint16]int64{}
		if net := netDonate(p.Account); net != 0 {
			state.count[i][economyDonate] = net
		}
		state.gold[i] = int64(p.Account.CargoGold)
		for c := range p.Account.Chars {
			state.gold[i] += int64(p.Account.Chars[c].Gold)
		}
		economyHoldings(p.Account, func(_ string, item *model.Item) { hold(i, item) })
		state.sealed[i] = map[uint16][]model.Item{}
		for _, capsule := range p.Account.CelestialCapsules {
			owner := &model.Account{CelestialCapsules: []model.CelestialCapsule{capsule}}
			economyHoldings(owner, func(_ string, item *model.Item) {
				if item.Index != 0 {
					state.sealed[i][capsule.ID] = append(state.sealed[i][capsule.ID], *item)
				}
			})
		}
		if p.Trade != nil {
			state.trades[i] = &economyTradeSide{p.Trade.OpponentID, p.Trade.Items, p.Trade.Gold}
		}
		if p.GhostShop != nil {
			shop := *p.GhostShop
			state.shops[i] = &shop
		}
	}
	for _, ground := range e.w.groundItems {
		if !ground.Permanent && ground.criticalDrop == 0 {
			hold(economyFloor, &ground.Item)
			if !ground.criticalReserved() && !ground.Expire.IsZero() {
				state.expire[ground.Item.UID] = ground.Expire
			}
		}
	}
	return state
}

// expired counts the objects that left the ground after their time ended. The
// World removes them on a tick, or when it releases the drops of a closed room.
func (e *economySimulation) expired(before, now economyHoldingState) economyDelta {
	expired := economyDelta{items: map[uint16]int64{}}
	for uid, end := range before.expire {
		if _, present := now.items[uid]; !present && !e.clock.Now().Before(end) {
			item := before.items[uid].item
			expired.items[item.Index] -= int64(e.units(item))
		}
	}
	return expired
}

// economyMove is the change of each holder. The entry of the ground has no gold.
type economyMove [economyPlayers + 1]economyDelta

func (m *economyMove) add(holder int, gold int64, index uint16, units int64) {
	m[holder].gold += gold
	if index != 0 {
		if m[holder].items == nil {
			m[holder].items = map[uint16]int64{}
		}
		if m[holder].items[index] += units; m[holder].items[index] == 0 {
			delete(m[holder].items, index)
		}
	}
}

// hand moves one item. A seal takes the items of its character along.
func (e *economySimulation) hand(m *economyMove, before economyHoldingState, from, to int, item model.Item) {
	items := []model.Item{item}
	if id, sealed := model.CelestialSealID(item); sealed {
		items = append(items, before.sealed[from][id]...)
	}
	for _, item := range items {
		m.add(from, 0, item.Index, -int64(e.units(item)))
		m.add(to, 0, item.Index, int64(e.units(item)))
	}
}

func (m *economyMove) subtract(other economyMove) (rest economyMove) {
	for holder := range m {
		rest.add(holder, m[holder].gold-other[holder].gold, 0, 0)
		for index, units := range m[holder].items {
			rest.add(holder, 0, index, units)
		}
		for index, units := range other[holder].items {
			rest.add(holder, 0, index, -units)
		}
	}
	return rest
}

func (m *economyMove) changed() (holders []int) {
	for holder := range m {
		if m[holder].gold != 0 || len(m[holder].items) != 0 {
			holders = append(holders, holder)
		}
	}
	return holders
}

func (m *economyMove) ground() economyDelta {
	if m[economyFloor].items == nil {
		return economyDelta{items: map[uint16]int64{}}
	}
	return m[economyFloor]
}

func (s economyHoldingState) since(before economyHoldingState) (move economyMove) {
	for holder := range s.count {
		if holder < economyPlayers {
			move.add(holder, s.gold[holder]-before.gold[holder], 0, 0)
		}
		for index, units := range s.count[holder] {
			move.add(holder, 0, index, units)
		}
		for index, units := range before.count[holder] {
			move.add(holder, 0, index, -units)
		}
	}
	return move
}

// transfers lists the complete results that the open trades and personal shops
// permitted before the event.
func (e *economySimulation) transfers(before economyHoldingState) (moves []economyMove) {
	for i, offer := range before.trades {
		if offer == nil || offer.peer == 0 || int(offer.peer) > economyPlayers {
			continue
		}
		j := int(offer.peer) - 1
		answer := before.trades[j]
		if j <= i || answer == nil || int(answer.peer) != i+1 {
			continue
		}
		var move economyMove
		give := func(from, to int, side *economyTradeSide) {
			move.add(from, -int64(side.gold), 0, 0)
			move.add(to, int64(side.gold), 0, 0)
			for _, item := range side.items {
				if item.Index != 0 {
					e.hand(&move, before, from, to, item)
				}
			}
		}
		give(i, j, offer)
		give(j, i, answer)
		moves = append(moves, move)
	}
	for seller, shop := range before.shops {
		if shop == nil {
			continue
		}
		for pos, item := range shop.Items {
			for buyer := range economyPlayers {
				if item.Index == 0 || buyer == seller {
					continue
				}
				var move economyMove
				price := int64(shop.Prices[pos])
				move.add(buyer, -price, 0, 0)
				move.add(seller, price, 0, 0)
				e.hand(&move, before, seller, buyer, item)
				moves = append(moves, move)
			}
		}
	}
	return moves
}

// checkHolders explains the change of each holder after the ledger accepted
// the total. intent is nil when the total did not change.
func (e *economySimulation) checkHolders(event string, before, now economyHoldingState, intent *economyIntent, delta economyDelta) error {
	move := now.since(before)
	rest := move
	if intent != nil && intent.player >= 0 {
		var own economyMove
		own.add(intent.player, delta.gold, 0, 0)
		for index, units := range delta.items {
			if index != economyTreasury {
				own.add(intent.player, 0, index, units)
			}
		}
		rest = move.subtract(own)
	}
	if err := e.checkItems(event, before, now, intent); err != nil {
		return err
	}
	holders := rest.changed()
	if len(holders) == 0 {
		return nil
	}
	if intent != nil && intent.player < 0 {
		// Loot and credits only add value. An expired drop leaves the ground.
		for _, holder := range holders {
			if holder != economyFloor && intent.takers != nil && !slices.Contains(intent.takers, holder) {
				return fmt.Errorf("%s (%s) paid %s: %s", event, intent.action, e.holder(holder), rest[holder])
			}
			for index, units := range rest[holder].items {
				if holder != economyFloor && intent.shares != nil && units > intent.shares[holder][index] {
					return fmt.Errorf("%s (%s) paid %s more than one share: %s", event, intent.action, e.holder(holder), rest[holder])
				}
				// A refund reverses its own credit, and only the Donate.
				if intent.action == "credit" && index == economyDonate {
					continue
				}
				if units < 0 && holder != economyFloor {
					return fmt.Errorf("%s (%s) took items from %s: %s", event, intent.action, e.holder(holder), rest[holder])
				}
			}
			if rest[holder].gold < 0 {
				return fmt.Errorf("%s (%s) took gold from %s: %s", event, intent.action, e.holder(holder), rest[holder])
			}
		}
		return nil
	}
	// A drop or a pick up changes one player and the ground by the same items.
	if len(holders) == 2 && holders[1] == economyFloor && rest[holders[0]].gold == 0 {
		return nil
	}
	for _, transfer := range e.transfers(before) {
		if remaining := rest.subtract(transfer); len(remaining.changed()) == 0 {
			e.moved++
			return nil
		}
	}
	text := make([]string, 0, len(holders))
	for _, holder := range holders {
		text = append(text, fmt.Sprintf("%s %s", e.holder(holder), rest[holder]))
	}
	return fmt.Errorf("%s moved value between holders without a reason: %s", event, strings.Join(text, "; "))
}

func (e *economySimulation) holder(i int) string {
	if i == economyFloor {
		return "the ground"
	}
	return e.names[i]
}

// economyItemShape is an item without its unit count, which the ledger checks.
// The order of the effects has no meaning.
type economyItemShape struct {
	index                      uint16
	effects                    [3][2]byte
	activated, expires, paused int64
}

func economyShape(item model.Item) economyItemShape {
	shape := economyItemShape{item.Index, [3][2]byte{}, item.ActivatedUnix, item.ExpiresUnix, item.PausedUnix}
	for k := 0; k < 3; k++ {
		effect, value := item.Eff[k*2], item.Eff[k*2+1]
		if effect == 0 || effect == effectAmount {
			continue
		}
		for n := range shape.effects {
			if shape.effects[n][0] == effect || shape.effects[n][0] == 0 {
				shape.effects[n][0] = effect
				shape.effects[n][1] += value
				break
			}
		}
	}
	slices.SortFunc(shape.effects[:], func(a, b [2]byte) int { return int(a[0]) - int(b[0]) })
	return shape
}

// checkItems compares each item that existed before the event.
func (e *economySimulation) checkItems(event string, before, now economyHoldingState, intent *economyIntent) error {
	changed := 0
	type place struct {
		owner int
		units int64
		shape economyItemShape
	}
	gone, came := map[place]string{}, map[place]string{}
	for uid, old := range before.items {
		if _, exists := now.items[uid]; !exists {
			gone[place{old.owner, int64(e.units(old.item)), economyShape(old.item)}] = uid
		}
	}
	for uid, item := range now.items {
		if _, existed := before.items[uid]; !existed {
			came[place{item.owner, int64(e.units(item.item)), economyShape(item.item)}] = uid
		}
	}
	for shape, uid := range came {
		if old, replaced := gone[shape]; replaced {
			action := "no action"
			if intent != nil {
				action = intent.action
			}
			if action == "jeffi" {
				continue // the conversion creates the remainder of each stack again
			}
			return fmt.Errorf("%s (%s) replaced the identity %s of an item with %s: %v", event, action, old, uid, shape)
		}
	}
	for uid, old := range before.items {
		current, exists := now.items[uid]
		if !exists || economyShape(old.item) == economyShape(current.item) {
			continue
		}
		if sealRenumbered(before, now, old, current) {
			e.changes["seal number"]++
			continue
		}
		action := ""
		if intent != nil && intent.player == current.owner && current.owner == old.owner {
			action = intent.action
		}
		allowed, exists := economyChangers[action]
		if changed++; !exists || changed > 1 && action != "treasure map" || allowed != nil && !allowed(old.item, current.item) ||
			allowed == nil && !slices.Contains(intent.inputs, old.item.Index) {
			return fmt.Errorf("%s (%s) changed item %+v of %s to %+v of %s", event, action, old.item, e.holder(old.owner),
				current.item, e.holder(current.owner))
		}
		e.changes[action]++
	}
	return nil
}

// sealRenumbered accepts the new number of a seal that changed its account. A
// number belongs to one account, so transferTradeCapsules replaces it only when
// the new owner already has that number. The sealed character keeps each item.
func sealRenumbered(before, now economyHoldingState, old, current economyHolding) bool {
	from, to := old.owner, current.owner
	oldID, wasSealed := model.CelestialSealID(old.item)
	newID, isSealed := model.CelestialSealID(current.item)
	if !wasSealed || !isSealed || from == to || from >= economyPlayers || to >= economyPlayers {
		return false
	}
	renamed := old.item
	renamed.Eff[1], renamed.Eff[3] = byte(newID>>8), byte(newID)
	_, occupied := before.sealed[to][oldID]
	_, free := before.sealed[to][newID]
	return occupied && !free && economyShape(renamed) == economyShape(current.item) &&
		slices.Equal(before.sealed[from][oldID], now.sealed[to][newID])
}

func capeChange(old, now model.Item) bool { return old.Index == economyCape }

// economyChangers lists the actions that may change an item and keep its UID.
// Each one changes at most one item: the base of its recipe. Only the treasure
// map converts all fragments of the inventory. A function limits
// the change to the exact item of the action.
var economyChangers = map[string]func(old, now model.Item) bool{
	"craft": nil, "odin": nil, "ehre": nil, "agatha": nil, "aylin": nil, "tiny": nil, "alchemy": nil,
	"soul": capeChange, "lindy": capeChange, "stone": capeChange,
	// Odin moves the target one level up or down.
	"odin refine": func(old, now model.Item) bool {
		step := itemSanc(now) - itemSanc(old)
		return old.Index == now.Index && (step == 1 || step == -1)
	},
	"purify": func(old, now model.Item) bool {
		return old.Index == 3338 && now.Index == 3338 && itemSanc(now) == itemSanc(old)+1
	},
	"jeffi": func(old, now model.Item) bool {
		return old.Index == 447 && now.Index > 447 && now.Index <= 450 || old.Index == 692 && now.Index > 692 && now.Index <= 695
	},
	// A powder without a destination refines the body in slot 0. Item ability
	// ignores that level, so the player only wastes the powder.
	"use": func(old, now model.Item) bool {
		return old.Index <= 40 && old.Index == now.Index && itemSanc(now) == itemSanc(old)+1
	},
}
