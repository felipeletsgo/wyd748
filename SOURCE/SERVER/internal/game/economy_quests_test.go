package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// This file runs quests.json and the NPC definitions of the data directory.
// Its quests give each kind of reward: citizenship, teleport, refinement,
// weapon exchange and items. It also covers the NPC exchanges and the boxes.
const (
	economyWeapon         = uint16(801) // in the stock of Galford
	economyHelmet         = uint16(1101)
	economyFirstExchange  = uint16(1560)
	economyCitizenship    = int64(400_000)
	economyMysticMonster  = uint16(239)
	economyMysticStart    = uint16(1580)
	economyKibitaCitizen  = uint16(1581)
	economyBoxGold        = int64(2000)
	economyGrewpainPrice  = int64(2_000_000)
	economyTreasureReward = uint16(485)
)

// The last three accounts stay below level 34, which the trainers require.
func economyNovice(i int) bool { return i >= economyPlayers-3 }

type economyExchange struct {
	npc, action string
	brings      []model.Item
	novice      bool // only a training account can do it
	once        bool // one time for each account
	travels     bool // the player leaves the area of the simulation
	delta       economyDelta
	match       func(economyDelta) bool // replaces delta when the result is random
}

func economyResult(gold int64, items map[uint16]int64) economyDelta {
	return economyDelta{gold: gold, items: items}
}

var economyExchanges = []economyExchange{
	{npc: "Guard__", action: "quest travel", brings: plainItems(4041), travels: true, delta: economyResult(0, map[uint16]int64{4041: -1})},
	{npc: "Treinador_I", action: "training supplies", brings: plainItems(451), novice: true, once: true, delta: economyResult(0, map[uint16]int64{401: 60})},
	{npc: "Treinador_II", action: "training weapon", brings: plainItems(452), novice: true, once: true, delta: economyResult(0, map[uint16]int64{})},
	{npc: "Treinador_III", action: "training set", brings: plainItems(453), novice: true, once: true, delta: economyResult(0, map[uint16]int64{4016: 100})},
	{npc: "Trainer_Leader", action: "training seat", brings: plainItems(524), novice: true, once: true, delta: economyResult(0, map[uint16]int64{524: -1, 1738: 1})},
	{npc: "Unicornio", action: "weapon exchange", delta: economyResult(0, map[uint16]int64{economyWeapon: -1, 938: 1})},
	{npc: "Perzen_Normal", action: "horse normal", brings: plainItems(4128), delta: economyResult(0, map[uint16]int64{4128: -1, 3986: 1})},
	{npc: "Perzen_Myst", action: "horse mystic", brings: plainItems(4129), delta: economyResult(0, map[uint16]int64{4129: -1, 3988: 1})},
	{npc: "Perzen_Arc", action: "horse arcane", brings: plainItems(4130), delta: economyResult(0, map[uint16]int64{4130: -1, 3987: 1})},
	{npc: "Dragao_Vermelho", action: "grewpain",
		brings: plainItems(1721, 1721, 1721, 1721, 1721, 1721, 1721, 1721, 1721, 1721, 1722, 1722, 1723, 1723, 1723, 1723, 1724, 1725),
		delta:  economyResult(-economyGrewpainPrice, map[uint16]int64{1721: -10, 1722: -2, 1723: -4, 1724: -1, 1725: -1, 1726: 1})},
	{npc: "July", action: "treasure map", brings: plainItems(788), match: func(delta economyDelta) bool {
		fragments := int64(0)
		for index, units := range delta.items {
			if units < 0 && (index < 788 || index > 793) || units > 0 && index != economyTreasureReward {
				return false
			}
			fragments += units
		}
		return delta.gold == 0 && fragments == 0 && delta.items[economyTreasureReward] > 0
	}},
	{npc: "ExploitLeader", action: "mystic land", once: true, match: func(delta economyDelta) bool {
		for index, units := range delta.items {
			if index < 551 || index > 562 || units != 1 {
				return false
			}
		}
		return delta.gold == 0 && len(delta.items) == 1
	}},
}

