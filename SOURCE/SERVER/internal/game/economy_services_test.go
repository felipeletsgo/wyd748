package game

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The services profile adds the artisans and the gamble machine to the base
// simulation. It supplies ingredients and gold, because random players could
// not collect them, and books each supply in the ledger.

type economyRecipe struct {
	name  string
	op    uint16
	items [combineSlots]model.Item
}

func amountOf(index uint16, amount byte) model.Item {
	return model.Item{Index: index, Eff: [6]byte{effectAmount, amount}}
}

func refined(index uint16, sanc byte) model.Item {
	return model.Item{Index: index, Eff: [6]byte{43, sanc}}
}

func recipeOf(name string, op uint16, items ...model.Item) economyRecipe {
	recipe := economyRecipe{name: name, op: op}
	copy(recipe.items[:], items)
	return recipe
}

func plainItems(indexes ...uint16) []model.Item {
	items := make([]model.Item, len(indexes))
	for i, index := range indexes {
		items[i] = model.Item{Index: index}
	}
	return items
}

func (e *economySimulation) addServices() error {
	for i, name := range []string{"Odin", "Ehre", "Agatha", "Aylin", "Tiny", "Jeffi"} {
		npc := &Mob{ID: uint16(1510 + i), X: economyBaseX + uint16(i), Y: economyBaseY + 2, Def: &model.NPCDef{Name: name,
			Score: &model.Score{Merchant: craftingMerchant, MaxHP: 10, CurHP: 10}}}
		if name == "Jeffi" {
			npc.Def.Score.Merchant = jeffiMerchant
		}
		e.w.mobs = append(e.w.mobs, npc)
		e.w.mobsByID[npc.ID] = npc
		e.w.registerMobSpatial(npc)
	}
	e.shop.Def.Vende = append(e.shop.Def.Vende, model.Item{Index: 4147})
	e.recipes = []economyRecipe{
		recipeOf("odin clue", wire.OpCombineOdin, slices.Repeat([]model.Item{amountOf(413, 1)}, 7)...),
		recipeOf("odin crystal", wire.OpCombineOdin, plainItems(421, 422, 423, 424, 425, 426, 427)...),
		recipeOf("odin fury", wire.OpCombineOdin, plainItems(5125, 5115, 5111, 5112, 5120, 5128, 5119)...),
		recipeOf("odin stone", wire.OpCombineOdin, plainItems(5126, 5127, 5121, 5114, 5125, 5111, 5118)...),
		recipeOf("odin random", wire.OpCombineOdin, plainItems(5110, 5110, 5110, 5110, 5110, 5110, 5110)...),
		recipeOf("ehre stone", wire.OpCombineEhre, model.Item{Index: 5110}, model.Item{Index: 5111}, amountOf(413, 10)),
		recipeOf("ehre part", wire.OpCombineEhre, model.Item{Index: 5110}, model.Item{Index: 5111}, amountOf(413, 37)),
		recipeOf("ehre soul", wire.OpCombineEhre, plainItems(2442, 2443, 2444)...),
		recipeOf("alchemy", wire.OpCombineAlquimia, amountOf(413, 1), model.Item{Index: 2441}, model.Item{Index: 2442}),
		recipeOf("alchemy seal", wire.OpCombineAlquimia, plainItems(4127, 4127, 4127)...),
		recipeOf("odin clue stacks", wire.OpCombineOdin, slices.Repeat([]model.Item{amountOf(413, 9)}, 7)...),
		recipeOf("odin stone stacks", wire.OpCombineOdin, amountOf(5126, 3), amountOf(5127, 3), amountOf(5121, 3), amountOf(5114, 3), amountOf(5125, 3), amountOf(5111, 3), amountOf(5118, 3)),
		recipeOf("ehre stone stacks", wire.OpCombineEhre, amountOf(5110, 4), amountOf(5111, 4), amountOf(413, 37)),
		recipeOf("ehre soul stacks", wire.OpCombineEhre, amountOf(2442, 5), amountOf(2443, 5), amountOf(2444, 5)),
		recipeOf("alchemy stacks", wire.OpCombineAlquimia, amountOf(413, 6), amountOf(2441, 6), amountOf(2442, 6)),
	}
	for index := uint16(1100); index < 6500; index++ {
		def, exists := e.w.items[index]
		if exists && def.Pos != 0 && def.Pos <= 32 && !odinTargetBlocked(index) && !refinementLocked(def) && !e.w.itemIsAccountBound(model.Item{Index: index}) {
			target := refined(index, 0)
			if !setItemSanc(&target, 11) {
				return fmt.Errorf("item %d cannot hold a refinement", index)
			}
			bless := model.Item{Index: 3338}
			e.recipes = append(e.recipes, recipeOf("odin refine", wire.OpCombineOdin, model.Item{Index: 4043}, model.Item{Index: 4043}, target, bless, bless, bless, bless))
			break
		}
	}
	find := func(name string, op uint16, build func(a, b uint16) [combineSlots]model.Item,
		valid func(combineRequest) bool, first, second func(uint16) bool) error {
		var main, donors []uint16
		for index := uint16(1); index < 6500; index++ {
			if _, exists := e.w.items[index]; !exists || e.w.itemIsAccountBound(model.Item{Index: index}) {
				continue
			}
			if first(index) {
				main = append(main, index)
			}
			if second(index) {
				donors = append(donors, index)
			}
		}
		for _, a := range main {
			for _, b := range donors {
				if items := build(a, b); valid(combineRequest{Items: items}) {
					e.recipes = append(e.recipes, economyRecipe{name, op, items})
					return nil
				}
			}
		}
		return fmt.Errorf("the catalog has no %s recipe", name)
	}
	ability := func(index uint16, effect string) int {
		return itemAbility(model.Item{Index: index}, e.w.items[index], effect)
	}
	arch := func(index uint16) bool { return ability(index, "EF_MOBTYPE") == 1 }
	if err := find("agatha", wire.OpCombineAgatha, func(a, b uint16) [combineSlots]model.Item {
		return [combineSlots]model.Item{refined(a, 9), refined(b, 9), {Index: 3140}, {Index: 3140}, {Index: 3140}, {Index: 3140}}
	}, func(req combineRequest) bool { _, _, ok := e.w.agathaRecipe(req); return ok },
		func(index uint16) bool { return arch(index) && e.w.items[index].Pos <= 32 },
		func(index uint16) bool { return ability(index, "EF_ITEMLEVEL") >= 4 && e.w.items[index].Pos <= 32 }); err != nil {
		return err
	}
	if err := find("tiny", wire.OpCombineTiny, func(a, b uint16) [combineSlots]model.Item {
		return [combineSlots]model.Item{refined(a, 9), refined(b, 9), refined(a, 9)}
	}, func(req combineRequest) bool { _, _, err := e.w.tinyRecipe(req); return err == nil },
		func(index uint16) bool { return arch(index) && e.w.items[index].Grade >= 5 },
		func(index uint16) bool { return tinyDonorTier(index) >= 0 }); err != nil {
		return err
	}
	return find("aylin", wire.OpCombineAylin, func(a, b uint16) [combineSlots]model.Item {
		gem := model.Item{Index: b}
		return [combineSlots]model.Item{refined(a, 9), refined(a, 9), {Index: 1774}, gem, gem, gem, gem}
	}, func(req combineRequest) bool { _, _, ok := e.w.aylinRecipe(req); return ok },
		func(index uint16) bool { return e.w.items[index].Pos != 0 },
		func(index uint16) bool { return index >= 2441 && index <= 2444 })
}

