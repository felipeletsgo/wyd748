package game

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// The rewards profile adds the sources that create value: monster kills,
// quests, Donate and the city treasury. Donate points and treasury gold are
// counted as two item numbers that the catalog does not use.
const (
	economyDonate   = uint16(65535)
	economyTreasury = uint16(65534)

	economyCoin       = uint16(3393) // Wyden coin of 200 points
	economyCoinValue  = int64(200)
	economyFirework   = uint16(3442)
	economyQuestToken = uint16(4123)
	economyQuestPrize = uint16(4124)
	economyQuestGold  = uint32(1000)
	economyOnceGold   = uint32(5_000_000)
	economyMaxHunt    = int64(2000) // gold of a kill that pays: the formula stops here
)

func economyQuests() model.QuestFile {
	return model.QuestFile{Version: 1, Quests: []model.QuestDef{
		{ID: 1, NPC: "EconomyExchange", Repeatable: true,
			Requires: model.QuestRequirements{Items: []model.QuestItem{{Index: economyQuestToken, Amount: 1}}},
			Consumes: []model.QuestItem{{Index: economyQuestToken, Amount: 1}},
			Rewards:  model.QuestRewards{Gold: economyQuestGold, Items: []model.QuestItem{{Index: economyQuestPrize, Amount: 1}}},
			Messages: model.QuestMessages{Offer: "offer", Success: "success", Denied: "denied"}},
		{ID: 2, NPC: "EconomyOnce",
			Rewards:  model.QuestRewards{Gold: economyOnceGold},
			Messages: model.QuestMessages{Offer: "offer", Success: "success", Denied: "denied"}},
	}}
}

func (e *economySimulation) addRewards() {
	add := func(id uint16, def model.NPCDef) *Mob {
		def.Tipo = model.TipoNPC
		npc := &Mob{ID: id, X: economyBaseX + id%5, Y: economyBaseY + 3, Def: &def}
		e.w.mobs = append(e.w.mobs, npc)
		e.w.mobsByID[npc.ID] = npc
		e.w.registerMobSpatial(npc)
		return npc
	}
	e.w.questsByNPC = map[string]*model.QuestDef{}
	quests := economyQuests().Quests
	for i := range quests {
		e.w.questsByNPC[model.NormalizeQuestNPC(quests[i].NPC)] = &quests[i]
	}
	score := func(merchant uint32) *model.Score { return &model.Score{Merchant: merchant, MaxHP: 10, CurHP: 10} }
	add(1530, model.NPCDef{Name: "EconomyExchange", Score: score(0)})
	add(1531, model.NPCDef{Name: "EconomyOnce", Score: score(0)})
	add(1534, model.NPCDef{Name: "EconomyHellStore", Score: score(0)})
	e.w.npcRoles.HellGateShop = "EconomyHellStore"
	premium := model.NPCDef{Name: "Premium", Score: score(0)}
	premium.Equip.Rosto.Index = premiumMerchantFace
	add(1533, premium)
	e.w.premiumCatalog = store.PremiumCatalog{Version: 1, Entries: []store.PremiumCatalogEntry{
		{Slot: 0, Item: model.Item{Index: economyPotion}, Price: 150}, {Slot: 1, Item: model.Item{Index: economyCoin}, Price: 220}}}

	// Every shop of the city pays its tax to the guild of the first account.
	// No client packet withdraws this treasury, so only the credit is tested.
	e.w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: 1, Name: "Economy",
		Members: []model.GuildMember{{Character: "Economy00", Account: "economy00", Rank: model.GuildRankLeader}}}}}
	e.w.guilds.Wars.Cities.Territories[0].Owner = 1
	e.w.warNextTick = e.clock.Now().Add(365 * 24 * time.Hour)
	e.st.guilds = e.w.guilds.Clone()
}

func treasuryOf(guilds *model.GuildRegistry) uint64 {
	total := uint64(0)
	if guilds != nil {
		for _, territory := range guilds.Wars.Cities.Territories {
			total += territory.Treasury
		}
	}
	return total
}

