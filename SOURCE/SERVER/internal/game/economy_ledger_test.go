package game

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The ledger explains every change of the live economy. Each packet that may
// create or destroy value declares its allowed results, which it calculates
// from the catalog and not from the handler under test. After each event the
// ledger recounts all gold and items. A change that no declaration explains
// stops the simulation at the event that caused it.
type economyDelta struct {
	gold  int64
	items map[uint16]int64
}

func (d economyDelta) String() string { return fmt.Sprintf("gold %+d, items %v", d.gold, d.items) }

func (d economyDelta) equal(other economyDelta) bool {
	return d.gold == other.gold && maps.Equal(d.items, other.items)
}

// gains reports whether the change creates value. One packet may do so once.
func (d economyDelta) gains() bool {
	if d.gold > 0 {
		return true
	}
	for _, units := range d.items {
		if units > 0 {
			return true
		}
	}
	return false
}

// ownedBy reports whether one account explains the complete item change.
func (d economyDelta) ownedBy(before, now map[uint16]int64) bool {
	for index, change := range d.items {
		if index != economyTreasury && index != economyDonate && now[index]-before[index] != change {
			return false
		}
	}
	return true
}

func (d economyDelta) addTreasury(tax int64) {
	if tax != 0 {
		d.items[economyTreasury] = tax
	}
}

type economyIntent struct {
	player   int
	action   string
	results  []economyDelta
	match    func(economyDelta) bool  // replaces results when they are too many to list
	held     []string                 // the stacks that a deletion may remove
	replay   bool                     // an old packet names no stack that the player sees now
	kept     bool                     // a debt of the server, which a later tick pays
	over     func() bool              // reports that nothing can use the intent later
	takers   []int                    // the only players that a server reward may reach
	inputs   []uint16                 // the items that a composition packet names
	shares   map[int]map[uint16]int64 // the most units that each taker may receive
	reshapes bool                     // changes one item and keeps the totals
}

type economyCount struct {
	gold    int64
	items   map[uint16]int64
	players [economyPlayers]int64 // gold and net Donate of each account
	owned   [economyPlayers]map[uint16]int64
	forms   [economyPlayers]string // evolution of the first character
}

func (e *economySimulation) countItem(count *economyCount, item *model.Item) {
	if item.Index != 0 {
		count.items[item.Index] += int64(e.units(*item))
	}
}

// liveCount counts the accounts in memory and the ground. An item that waits
// for its drop to commit still belongs to the account.
func (e *economySimulation) liveCount() economyCount {
	count := economyCount{items: map[uint16]int64{}}
	for i, p := range e.players {
		before := count.gold
		owned := economyCount{items: map[uint16]int64{}}
		count.gold += int64(p.Account.CargoGold)
		if net := netDonate(p.Account); net != 0 {
			count.items[economyDonate] += net
		}
		for c := range p.Account.Chars {
			count.gold += int64(p.Account.Chars[c].Gold)
		}
		economyHoldings(p.Account, func(_ string, item *model.Item) { e.countItem(&owned, item) })
		for index, units := range owned.items {
			count.items[index] += units
		}
		count.owned[i] = owned.items
		if len(p.Account.Chars) != 0 {
			count.forms[i] = p.Account.Chars[0].Evolution
		}
		count.players[i] = count.gold - before + netDonate(p.Account)
	}
	if treasury := treasuryOf(e.w.guilds); treasury != 0 {
		count.items[economyTreasury] = int64(treasury)
	}
	for _, ground := range e.w.groundItems {
		if !ground.Permanent && ground.criticalDrop == 0 {
			e.countItem(&count, &ground.Item)
		}
	}
	return count
}

func (e *economySimulation) liveUIDs() map[string]bool {
	uids := map[string]bool{}
	for _, p := range e.players {
		economyHoldings(p.Account, func(_ string, item *model.Item) {
			if item.Index != 0 {
				uids[item.UID] = true
			}
		})
	}
	for _, ground := range e.w.groundItems {
		uids[ground.Item.UID] = true
	}
	return uids
}