// prepareServiceAccount gives each account enough gold for the artisans and
// the Alchemy skill to every third character.
func prepareServiceAccount(i int, char *model.Char) {
	char.Gold = max(char.Gold, uint32(400_000_000+150_000_000*i))
	if i%3 == 1 {
		char.Class, char.LearnedSkill, char.SecondaryLearnedSkill = 3, 1<<12, uint32(i%2)<<4
		char.Score.Mastery[2] = 220
	}
}

// supply adds items to an account that has no pending write, in memory and in
// the store, as a certified staff grant would.
func (e *economySimulation) supply(i int, items []model.Item) bool {
	p := e.players[i]
	if !e.online(i) || p.CharSlot != 0 || e.w.criticalPlayerReserved(p) || p.PersistencePoisoned || p.Trade != nil {
		return false
	}
	free := func(account *model.Account) []int {
		var slots []int
		for slot := range model.PlayerCarrySlots {
			if account.Chars[0].Inv[slot].Index == 0 {
				slots = append(slots, slot)
			}
		}
		return slots
	}
	e.st.mu.Lock()
	defer e.st.mu.Unlock()
	stored := e.st.accounts[e.names[i]]
	live, durable := free(p.Account), free(stored)
	if len(live) < len(items) || len(durable) < len(items) {
		return false
	}
	for k, item := range items {
		e.supplied++
		item.UID = fmt.Sprintf("a%031x", e.supplied)
		p.Char.Inv[live[k]], stored.Chars[0].Inv[durable[k]] = item, item
		units := int64(e.units(item))
		e.live.items[item.Index] += units
		e.booked.items[item.Index] += units
	}
	e.held = e.holdings()
	return true
}