// The store applies each credit once, as the PostgreSQL adapter does.
func (s *economyStore) SaveDonateAccount(account *model.Account, credits []int64, ledger []store.DonateLedgerEntry, _ uint32) error {
	s.mu.Lock()
	before := int64(s.accounts[account.Name].Donate)
	for i, id := range credits {
		if s.applied[id] || slices.Contains(credits[:i], id) {
			s.mu.Unlock()
			return s.rejection
		}
	}
	s.mu.Unlock()
	for _, entry := range ledger {
		before += entry.Delta
	}
	// A reversal of an empty balance changes only the debt.
	if before != int64(account.Donate) || len(ledger) == 0 && len(credits) == 0 ||
		len(ledger) != 0 && ledger[len(ledger)-1].BalanceAfter != account.Donate {
		return fmt.Errorf("donate ledger ends at %d and the balance is %d", before, account.Donate)
	}
	// PostgreSQL marks the credit in the transaction of the balance, so a
	// commit without an answer marks it too.
	err := s.commit(account)
	var unresolved *store.UnresolvedCommitError
	if err == nil || errors.As(err, &unresolved) && strings.HasSuffix(unresolved.XID, " committed") {
		s.mu.Lock()
		for _, id := range credits {
			s.applied[id] = true
		}
		s.mu.Unlock()
	}
	return err
}

func (s *economyStore) LoadPremiumCatalog(context.Context) (store.PremiumCatalog, error) {
	return store.PremiumCatalog{}, nil
}
func (s *economyStore) SavePremiumCatalog(context.Context, uint32, []store.PremiumCatalogEntry, string) (store.PremiumCatalog, error) {
	return store.PremiumCatalog{}, nil
}
func (s *economyStore) AddDonateCredit(context.Context, store.DonateCredit) (store.DonateCredit, bool, error) {
	return store.DonateCredit{}, false, nil
}
func (s *economyStore) PollDonateCredits(context.Context, []string, int, store.DonateCreditCursor) ([]store.DonateCredit, store.DonateCreditCursor, error) {
	return nil, store.DonateCreditCursor{}, nil
}
func (s *economyStore) DonateSummaryPage(context.Context, string, int, int64) (store.DonateSummary, error) {
	return store.DonateSummary{}, nil
}

func (e *economySimulation) note(i int, action string) {
	e.recent = append(e.recent, fmt.Sprintf("step %d %s %s", e.step, e.names[i], action))
	if len(e.recent) > economyLastActions {
		e.recent = e.recent[1:]
	}
}

// expectLoot permits one settlement with at most what the monster carries.
func (e *economySimulation) expectLoot(action string, loot []model.Item, m *Mob, takers ...int) {
	limit := map[uint16]int64{}
	for _, item := range loot {
		if item.Index != 0 {
			limit[item.Index] += int64(e.units(item))
		}
	}
	started := false // the first check comes before the kill
	e.intents = append(e.intents, economyIntent{player: -1, action: action, takers: takers, over: func() bool {
		over := started && !m.pendingDefeat
		started = started || m.Dead
		return over
	}, match: func(delta economyDelta) bool {
		for index, units := range delta.items {
			if units < 0 || units > limit[index] {
				return false
			}
		}
		atLimit := slices.ContainsFunc(takers, func(i int) bool {
			return e.players[i] != nil && e.players[i].Char != nil && e.players[i].Char.Gold == maxCharacterGold
		})
		return delta.gold == 0 || delta.gold == economyMaxHunt || atLimit && delta.gold > 0 && delta.gold < economyMaxHunt
	}})
}