func (e *economySimulation) ownedUIDs(p *Player, index uint16) []string {
	// A waiting move of the player can exchange the slot with the cargo.
	var uids []string
	economyHoldings(p.Account, func(_ string, item *model.Item) {
		if item.Index == index {
			uids = append(uids, item.UID)
		}
	})
	return uids
}

// observe recounts the live economy after one event and books the change.
func (e *economySimulation) observe(event string) {
	if e.fault != nil {
		return
	}
	for i, p := range e.players {
		if p.PersistencePoisoned && !e.cfg.unknownCommits {
			e.fault = fmt.Errorf("%s isolated the account of %s: memory differs from the committed state", event, e.names[i])
			return
		}
	}
	defer func() {
		e.intents = slices.DeleteFunc(e.intents, func(intent economyIntent) bool { return intent.over != nil && intent.over() })
	}()
	if e.fault = e.quizClaims(); e.fault != nil {
		e.fault = fmt.Errorf("%s: %w", event, e.fault)
		return
	}
	now := e.liveCount()
	if e.cfg.instances {
		if e.fault = e.checkReservedRooms(); e.fault != nil {
			e.fault = fmt.Errorf("%s: %w", event, e.fault)
			return
		}
		if e.fault = e.checkRoomPay(now.owned); e.fault != nil {
			e.fault = fmt.Errorf("%s: %w", event, e.fault)
			return
		}
		if e.fault = e.checkNightmare(now); e.fault != nil {
			e.fault = fmt.Errorf("%s: %w", event, e.fault)
			return
		}
	}
	delta := now.since(e.live)
	before, jackpot := e.live, e.jackpot
	e.live, e.jackpot = now, e.w.gambleJackpot
	held, holding := e.held, e.holdings()
	e.held, e.previous = holding, held
	if e.fault = e.unpaidForm(before, now); e.fault != nil {
		return
	}
	if delta.gold == 0 && len(delta.items) == 0 {
		if e.fault = e.checkHolders(event, held, holding, nil, delta); e.fault == nil {
			return
		}
		// A quest can improve an item without a change of the totals.
		for i, intent := range e.intents {
			if intent.reshapes && e.checkHolders(event, held, holding, &intent, delta) == nil && intent.match(delta) {
				e.fault = nil
				e.settleIntent(i, delta)
				return
			}
		}
		return
	}
	poolAfter := e.jackpot
	e.jackpot = jackpot // a bet pays the pool that it found
	defer func() { e.jackpot = poolAfter }()
	move := holding.since(held)
	if expired := e.expired(held, holding); len(expired.items) != 0 {
		// This reason is valid only for the current event.
		e.intents = append(e.intents, economyIntent{player: -1, action: "expiry", results: []economyDelta{expired}, over: func() bool { return true }})
	}
	var wrong error
	for i, intent := range e.intents {
		if intent.action == "expiry" && !delta.equal(move.ground()) {
			continue // an expired drop explains only the ground
		}
		if intent.player >= 0 &&
			delta.gold+delta.items[economyDonate] != now.players[intent.player]-before.players[intent.player] {
			continue // another account received or paid the value
		}
		if intent.player >= 0 && !delta.ownedBy(before.owned[intent.player], now.owned[intent.player]) {
			continue // another account holds the items
		}
		if intent.match != nil && intent.match(delta) {
			if wrong = e.checkHolders(event, held, holding, &intent, delta); wrong != nil {
				continue
			}
			e.settleIntent(i, delta)
			return
		}
		for _, result := range intent.results {
			// The Eye Wax reward stops at the gold limit. Money items are refused there.
			if _, reward := result.items[economyEyeWax]; reward && result.gold > delta.gold && delta.gold >= 0 &&
				e.players[intent.player].Char != nil && e.players[intent.player].Char.Gold == maxCharacterGold {
				result.gold = delta.gold
			}
			if !delta.equal(result) {
				continue
			}
			if intent.action == "delete" && !intent.replay && !e.removedHeldStack(intent.held) {
				continue
			}
			if wrong = e.checkHolders(event, held, holding, &intent, delta); wrong != nil {
				break // another intent can explain the same total
			}
			e.settleIntent(i, delta)
			return
		}
	}
	if e.fault = wrong; wrong == nil {
		e.fault = fmt.Errorf("%s changed the economy without a reason: %s%s", event, delta, movedItems(held, holding))
	}
}