func (e *economySimulation) compose(i int) {
	p, recipe := e.players[i], e.recipes[e.rng.Intn(len(e.recipes))]
	if recipe.op == wire.OpCombineAlquimia {
		if i = i - i%3 + 1; i >= economyPlayers || !e.online(i) {
			return
		}
		p = e.players[i]
	}
	b := e.packet(recipe.op, p, combinePacketSize)
	used := map[int]bool{}
	var missing []model.Item
	for k, want := range recipe.items {
		b[76+k] = 0xFF
		if want.Index == 0 {
			continue
		}
		slot := slices.IndexFunc(p.Char.Inv[:model.PlayerCarrySlots], func(have model.Item) bool {
			return have.Index == want.Index && have.Eff == want.Eff
		})
		for slot >= 0 && used[slot] {
			next := slices.IndexFunc(p.Char.Inv[slot+1:model.PlayerCarrySlots], func(have model.Item) bool {
				return have.Index == want.Index && have.Eff == want.Eff
			})
			if next < 0 {
				slot = -1
				break
			}
			slot += 1 + next
		}
		if slot < 0 {
			missing = append(missing, want)
			continue
		}
		used[slot] = true
		wire.PutItem(b, 12+k*8, p.Char.Inv[slot])
		b[76+k] = byte(slot)
	}
	if len(missing) != 0 {
		e.supply(i, missing) // the next request can complete the recipe
		return
	}
	e.send(i, recipe.name, b)
	if e.rng.Intn(3) == 0 {
		e.clock.Advance(850e6) // the artisan cooldown must not hide a repetition
		e.send(i, recipe.name+" repeat", b)
	}
}

func (e *economySimulation) bet(i, j int) {
	stake := gambleMinBet * uint32(1+e.rng.Intn(1000))
	for _, player := range []int{i, j, i} { // two players compete for the shared jackpot
		b := e.packet(wire.OpDoJackpotBet, e.players[player], 20)
		binary.LittleEndian.PutUint32(b[12:], uint32(1+e.rng.Intn(2)))
		binary.LittleEndian.PutUint32(b[16:], stake)
		e.send(player, "bet", b)
	}
}

func (e *economySimulation) ticket(i int) {
	quote := e.openNPC(i)
	if quote == nil {
		return
	}
	for k, encoded := range quote.items {
		if binary.LittleEndian.Uint16(encoded[:]) != 4147 {
			continue
		}
		p := e.players[i]
		b := e.packet(wire.OpBuyToto, p, 36)
		binary.LittleEndian.PutUint16(b[12:], e.shop.ID)
		binary.LittleEndian.PutUint16(b[14:], uint16(k%9+27*(k/9)))
		binary.LittleEndian.PutUint16(b[16:], uint16(e.rng.Intn(model.PlayerCarrySlots)))
		binary.LittleEndian.PutUint32(b[24:], uint32(1+e.rng.Intn(80)))
		binary.LittleEndian.PutUint32(b[28:], uint32(e.rng.Intn(9)))
		e.send(i, "ticket", b)
	}
}