func (e *economySimulation) addQuests() error {
	file, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		return err
	}
	quests, err := indexQuests(file, e.w.npcs)
	if err != nil {
		return err
	}
	for name, quest := range quests {
		if e.w.questsByNPC[name] != nil {
			return fmt.Errorf("the quest of %q replaces a test quest", name)
		}
		e.w.questsByNPC[name] = quest
	}
	place := func(id uint16, name string) error {
		def := e.w.npcDefByName(name)
		if def == nil {
			return fmt.Errorf("data/npcs has no %q", name)
		}
		npc := &Mob{ID: id, X: economyBaseX + id%5, Y: economyBaseY + 5, Def: def}
		e.w.mobs = append(e.w.mobs, npc)
		e.w.mobsByID[id] = npc
		e.w.registerMobSpatial(npc)
		return nil
	}
	for k, exchange := range economyExchanges {
		if err := place(economyFirstExchange+uint16(k), exchange.npc); err != nil {
			return err
		}
	}
	e.paid = map[string]bool{}
	e.w.channel = 1 // citizenship stores this number
	return errors.Join(place(economyMysticStart, "KnightsLeader"), place(economyKibitaCitizen, "Kibita"))
}

func (e *economySimulation) clickPacket(i int, npc uint16) []byte {
	b := e.packet(wire.OpUseNPC, e.players[i], 20)
	binary.LittleEndian.PutUint16(b[12:], npc)
	binary.LittleEndian.PutUint32(b[16:], 1)
	return b
}

// insist repeats one packet before and after its write. Some players leave
// while the write is open. In the mode with unknown commits, some writes lose
// their answer, and the packet arrives again after the recovery.
func (e *economySimulation) insist(i int, action string, b []byte) {
	if e.cfg.unknownCommits && e.rng.Intn(8) == 0 {
		e.lose(i, action, b)
		return
	}
	e.send(i, action, b)
	if e.rng.Intn(6) == 0 {
		e.disconnect(i)
		return
	}
	e.send(i, action+" repeat", b)
	if e.rng.Intn(2) == 0 {
		if err := e.settle(); err != nil && e.fault == nil {
			e.fault = err
		}
		e.send(i, action+" again", b)
	}
}

// lose makes the store lose the answer of the write that the packet starts.
func (e *economySimulation) lose(i int, action string, b []byte) {
	step := func(err error) bool {
		if err != nil && !errors.Is(err, errEconomyContained) && e.fault == nil {
			e.fault = err
		}
		return e.fault == nil
	}
	if !step(e.settle()) || !e.online(i) {
		return
	}
	e.st.loseNext(e.names[i])
	e.send(i, action+" lost", b)
	ok := step(e.settle())
	e.st.loseNext("")
	if !ok || !e.quarantined(i) {
		return
	}
	if step(e.recover(i)) && e.online(i) {
		e.lost++
		e.send(i, action+" recovered", b)
	}
}

func (s *economyStore) loseNext(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lose = name
}

// wear puts a new item in an empty equipment slot, as supply does.
func (e *economySimulation) wear(i, slot int, item model.Item) bool {
	p := e.players[i]
	if !e.online(i) || e.w.criticalPlayerReserved(p) || p.PersistencePoisoned || p.Trade != nil {
		return false
	}
	e.st.mu.Lock()
	defer e.st.mu.Unlock()
	stored := &e.st.accounts[e.names[i]].Chars[0]
	if p.Char.Equip[slot].Index != 0 || stored.Equip[slot].Index != 0 {
		return false
	}
	e.supplied++
	item.UID = fmt.Sprintf("a%031x", e.supplied)
	p.Char.Equip[slot], stored.Equip[slot] = item, item
	e.live.items[item.Index]++
	e.booked.items[item.Index]++
	e.held = e.holdings()
	return true
}

// prepare gives the player the items of an exchange. It deletes common loot
// when the inventory has no space for them and for the result.
func (e *economySimulation) prepare(i int, items ...model.Item) bool {
	if e.w.criticalPlayerReserved(e.players[i]) {
		if err := e.settle(); err != nil && e.fault == nil {
			e.fault = err
		}
	}
	if !e.online(i) {
		return false
	}
	missing := len(items) + 1 - freeInventorySlots(e.players[i].Char)
	for slot := 0; slot < model.PlayerCarrySlots && missing > 0 && e.online(i); slot++ {
		if item := e.players[i].Char.Inv[slot]; item.Index == e.loot[2].Index {
			b := e.packet(wire.OpDeleteItem, e.players[i], 20)
			binary.LittleEndian.PutUint32(b[12:], uint32(slot))
			binary.LittleEndian.PutUint32(b[16:], uint32(item.Index))
			e.send(i, "delete", b)
			if err := e.settle(); err != nil && e.fault == nil {
				e.fault = err
			}
			missing--
		}
	}
	if !e.online(i) {
		return false
	}
	if _, ready := e.need(i, items...); ready {
		return true
	}
	_, ready := e.need(i, items...)
	return ready
}