// hunt makes two players finish one monster. It pays its loot once, to the
// player with the final blow. A full inventory sends the loot to the ground.
func (e *economySimulation) hunt(i, j int) {
	action := "hunt"
	switch e.rng.Intn(12) {
	case 0, 2:
		e.band(i, j)
	case 1:
		if e.fill(i); freeInventorySlots(e.players[i].Char) == 0 {
			action = "hunt full"
		}
	}
	if a, b := e.players[i], e.players[j]; a.Party != nil && a.Party == b.Party {
		action = "hunt party"
	}
	e.kills++
	x, y := e.w.findFreePlayerPosition(economyBaseX+uint16(e.rng.Intn(5)), economyBaseY+4, 5, nil)
	m := &Mob{ID: uint16(1600 + e.kills%300), X: x, Y: y, HP: 100,
		GenerIndex: -1, Def: &model.NPCDef{Name: "EconomyMob", Tipo: model.TipoMonstro, ExpReward: 10, Gold: 500, Carry: e.loot,
			Score: &model.Score{Level: 10, MaxHP: 100, CurHP: 100}}}
	m.Def.Equip.Rosto.Index = economyMysticMonster
	if e.w.mobsByID[m.ID] != nil || e.w.positionOccupied(m.X, m.Y, nil) {
		return // the first monster with this number still waits for its write
	}
	e.w.mobs = append(e.w.mobs, m)
	e.w.mobsByID[m.ID] = m
	e.w.registerMobSpatial(m)
	limit := map[uint16]int64{}
	for _, item := range e.loot {
		limit[item.Index] += int64(e.units(item))
	}
	strike := economyStrike{mob: m, action: action, slots: len(e.loot), loot: func(units map[uint16]int64) bool {
		for index, got := range units {
			if got < 0 || got > limit[index] {
				return false
			}
		}
		return true
	}}
	for _, player := range []int{i, j, i} {
		if e.online(player) {
			e.strike(player, strike)
		}
	}
	if !m.Dead {
		e.w.removeMobInstance(m) // no player had a free write; the monster leaves
	}
}

func (e *economySimulation) click(i int, npc uint16, action string) {
	e.send(i, action, e.clickPacket(i, npc))
}

func (e *economySimulation) quest(i int) {
	if e.rng.Intn(2) == 0 {
		e.click(i, 1531, "quest once")
	}
	if countInventoryItem(e.players[i].Char, economyQuestToken) == 0 {
		e.supply(i, []model.Item{{Index: economyQuestToken}})
	}
	e.click(i, 1530, "quest")
	e.click(i, 1530, "quest repeat")
}

// netDonate is the balance less the debt. A credit, a coin or a reversal changes
// it by its full amount, also when a debt takes the credit.
func netDonate(a *model.Account) int64 { return int64(a.Donate) - int64(a.DonateDebt) }

type economyCredit struct {
	store.DonateCredit
	used bool
}

func (e *economySimulation) donate(i int) {
	p := e.players[i]
	switch e.rng.Intn(4) {
	case 0: // the same credit arrives in two polls
		if len(e.sent) == 0 || e.rng.Intn(3) != 0 {
			e.credits++
			amount := int64(1 + e.rng.Intn(500))
			if e.rng.Intn(3) == 0 { // a refund or a dispute
				amount = -int64(1 + e.rng.Intn(1500))
			}
			e.sent = append(e.sent, &economyCredit{DonateCredit: store.DonateCredit{ID: e.credits, Account: e.names[i], Amount: amount}})
		}
		sent := e.sent[len(e.sent)-1-e.rng.Intn(min(3, len(e.sent)))] // an old credit can arrive after a recovery
		credit := sent.DonateCredit
		e.intents = append(e.intents, economyIntent{player: -1, action: "credit", takers: []int{slices.Index(e.names, credit.Account)}, match: func(delta economyDelta) bool {
			ok := !sent.used && delta.gold == 0 && len(delta.items) == 1 && delta.items[economyDonate] == credit.Amount
			sent.used = sent.used || ok
			return ok
		}})
		for range 3 {
			e.note(i, fmt.Sprintf("donate credit %d", credit.ID))
			e.w.applyDonateCredits([]store.DonateCredit{credit})
			e.observe("donate credit")
			if e.rng.Intn(2) == 0 {
				if err := e.deliver(4); err != nil && e.fault == nil {
					e.fault = err
				}
			}
		}
	case 1:
		slot := slices.IndexFunc(p.Char.Inv[:model.PlayerCarrySlots], func(item model.Item) bool { return item.Index == economyCoin })
		if slot < 0 {
			e.supply(i, []model.Item{{Index: economyCoin}})
			return
		}
		b := e.packet(wire.OpUseItem, p, 36)
		binary.LittleEndian.PutUint32(b[12:], uint32(placeInv))
		binary.LittleEndian.PutUint32(b[16:], uint32(slot))
		e.send(i, "donate coin", b)
		e.send(i, "donate coin repeat", b)
	default:
		e.click(i, 1533, "premium open")
		entry := e.w.premiumCatalog.Entries[e.rng.Intn(2)]
		e.requests++
		b := wire.PremiumBuyPacket(wire.PremiumBuyRequest{Version: wire.PremiumWebVersion, ID: p.ID, NPC: 1533,
			ShopSlot: uint16(entry.Slot), CatalogVersion: 1, Price: entry.Price, RequestID: e.requests})
		e.send(i, "premium buy", b)
		e.send(i, "premium buy repeat", b)
	}
}