// movedItems lists the items that left or entered the world, with their holder.
func movedItems(before, now economyHoldingState) (text string) {
	list := func(label string, from, to economyHoldingState) {
		for uid, holding := range from.items {
			if _, present := to.items[uid]; !present {
				text += fmt.Sprintf("; %s %d %v of holder %d", label, holding.item.Index, holding.item.Eff, holding.owner)
			}
		}
	}
	list("lost", before, now)
	list("new", now, before)
	return text
}

func (e *economySimulation) settleIntent(i int, delta economyDelta) {
	e.settled[e.intents[i].action]++
	if delta.gains() || e.intents[i].match != nil {
		e.intents = append(e.intents[:i], e.intents[i+1:]...)
	}
	e.book(delta)
}

// removedHeldStack reports whether a stack that the player had when the
// deletion was sent has left the world. It must not be a received item.
func (e *economySimulation) removedHeldStack(held []string) bool {
	live := e.liveUIDs()
	for _, uid := range held {
		if !live[uid] {
			return true
		}
	}
	return false
}

// book moves the expected durable totals by an explained change.
func (c economyCount) since(before economyCount) economyDelta {
	delta := economyDelta{gold: c.gold - before.gold, items: map[uint16]int64{}}
	for index, units := range c.items {
		if change := units - before.items[index]; change != 0 {
			delta.items[index] = change
		}
	}
	for index, units := range before.items {
		if _, present := c.items[index]; !present && units != 0 {
			delta.items[index] = -units
		}
	}
	return delta
}

func (e *economySimulation) book(delta economyDelta) {
	e.booked.gold += delta.gold
	for index, units := range delta.items {
		e.booked.items[index] += units
	}
}

func economySink(index uint16, units int64) economyDelta {
	return economyDelta{items: map[uint16]int64{index: -units}}
}