// trader makes one player use one quest or one NPC exchange.
func (e *economySimulation) trader(i int) {
	if e.rng.Intn(6) == 0 {
		if e.rng.Intn(4) != 0 { // the other clicks repeat a paid citizenship
			i = e.buyer(i, economyCitizenship, "citizenship")
		}
		e.citizen(i)
		return
	}
	if !e.players[i].Char.MysticLandStarted {
		e.twice(i, "mystic start", e.clickPacket(i, economyMysticStart))
	}
	k := e.rng.Intn(len(economyExchanges))
	exchange := economyExchanges[k]
	if exchange.novice {
		if i = economyPlayers - 1 - e.rng.Intn(3); !e.online(i) {
			return
		}
	}
	switch exchange.action {
	case "grewpain":
		i = e.buyer(i, economyGrewpainPrice, "")
	case "weapon exchange":
		if !economyNovice(i) {
			e.wear(i, 6, model.Item{Index: economyWeapon, Eff: [6]byte{43, 6}})
		}
	}
	if !e.prepare(i, exchange.brings...) {
		return
	}
	e.insist(i, exchange.action, e.clickPacket(i, economyFirstExchange+uint16(k)))
	if exchange.travels {
		e.disconnect(i) // the login returns the player to the simulation
	}
}

// buyer finds a player who has the price and did not make the one-time payment.
func (e *economySimulation) buyer(i int, price int64, once string) int {
	for n := range economyPlayers {
		k := (i + n) % economyPlayers
		if e.online(k) && int64(e.players[k].Char.Gold) >= price && (once == "" || !e.paid[e.names[k]+" "+once]) {
			return k
		}
	}
	return i
}

// citizen buys the citizenship of the channel with its two packets.
func (e *economySimulation) citizen(i int) {
	e.send(i, "citizenship terms", e.clickPacket(i, economyKibitaCitizen))
	p := e.players[i]
	if !e.online(i) || p.kibitaQuote == nil {
		return
	}
	b := e.packet(wire.OpKibitaConfirm, p, wire.KibitaConfirmSize)
	binary.LittleEndian.PutUint16(b[12:], wire.KibitaQuoteVersion)
	b[14] = p.kibitaQuote.data.Action
	binary.LittleEndian.PutUint16(b[16:], economyKibitaCitizen)
	copy(b[20:], p.kibitaQuote.data.Token[:])
	e.insist(i, "citizenship", b)
	if e.online(i) { // new terms after the payment
		e.send(i, "citizenship terms", e.clickPacket(i, economyKibitaCitizen))
	}
}

// open uses one box or one powder. The powder goes on the equipped helmet.
func (e *economySimulation) open(i int) {
	indexes := []uint16{4003, 4004, 4005, 4007, 4120, 412, 413, 412, 413}
	index := indexes[e.rng.Intn(len(indexes))]
	if !e.prepare(i, model.Item{Index: index}) {
		return
	}
	slot := slices.IndexFunc(e.players[i].Char.Inv[:model.PlayerCarrySlots], func(item model.Item) bool { return item.Index == index })
	b := e.packet(wire.OpUseItem, e.players[i], 36)
	binary.LittleEndian.PutUint32(b[12:], uint32(placeInv))
	binary.LittleEndian.PutUint32(b[16:], uint32(slot))
	binary.LittleEndian.PutUint32(b[24:], 1)
	action := "open box"
	if index == 412 || index == 413 {
		action = "powder"
	}
	e.insist(i, action, b)
}

// declareOpen lists the results of a box, a reward item and a powder. One
// packet gives only one of them.
func (e *economySimulation) declareOpen(i int) []economyIntent {
	used := false
	once := func(match func(economyDelta) bool) func(economyDelta) bool {
		return func(delta economyDelta) bool {
			ok := !used && match(delta)
			used = used || ok
			return ok
		}
	}
	consumed := func(delta economyDelta, action string) (rule model.VolatileRule, ok bool) {
		count := 0
		for index, units := range delta.items {
			if units < 0 {
				found, _, exists := e.w.volatiles.Rule(index)
				rule, ok = found, exists && found.Action == action && units == -1
				count++
			}
		}
		return rule, ok && count == 1
	}
	return []economyIntent{
		{player: i, action: "box", match: once(func(delta economyDelta) bool {
			rule, ok := consumed(delta, "loot_box")
			for index, units := range delta.items {
				ok = ok && (units == -1 || units == 1 && slices.Contains(rule.RewardItems, index))
			}
			return ok && delta.gold == 0 && len(delta.items) == 2
		})},
		{player: i, action: "quest box", match: once(func(delta economyDelta) bool {
			_, ok := consumed(delta, "quest_reward")
			return ok && len(delta.items) == 1 && delta.gold != 0 && e.cappedGain(i, delta.gold, economyBoxGold)
		})},
		{player: i, action: "refine", match: once(func(delta economyDelta) bool {
			_, ok := consumed(delta, "refine")
			return ok && len(delta.items) == 1 && delta.gold == 0
		})},
	}
}