// jeffi converts scraps, powder and stones, or changes the worn circle.
func (e *economySimulation) jeffi(i int) {
	if p := e.players[i]; p.Char.Equip[circleSlot].Index != 447 && p.Char.Equip[circleSlot].Index != 692 &&
		countInventoryItem(p.Char, 419) < 10 {
		e.supply(i, []model.Item{amountOf(419, byte(10+e.rng.Intn(40))), amountOf(420, byte(1+e.rng.Intn(40))),
			{Index: 3327}, {Index: 3327}, {Index: 3327}})
	}
	e.click(i, 1515, "jeffi")
	e.click(i, 1515, "jeffi repeat")
}

// fairJeffi permits one payment for one circle or for complete conversions.
func fairJeffi(delta economyDelta) bool {
	circle := func(price int64, source, first uint16) bool {
		gained := int64(0)
		for index := first; index < first+3; index++ {
			if units := delta.items[index]; units == 1 {
				gained++
			}
		}
		return delta.gold == -price && len(delta.items) == 2 && delta.items[source] == -1 && gained == 1
	}
	if circle(1_000_000, 447, 448) || circle(5_000_000, 692, 693) {
		return true
	}
	scraps, powder, stones, prizes := delta.items[419], delta.items[420], delta.items[3327], int64(0)
	for index, units := range delta.items {
		switch {
		case index == 419 || index == 420 || index == 3327 || index == 412 || index == 413:
		case (index >= 3324 && index <= 3326 || index >= 3390 && index <= 3392) && units > 0:
			prizes += units
		default:
			return false
		}
	}
	return delta.gold == -1_000_000 && len(delta.items) != 0 && scraps <= 0 && powder <= 0 && stones <= 0 &&
		scraps == -10*delta.items[412] && powder == -10*delta.items[413] && stones == -3*prizes
}

func (e *economySimulation) service(i, j int) string {
	switch roll := e.rng.Intn(11); {
	case roll == 10:
		e.jeffi(i)
		return "jeffi"
	case roll < 6:
		e.compose(i)
		return "compose"
	case roll < 9:
		e.bet(i, j)
		return "bet"
	default:
		e.ticket(i)
		return "ticket"
	}
}