// declare records what one packet may do, from its bytes and the catalog.
func (e *economySimulation) declare(i int, action string, pkt []byte) {
	p := e.players[i]
	intent := economyIntent{player: i, action: action, replay: action == "replay"}
	price := func(index uint16) int64 { return int64(e.w.items[index].Price) }
	wireItem := func(offset int) model.Item { return decodeTradeItem(pkt[offset : offset+8]) }
	switch wire.ParseHeader(pkt).Type {
	case wire.OpDeleteItem:
		index := uint16(binary.LittleEndian.Uint32(pkt[16:]))
		intent.action, intent.held = "delete", e.ownedUIDs(p, index)
		for units := range int64(256) {
			intent.results = append(intent.results, economySink(index, units+1))
		}
	case wire.OpUseItem:
		// Any carried item may be consumed. Only these results give gold.
		slot := binary.LittleEndian.Uint32(pkt[16:])
		if slot >= model.PlayerCarrySlots {
			return
		}
		intent.action = "use"
		for index := range e.live.items {
			result := economySink(index, 1)
			switch index {
			case economyMoneyItem, cityWarChequeItem: // the gamble machine also pays with 4011
				result.gold = price(index)
			case economyEyeWax:
				result.gold = economyEyeWaxGold
			case economyCoin:
				result.items[economyDonate] = economyCoinValue
			}
			intent.results = append(intent.results, result)
		}
	case wire.OpMerchantBuyV1:
		item, paid := wireItem(28), int64(binary.LittleEndian.Uint32(pkt[36:]))
		if item.Index == 0 || paid < price(item.Index) {
			return // the shop must refuse less than the catalog price
		}
		intent.action = "npc buy"
		intent.results = []economyDelta{{gold: -paid, items: map[uint16]int64{item.Index: int64(e.units(item))}}}
		if e.cfg.rewards {
			// The city adds its rate to the price and keeps a quarter of it.
			base := price(item.Index)
			tax := base * int64(cityWarTaxRate) / 100
			if paid != base+tax {
				return
			}
			intent.results[0].addTreasury(tax / 4)
		}
	case wire.OpQuotedSellItem:
		item, paid := wireItem(24), int64(binary.LittleEndian.Uint32(pkt[20:]))
		units := int64(e.units(item))
		payable, pack := units, int64(1)
		if !e.stackable[item.Index] {
			payable = 1 // the shop pays a pack of such an item as one unit
		} else {
			for _, effect := range e.w.items[item.Index].StaticEffects {
				if effect.Name == "EF_AMOUNT" && effect.Value > 1 {
					pack = int64(effect.Value) // the catalog price pays this many units
				}
			}
		}
		if item.Index == 0 || paid > price(item.Index)*payable/pack/2 {
			return // a sale must never approach the purchase price
		}
		intent.action = "npc sell"
		intent.results = []economyDelta{{gold: paid, items: map[uint16]int64{item.Index: -units}}}
		if e.cfg.rewards && paid != 0 {
			// The city keeps its rate of the sale, and a quarter of that is treasury.
			base := price(item.Index) / 4 / pack
			tax := base * int64(cityWarTaxRate) / 100
			if paid != (base-tax)*payable {
				return
			}
			intent.results[0].addTreasury(tax / 4 * payable)
		}
	case wire.OpCombineCompositor:
		if len(pkt) != combinePacketSize {
			return
		}
		failure := economyDelta{items: map[uint16]int64{}}
		for k := range combineSlots {
			if item := wireItem(12 + k*8); item.Index != 0 {
				failure.items[item.Index] -= int64(e.units(item))
			}
		}
		success := economyDelta{items: maps.Clone(failure.items)}
		target, jewel := wireItem(12), wireItem(20)
		if jewel.Index < 2441 || jewel.Index > 2444 {
			return
		}
		success.items[uint16(e.w.items[target.Index].Extra)+jewel.Index-2441]++
		intent.action, intent.results = "craft", []economyDelta{failure, success}
	default:
		intent.action, intent.results, intent.match = e.declareService(pkt)
		if e.cfg.rewards {
			intent.action, intent.match = e.declareReward(i, pkt)
		}
		if e.cfg.evolution {
			intent.action, intent.match = e.declareEvolution(i, pkt)
		}
		if intent.results == nil && intent.match == nil {
			return
		}
	}
	if len(pkt) == combinePacketSize {
		for k := range combineSlots {
			if item := wireItem(12 + k*8); item.Index != 0 {
				intent.inputs = append(intent.inputs, item.Index)
			}
		}
	}
	intent.reshapes = intent.action == "training weapon"
	e.intents = append(e.intents, intent)
	if e.cfg.rewards && intent.action == "use" {
		e.intents = append(e.intents, e.declareOpen(i)...)
	}
}

// checkBooks compares the durable totals with the booked ones.
func (e *economySimulation) checkBooks(now economyTotals) error {
	fenced := e.fenced()
	if gold := int64(now.gold) - fenced.gold; gold != e.booked.gold {
		return fmt.Errorf("total gold changed from %d to %d%s", e.booked.gold, gold, e.goldDifferences())
	}
	indexes := map[uint16]bool{}
	for index := range now.items {
		indexes[index] = true
	}
	for index := range e.booked.items {
		indexes[index] = true
	}
	for index := range fenced.items {
		indexes[index] = true
	}
	for index := range indexes {
		units, change := int64(now.items[index])-fenced.items[index], "decreased"
		if units == e.booked.items[index] {
			continue
		}
		if units > e.booked.items[index] {
			change = "increased"
		}
		return fmt.Errorf("item %d %s from %d to %d%s", index, change, e.booked.items[index], units,
			economyChanges(e.base, now, index))
	}
	return nil
}