// declareExchange lists the result of a click on an NPC of this file.
func (e *economySimulation) declareExchange(i int, npc uint16) (string, func(economyDelta) bool) {
	k := int(npc) - int(economyFirstExchange)
	if k < 0 || k >= len(economyExchanges) {
		return "", nil
	}
	exchange := economyExchanges[k]
	match := exchange.match
	if match == nil {
		match = func(delta economyDelta) bool { return delta.equal(exchange.delta) }
	}
	return exchange.action, func(delta economyDelta) bool {
		ok := match(delta)
		if exchange.once {
			ok = ok && e.payOnce(i, exchange.action)
		}
		return ok
	}
}

func (e *economySimulation) payOnce(i int, action string) bool {
	key := e.names[i] + " " + action
	first := !e.paid[key]
	e.paid[key] = true
	return first
}

// checkPaidOnce compares each durable claim with the one payment of the account.
// A citizenship without its price moves no gold, so only this check finds it.
func (e *economySimulation) checkPaidOnce() error {
	for i, name := range e.names {
		account := e.st.load(name)
		if !e.cfg.rewards || account == nil || e.quarantined(i) {
			continue
		}
		citizen, claimed := false, false
		for c := range account.Chars {
			citizen = citizen || account.Chars[c].Citizenship != 0
			claimed = claimed || account.Chars[c].MysticLandRewardClaimed
		}
		if paid := e.paid[name+" citizenship"]; citizen != paid {
			return fmt.Errorf("%s: durable citizenship %t, paid %t", name, citizen, paid)
		}
		if paid := e.paid[name+" mystic land"]; claimed != paid {
			return fmt.Errorf("%s: durable Mystic Land claim %t, paid %t", name, claimed, paid)
		}
	}
	return nil
}

func (e *economySimulation) declareCitizenship(i int) (string, func(economyDelta) bool) {
	return "citizenship", func(delta economyDelta) bool {
		return delta.gold == -economyCitizenship && len(delta.items) == 0 && e.players[i].Char.Citizenship == e.w.channel &&
			e.payOnce(i, "citizenship")
	}
}

// sameRefined reports whether only the level of the item changed.
func sameRefined(old, now model.Item, level int) bool {
	return setItemSanc(&old, level) && economyShape(old) == economyShape(now)
}

func init() {
	// The other effects of the item must stay the same.
	economyChangers["refine"] = func(old, now model.Item) bool { return sameRefined(old, now, itemSanc(old)+1) }
	economyChangers["training set"] = func(old, now model.Item) bool { return itemSanc(old) < 6 && sameRefined(old, now, 6) }
	economyChangers["training weapon"] = func(old, now model.Item) bool {
		damage := slices.Index([]byte{now.Eff[0], now.Eff[2], now.Eff[4]}, 2)
		return old.Index == economyWeapon && now.Index == economyWeapon && itemSanc(now) == 6 && damage >= 0 && now.Eff[2*damage+1] == 54
	}
	economyChangers["weapon exchange"] = func(old, now model.Item) bool {
		old.Index = map[uint16]uint16{economyWeapon: 938}[old.Index]
		return itemSanc(old) == 6 && economyShape(old) == economyShape(now)
	}
	economyChangers["treasure map"] = func(old, now model.Item) bool {
		fragment := old.Index >= 788 && old.Index <= 793
		old.Index = economyTreasureReward
		return fragment && economyShape(old) == economyShape(now)
	}
}

// quizClaims keeps each claim of the open round. The answer of an account is
// spent when the server admits it, whatever the store answers later.
func (e *economySimulation) quizClaims() error {
	round, q := "", e.w.quiz
	if q != nil && q.claimed != nil {
		round = fmt.Sprint(q.status.EventID, "/", q.status.Rounds)
	}
	if round != e.quizRound {
		e.quizRound, e.quizClaimed = round, map[string]bool{}
	}
	if round == "" {
		return nil
	}
	for account := range e.quizClaimed {
		if !q.claimed[account] {
			return fmt.Errorf("the quiz claim of %s opened again in round %s", account, round)
		}
	}
	for _, participant := range q.participants {
		if e.quizClaimed[participant.account] && !participant.answered {
			return fmt.Errorf("the quiz answer of %s opened again in round %s", participant.account, round)
		}
	}
	for account, claimed := range q.claimed {
		if claimed {
			e.quizClaimed[strings.ToLower(account)] = true
		}
	}
	return nil
}