// hellStore buys one random item. Its category sets the price.
func (e *economySimulation) hellStore(i int) {
	p := e.players[i]
	if !e.w.criticalPlayerReserved(p) {
		setPlayerCurHP(p.Char, 1000)
	}
	b := e.packet(wire.OpHellStoreBuy, p, hellStorePacketSize)
	binary.LittleEndian.PutUint16(b[12:], 1534)
	binary.LittleEndian.PutUint16(b[14:], uint16(1+e.rng.Intn(4)))
	slot := slices.IndexFunc(p.Char.Inv[:model.PlayerCarrySlots], func(item model.Item) bool { return item.Index == 0 })
	binary.LittleEndian.PutUint16(b[16:], uint16(max(0, slot)))
	e.send(i, "hell store", b)
	e.send(i, "hell store repeat", b)
}

func (e *economySimulation) firework(i int) {
	p := e.players[i]
	slot := slices.IndexFunc(p.Char.Inv[:model.PlayerCarrySlots], func(item model.Item) bool { return item.Index == economyFirework })
	if slot < 0 {
		e.supply(i, []model.Item{{Index: economyFirework}})
		return
	}
	b := e.packet(wire.OpUsePremiumFirework, p, premiumFireworkUsePacketSize)
	binary.LittleEndian.PutUint32(b[12:], uint32(placeInv))
	binary.LittleEndian.PutUint32(b[16:], uint32(slot))
	binary.LittleEndian.PutUint16(b[28:], p.X)
	binary.LittleEndian.PutUint16(b[30:], p.Y)
	e.send(i, "firework", b)
	e.send(i, "firework repeat", b)
}

func (e *economySimulation) reward(i, j int) string {
	switch roll := e.rng.Intn(23); {
	case roll == 15:
		e.raid(i, j)
		return "boss"
	case roll >= 16 && roll < 21:
		e.trader(i)
		return "exchange"
	case roll > 20:
		e.open(i)
		return "open"
	case roll == 12:
		e.portal(i)
		return "portal"
	case roll == 13:
		e.invite(j)
		return "guild invite"
	case roll == 14:
		e.quiz(i, j)
		return "quiz"
	case roll == 10:
		e.hellStore(i)
		return "hell store"
	case roll == 11:
		e.firework(i)
		return "firework"
	case roll < 4:
		e.hunt(i, j)
		return "hunt"
	case roll < 6:
		e.quest(i)
		return "quest"
	default:
		e.donate(i)
		return "donate"
	}
}