// declareService writes the permitted results of an artisan or bet packet. It
// repeats the published recipes, and does not call the handler under test.
func (e *economySimulation) declareService(pkt []byte) (action string, results []economyDelta, match func(economyDelta) bool) {
	op := wire.ParseHeader(pkt).Type
	switch op {
	case wire.OpUseNPC:
		if binary.LittleEndian.Uint16(pkt[12:]) == 1515 {
			return "jeffi", nil, fairJeffi
		}
		return "", nil, nil
	case wire.OpBuyToto:
		return "ticket", []economyDelta{{gold: -int64(e.w.items[4147].Price), items: map[uint16]int64{4147: 1}}}, nil
	case wire.OpDoJackpotBet:
		stake := int64(binary.LittleEndian.Uint32(pkt[16:]))
		return "bet", nil, func(delta economyDelta) bool { return e.fairBet(stake, delta) }
	}
	if len(pkt) != combinePacketSize {
		return "", nil, nil
	}
	var items [combineSlots]model.Item
	for k := range items {
		items[k] = decodeTradeItem(pkt[12+k*8 : 20+k*8])
	}
	spend := func(gold int64, slots ...int) economyDelta {
		delta := economyDelta{gold: -gold, items: map[uint16]int64{}}
		for _, k := range slots {
			if items[k].Index != 0 {
				// A recipe spends one unit from each staged stack.
				delta.items[items[k].Index] -= int64(e.units(model.Item{Index: items[k].Index}))
			}
		}
		return delta
	}
	gain := func(delta economyDelta, index uint16, units int64) economyDelta {
		delta.items = maps.Clone(delta.items)
		delta.items[index] += units
		return delta
	}
	rune := func(k int) bool { return items[k].Index >= 5110 && items[k].Index <= 5133 }
	switch op {
	case wire.OpCombineOdin:
		all := spend(0, 0, 1, 2, 3, 4, 5, 6)
		runes := true
		for k := range 7 {
			runes = runes && rune(k)
		}
		if runes {
			paid := spend(2_000_000, 0, 1, 2, 3, 4, 5, 6)
			results = []economyDelta{gain(all, 3020, 1), paid}
			for stone := uint16(5334); stone <= 5337; stone++ {
				results = append(results, gain(paid, stone, 1))
			}
			return "odin", results, nil
		}
		switch items[0].Index {
		case 4043: // the refined item stays, one level higher or lower
			return "odin refine", []economyDelta{spend(0, 0, 1, 3, 4, 5, 6)}, nil
		case 413:
			return "odin", []economyDelta{gain(all, 5134, 1)}, nil
		case 421:
			return "odin", []economyDelta{gain(all, 4032, 1)}, nil
		}
	case wire.OpCombineEhre:
		if rune(0) && rune(1) && items[2].Index == 413 {
			stones := gain(spend(0, 0, 1), 4148, int64(e.units(amountOf(4148, 10))))
			stones.items[413] -= 10
			return "ehre", []economyDelta{stones}, nil
		}
		return "ehre", []economyDelta{spend(0, 0, 1, 2)}, nil
	case wire.OpCombineAgatha:
		return "agatha", []economyDelta{spend(0, 0, 2, 3, 4, 5), spend(0, 1, 2, 3, 4, 5)}, nil
	case wire.OpCombineAylin:
		return "aylin", []economyDelta{spend(50_000_000, 2, 3, 4, 5, 6), spend(50_000_000, 1, 2, 3, 4, 5, 6)}, nil
	case wire.OpCombineTiny:
		return "tiny", []economyDelta{spend(100_000_000, 2, 3, 4, 5, 6, 7), spend(100_000_000, 1, 2, 3, 4, 5, 6, 7)}, nil
	case wire.OpCombineAlquimia:
		all := spend(0, 0, 1, 2, 3, 4, 5, 6, 7)
		potion := map[uint16]uint16{413: 3200, 4127: 3202}[items[0].Index]
		if potion != 0 {
			return "alchemy", []economyDelta{all, gain(all, potion, 1), gain(all, potion, 5)}, nil
		}
	}
	return "", nil, nil
}

// fairBet reports whether a change is the stake plus one prize of the table.
// Silver bars replace the gold that a character cannot hold.
func (e *economySimulation) fairBet(stake int64, delta economyDelta) bool {
	prize := delta.gold + stake
	for index, units := range delta.items {
		switch index {
		case gambleSilver100M:
			prize += units * 100_000_000
		case gambleSilver1B:
			prize += units * 1_000_000_000
		default:
			return false
		}
		if units < 0 {
			return false
		}
	}
	step := stake / 2
	if prize < 0 {
		return false
	}
	if prize%step == 0 && slices.Contains(gambleReachableMultipliers.regular, uint64(prize/step)) {
		return true
	}
	prize -= int64(e.jackpot)
	return prize >= 0 && prize%step == 0 && slices.Contains(gambleReachableMultipliers.jackpot, uint64(prize/step))
}

// economyServiceActions gives the steps for each required change.
var economyServiceActions = map[string]int{"bet": 40, "odin": 200, "ehre": 200, "agatha": 4000, "aylin": 4000,
	"tiny": 4000, "alchemy": 1000, "ticket": 4000, "odin refine": 4000, "jeffi": 200}

func TestEconomyServicesSimulation(t *testing.T) {
	runEconomySeeds(t, economyConfig{services: true}, 3)
}