func (e *economySimulation) goldDifferences() string {
	text := "\ngold in memory and stored:"
	for i, p := range e.players {
		stored := e.st.load(e.names[i])
		live, durable := [2]uint32{p.Char.Gold, p.Account.CargoGold}, [2]uint32{stored.Chars[0].Gold, stored.CargoGold}
		if live != durable {
			text += fmt.Sprintf("\n  %s %v %v online=%t quarantined=%t", e.names[i], live, durable, e.online(i), e.quarantined(i))
		}
	}
	return text
}

// fenced returns the stored value less the live value of the quarantined
// accounts. The live state does not show a lost acknowledgement.
func (e *economySimulation) fenced() economyDelta {
	live, stored := economyCount{items: map[uint16]int64{}}, economyCount{items: map[uint16]int64{}}
	add := func(count *economyCount, account *model.Account) {
		count.gold += int64(account.CargoGold)
		count.items[economyDonate] += netDonate(account)
		for c := range account.Chars {
			count.gold += int64(account.Chars[c].Gold)
		}
		economyHoldings(account, func(_ string, item *model.Item) { e.countItem(count, item) })
	}
	for i, p := range e.players {
		if e.quarantined(i) {
			add(&live, p.Account)
			add(&stored, e.st.load(e.names[i]))
		}
	}
	live.items[economyTreasury] = int64(treasuryOf(e.w.guilds))
	stored.items[economyTreasury] = int64(treasuryOf(e.st.storedGuilds()))
	return stored.since(live)
}

const (
	economyMoneyItem  = uint16(4010) // converts to its catalog price
	economyEyeWax     = uint16(481)
	economyEyeWaxGold = int64(50_000_000)
	economyPotion     = uint16(400)
)

// economyRecipe is one valid Compositor request: the base, the jewel and four
// refined materials.
func (e *economySimulation) findRecipe() ([combineSlots]model.Item, bool) {
	refined := func(index uint16) model.Item { return model.Item{Index: index, Eff: [6]byte{43, 9}} }
	var recipe [combineSlots]model.Item
	recipe[1] = model.Item{Index: 2441, Eff: [6]byte{effectAmount, 1}}
	best := uint32(0)
	for index := uint16(1); index < 6500; index++ {
		def, exists := e.w.items[index]
		if level := itemAbility(model.Item{Index: index}, def, "EF_ITEMLEVEL"); !exists || def.Pos == 0 || level < 4 || level > 5 ||
			def.Price <= 0 || best != 0 && def.Price >= best || e.w.itemIsAccountBound(model.Item{Index: index}) {
			continue
		}
		best = def.Price
		for k := 2; k < 6; k++ {
			recipe[k] = refined(index)
		}
	}
	best = 0
	for index := uint16(1); index < 6500; index++ {
		def, exists := e.w.items[index]
		if !exists || def.Price <= 0 || best != 0 && def.Price >= best || index == recipe[2].Index {
			continue
		}
		trial := combineRequest{Items: recipe}
		trial.Items[0] = model.Item{Index: index}
		if _, _, _, valid := e.w.compositorRecipe(trial); valid {
			recipe[0], best = trial.Items[0], def.Price
		}
	}
	return recipe, best != 0 && recipe[2].Index != 0
}

func (e *economySimulation) openNPC(i int) *merchantQuote {
	p := e.players[i]
	b := e.packet(wire.OpMerchantRequestV1, p, 20)
	binary.LittleEndian.PutUint16(b[12:], e.shop.ID)
	binary.LittleEndian.PutUint16(b[14:], 1)
	binary.LittleEndian.PutUint32(b[16:], uint32(e.step+1))
	e.send(i, "npc shop", b)
	return p.shopQuote
}