// declareReward lists the permitted results of a quest, Donate or treasury
// packet from the content above.
func (e *economySimulation) declareReward(i int, pkt []byte) (string, func(economyDelta) bool) {
	only := func(delta economyDelta, want map[uint16]int64) bool {
		return economyDelta{items: delta.items}.equal(economyDelta{items: want})
	}
	switch wire.ParseHeader(pkt).Type {
	case wire.OpUseNPC:
		switch binary.LittleEndian.Uint16(pkt[12:]) {
		case 1530:
			return "quest", func(delta economyDelta) bool {
				return only(delta, map[uint16]int64{economyQuestToken: -1, economyQuestPrize: 1}) &&
					e.cappedGain(i, delta.gold, int64(economyQuestGold))
			}
		case 1531:
			return "quest once", func(delta economyDelta) bool {
				ok := !e.finished[i] && len(delta.items) == 0 && e.cappedGain(i, delta.gold, int64(economyOnceGold))
				e.finished[i] = e.finished[i] || ok
				return ok
			}
		}
		return e.declareExchange(i, binary.LittleEndian.Uint16(pkt[12:]))
	case wire.OpKibitaConfirm:
		return e.declareCitizenship(i)
	case wire.OpHellStoreBuy:
		option := int(binary.LittleEndian.Uint16(pkt[14:]))
		return "hell store", func(delta economyDelta) bool {
			if len(delta.items) != 1 || delta.gold != -int64(hellStorePrices[option]) {
				return false
			}
			for index, units := range delta.items {
				for category := hellStoreWeapon; category <= hellStoreAmulet; category++ {
					if (option == category || option == hellStoreRandom) &&
						units == 1 && hellStoreCategoryAccepts(e.w.items[index], category) {
						return true
					}
				}
			}
			return false
		}
	case wire.OpUsePremiumFirework:
		return "firework", func(delta economyDelta) bool {
			return delta.gold == 0 && only(delta, map[uint16]int64{economyFirework: -1})
		}
	case wire.OpPremiumBuy:
		slot := int(binary.LittleEndian.Uint16(pkt[16:]))
		if slot > 1 {
			return "", nil
		}
		entry := e.w.premiumCatalog.Entries[slot]
		return "premium buy", func(delta economyDelta) bool {
			return delta.gold == 0 && only(delta, map[uint16]int64{economyDonate: -int64(entry.Price), entry.Item.Index: 1})
		}
	}
	return e.declareEvent(i, pkt)
}

// cappedGain accepts a smaller gain only when it reaches the gold limit.
func (e *economySimulation) cappedGain(i int, got, want int64) bool {
	return got == want || got >= 0 && got < want && e.players[i].Char.Gold == maxCharacterGold
}

// economyRewardActions gives the steps for each required change.
var economyRewardActions = map[string]int{"hunt": 80, "hunt party": 800, "hunt full": 1000, "quest": 200, "credit": 400, "use": 200, "premium buy": 400, "hell store": 400, "firework": 400, "portal": 400, "quiz": 400,
	"boss": 2000, "boss party": 4000, "boss overflow": 4000, "box": 200, "quest box": 4000, "refine": 400, "citizenship": 2000,
	"quest travel": 1000, "training supplies": 4000, "training weapon": 4000, "training set": 4000, "training seat": 4000,
	"weapon exchange": 1000, "horse normal": 2000, "horse mystic": 2000, "horse arcane": 2000, "grewpain": 2000, "treasure map": 2000, "mystic land": 4000}

// economyRareRewards happen a few times in a session, and some only once for
// each player. economyTally requires each of them over all sessions together.
var economyRareRewards = []string{"boss party", "boss overflow", "citizenship", "grewpain", "mystic land", "quest box",
	"training supplies", "training weapon", "training set", "training seat"}

func (e *economySimulation) rewardActivity() error {
	for action, divisor := range economyRewardActions {
		if slices.Contains(economyRareRewards, action) {
			continue
		}
		if e.settled[action] < max(1, e.cfg.steps/divisor) {
			return fmt.Errorf("reward %q changed the economy %d time(s) in %d steps: %v", action, e.settled[action], e.cfg.steps, e.settled)
		}
	}
	if e.grounded["boss overflow"] == 0 || e.grounded["hunt full"] == 0 {
		return fmt.Errorf("no loot of a full inventory fell on the ground: %v", e.grounded)
	}
	if e.settled["guild invite"] < 2 {
		return fmt.Errorf("the guild recruited %d player(s)", e.settled["guild invite"])
	}
	if e.settled["quest once"] < 2 {
		return fmt.Errorf("the single quest finished %d time(s)", e.settled["quest once"])
	}
	return nil
}

func TestEconomyRewardsSimulation(t *testing.T) {
	runEconomySeeds(t, economyConfig{rewards: true}, 3)
}