func (e *economySimulation) buyNPC(i int, want uint16) {
	quote := e.openNPC(i)
	if quote == nil {
		return
	}
	for k, encoded := range quote.items {
		index := binary.LittleEndian.Uint16(encoded[:])
		if index == 0 || want != 0 && index != want || want == 0 && e.rng.Intn(4) != 0 {
			continue
		}
		b := e.packet(wire.OpMerchantBuyV1, e.players[i], 40)
		binary.LittleEndian.PutUint16(b[12:], e.shop.ID)
		binary.LittleEndian.PutUint16(b[14:], uint16(k%9+27*(k/9)))
		binary.LittleEndian.PutUint32(b[24:], quote.generation)
		copy(b[28:], encoded[:])
		binary.LittleEndian.PutUint32(b[36:], quote.prices[k])
		e.send(i, "npc buy", b)
		return
	}
}

func (e *economySimulation) sellNPC(i int) {
	e.openNPC(i)
	p := e.players[i]
	slot := e.slot(p, false)
	item := p.Char.Inv[slot]
	_, rate, taxed := e.w.cityShopTax(e.shop)
	_, net, _, _ := e.w.inventorySaleQuote(p.Char, item, rate, taxed)
	b := e.packet(wire.OpQuotedSellItem, p, 32)
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], e.shop.ID)
	binary.LittleEndian.PutUint16(b[16:], placeInv)
	binary.LittleEndian.PutUint16(b[18:], uint16(slot))
	binary.LittleEndian.PutUint32(b[20:], uint32(net))
	wire.PutItem(b, 24, item)
	e.send(i, "npc sell", b)
	if e.rng.Intn(3) == 0 {
		e.send(i, "npc sell repeat", b)
	}
}

func (e *economySimulation) use(i int) {
	p := e.players[i]
	slot := e.slot(p, false)
	for k := range p.Char.Inv { // prefer the items that have an effect
		switch p.Char.Inv[k].Index {
		case economyMoneyItem, economyEyeWax, economyPotion:
			if e.rng.Intn(2) == 0 {
				slot = k
			}
		}
	}
	if !e.w.criticalPlayerReserved(p) {
		setPlayerCurHP(p.Char, 1000) // a potion needs a wounded player
	}
	b := e.packet(wire.OpUseItem, p, 36)
	binary.LittleEndian.PutUint32(b[12:], uint32(placeInv))
	binary.LittleEndian.PutUint32(b[16:], uint32(slot))
	e.send(i, "use", b)
	if e.rng.Intn(3) == 0 {
		e.send(i, "use repeat", b)
	}
}

// craft buys the missing ingredients first, and composes on a later turn.
func (e *economySimulation) craft(i int) {
	p := e.players[i]
	b := e.packet(wire.OpCombineCompositor, p, combinePacketSize)
	used := map[int]bool{}
	complete := true
	for k, want := range e.recipe {
		b[76+k] = 0xFF
		if want.Index == 0 {
			continue
		}
		found := -1
		for slot := range model.PlayerCarrySlots {
			if have := p.Char.Inv[slot]; !used[slot] && have.Index == want.Index && have.Eff == want.Eff {
				found = slot
				break
			}
		}
		if found < 0 {
			complete = false
			e.buyNPC(i, want.Index)
			continue
		}
		used[found] = true
		wire.PutItem(b, 12+k*8, p.Char.Inv[found])
		b[76+k] = byte(found)
	}
	if !complete {
		return
	}
	e.send(i, "craft", b)
	if e.rng.Intn(3) == 0 {
		e.send(i, "craft repeat", b)
	}
}

func (e *economySimulation) ledgerSummary() string {
	var parts []string
	for _, action := range []string{"npc buy", "npc sell", "use", "craft", "delete"} {
		parts = append(parts, fmt.Sprintf("%s=%d", action, e.settled[action]))
	}
	return "booked[" + strings.Join(parts, " ") + "]"
}
