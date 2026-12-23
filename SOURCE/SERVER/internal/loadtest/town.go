package loadtest

import (
	"encoding/binary"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// CombatProfileTown replaces combat with commerce. Each group of ten bots stays
// on one channel. Two groups of three trade, sell and buy in Armia. The third
// group trades and uses the Compositor in Azran.
const CombatProfileTown = "town"

const (
	townGroupSize   = 10
	townLevel       = 100
	townGold        = 500_000_000
	townTradeItem   = uint16(413)
	townInteraction = 6 // the server accepts eight tiles
	townTradeLimit  = 25 * time.Second
	townTradeReview = 3 * time.Second
	townInventory   = 60
	townShopSlots   = 12
	townCargoSlots  = 120
)

var (
	townMerchant   = townPlace{"Galford", targetPosition{2076, 2100}}
	townCompositor = townPlace{"Compositor", targetPosition{2528, 1734}}
)

type townPlace struct {
	npc string
	at  targetPosition
}

// TownRecipe is one valid Compositor request. A game test checks it.
var TownRecipe = [6]model.Item{
	{Index: 907}, {Index: 2441, Eff: [6]byte{61, 1}},
	{Index: 6015, Eff: [6]byte{43, 9}}, {Index: 6015, Eff: [6]byte{43, 9}},
	{Index: 6015, Eff: [6]byte{43, 9}}, {Index: 6015, Eff: [6]byte{43, 9}},
}

// TownReport separates requests from results. The server can refuse a request, so
// the economy history has the committed changes. TradesConfirmed counts trades that
// closed after this bot confirmed, once for each side, and includes a late refusal.
type TownReport struct {
	TradeInvitations, TradesClosed, TradesConfirmed int64
	ShopOpenRequests, ShopPurchaseRequests          int64
	ShopSales                                       int64
	MerchantPurchaseRequests                        int64
	CraftRequests, CraftAnswers                     int64
	DropRequests, PickUpRequests, DeleteRequests    int64
}

type townCounters struct {
	invited, closed, confirmed, shops, shopBuys, shopSales, npcBuys, crafts, craftAnswers, drops, pickUps, deletes atomic.Int64
}

func (c *loadCounters) townReport(profile string) *TownReport {
	if profile != CombatProfileTown {
		return nil
	}
	t := &c.town
	return &TownReport{
		TradeInvitations: t.invited.Load(), TradesClosed: t.closed.Load(), TradesConfirmed: t.confirmed.Load(),
		ShopOpenRequests: t.shops.Load(), ShopPurchaseRequests: t.shopBuys.Load(), ShopSales: t.shopSales.Load(),
		MerchantPurchaseRequests: t.npcBuys.Load(), CraftRequests: t.crafts.Load(), CraftAnswers: t.craftAnswers.Load(),
		DropRequests: t.drops.Load(), PickUpRequests: t.pickUps.Load(), DeleteRequests: t.deletes.Load(),
	}
}

type townTrade struct {
	id              uint64
	peer            uint16
	since, offered  time.Time
	invited, active bool
	mine            []byte // the offer that was sent
	revision        uint32 // the last offer of the peer
	theirs, checked bool
}

// town is the state of one bot. The reader changes it, and the activity loop acts on it.
type town struct {
	mu        sync.Mutex
	carry     [model.MaxCarry]model.Item
	gold      uint32
	names     map[string]uint16
	shops     map[uint16]struct{}
	drops     map[uint16]targetPosition
	merchant  uint16
	trade     townTrade
	inviteID  uint64
	selling   int
	nextCargo int
	browsing  uint16
	nextTrade time.Time
	nextShop  time.Time
	nextCraft time.Time
	turn      int
}

func newTown() *town {
	return &town{names: map[string]uint16{}, shops: map[uint16]struct{}{}, drops: map[uint16]targetPosition{}}
}

func townCrafter(index int) bool    { return loadtestPlayerCohort(index, townGroupSize)%3 == 2 }
func townShopkeeper(index int) bool { return !townCrafter(index) && index%5 == 0 }

// townPartner pairs 1-2, 3-4 and so on.
func townPartner(index int) int { return (index - 1) ^ 1 + 1 }

func prepareTown(account *model.Account, index int) {
	ch := &account.Chars[0]
	ch.Evolution = "mortal"
	ch.Score.Level = townLevel
	ch.Gold = townGold
	clear(ch.Inv[:])
	if townCrafter(index) {
		ch.Score.Merchant = ch.Score.Merchant&^0xC0 | 1<<6 // Azran
		for slot := range 48 {
			ch.Inv[slot] = TownRecipe[slot%len(TownRecipe)]
		}
		ch.Inv[48] = model.Item{Index: townTradeItem}
		return
	}
	ch.Score.Merchant &^= 0xC0
	for slot := range 10 {
		ch.Inv[slot] = model.Item{Index: townTradeItem}
	}
	if townShopkeeper(index) {
		for slot := range townCargoSlots {
			account.Cargo[slot] = model.Item{Index: townTradeItem}
		}
	}
}

func townItem(b []byte) model.Item {
	item := model.Item{Index: binary.LittleEndian.Uint16(b)}
	copy(item.Eff[:], b[2:8])
	return item
}

// read follows the answers that a real client uses.
func (t *town) read(b *bot, pkt []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	h := wire.ParseHeader(pkt)
	self := uint16(b.id.Load())
	switch {
	case h.Type == wire.OpEnterWorld && len(pkt) >= 484+8*model.MaxCarry:
		for slot := range t.carry {
			t.carry[slot] = townItem(pkt[484+8*slot:])
		}
		t.gold = binary.LittleEndian.Uint32(pkt[40:])
	case h.Type == wire.OpUpdateCarry && len(pkt) == 528:
		for slot := range t.carry {
			t.carry[slot] = townItem(pkt[12+8*slot:])
		}
		t.gold = binary.LittleEndian.Uint32(pkt[524:])
	case h.Type == wire.OpSendItem && len(pkt) == 24:
		place, slot, item := binary.LittleEndian.Uint16(pkt[12:]), binary.LittleEndian.Uint16(pkt[14:]), townItem(pkt[16:])
		if place == 1 && int(slot) < len(t.carry) {
			t.carry[slot] = item
		} else if place == 2 && item.Index == 0 && t.selling > 0 { // the shop sold a stored item
			t.selling--
			b.counters.town.shopSales.Add(1)
		}
	case h.Type == wire.OpUpdateEtc && len(pkt) == 36 && h.ID == self:
		t.gold = binary.LittleEndian.Uint32(pkt[32:])
	case h.Type == wire.OpCreateMob && len(pkt) >= 34:
		id := binary.LittleEndian.Uint16(pkt[16:])
		name := townName(pkt[18:34])
		if id >= 1000 && strings.EqualFold(name, townMerchant.npc) {
			t.merchant = id
		} else if id < 1000 {
			t.names[strings.ToUpper(name)] = id
		}
	case h.Type == wire.OpCreateMobTrade && len(pkt) == 352:
		t.shops[binary.LittleEndian.Uint16(pkt[16:])] = struct{}{}
	case h.Type == wire.OpRemoveMob:
		delete(t.shops, h.ID)
	case h.Type == wire.OpCreateItem && len(pkt) == 32:
		if townItem(pkt[18:]).Index == townTradeItem {
			t.drops[binary.LittleEndian.Uint16(pkt[16:])] = targetPosition{binary.LittleEndian.Uint16(pkt[12:]), binary.LittleEndian.Uint16(pkt[14:])}
		}
	case h.Type == wire.OpRemoveItem && len(pkt) == 16:
		delete(t.drops, uint16(binary.LittleEndian.Uint32(pkt[12:])))
	case h.Type == wire.OpCombineComplete:
		b.counters.town.craftAnswers.Add(1)
	case h.Type == wire.OpCloseTrade:
		if t.trade.id != 0 && t.trade.active {
			b.counters.town.closed.Add(1)
			if t.trade.checked {
				b.counters.town.confirmed.Add(1)
			}
		}
		t.trade = townTrade{}
	case h.Type == wire.OpTradeState && len(pkt) == 772:
		t.readTrade(pkt)
	}
}

func townName(raw []byte) string {
	name, _, _ := strings.Cut(string(raw), "\x00")
	return strings.TrimSpace(name)
}

const (
	townTradeInvite = iota + 1
	townTradeActive
	townTradeUpdate
	townTradeEnd
	townTradeSent
)

func (t *town) readTrade(pkt []byte) {
	id, peer := binary.LittleEndian.Uint64(pkt[160:]), binary.LittleEndian.Uint16(pkt[154:])
	switch pkt[157] {
	case townTradeInvite:
		if !t.trade.active {
			t.trade = townTrade{id: id, peer: peer, since: time.Now(), invited: true}
		}
	case townTradeSent:
		t.trade = townTrade{id: id, peer: peer, since: time.Now()}
	case townTradeActive:
		t.trade = townTrade{id: id, peer: peer, since: time.Now(), active: true}
	case townTradeUpdate:
		if t.trade.id == id {
			t.trade.revision, t.trade.theirs = binary.LittleEndian.Uint32(pkt[168:]), true
		}
	}
}

func (b *bot) tradePacket(action byte, trade townTrade) []byte {
	pkt := wire.Build(wire.OpTradeDecision, uint16(b.id.Load()), 172)
	for slot := range 15 {
		pkt[132+slot] = 0xFF
	}
	if trade.mine != nil {
		copy(pkt[12:152], trade.mine)
	}
	if trade.checked {
		pkt[152] = 1
	}
	binary.LittleEndian.PutUint16(pkt[154:], trade.peer)
	pkt[156], pkt[157] = 1, action
	binary.LittleEndian.PutUint64(pkt[160:], trade.id)
	binary.LittleEndian.PutUint32(pkt[168:], trade.revision)
	return pkt
}

// stepTrade advances the exchange with the partner. It reports true while the exchange is open.
func (t *town) stepTrade(b *bot, now time.Time) (bool, []byte) {
	trade := &t.trade
	if trade.id != 0 && now.Sub(trade.since) > townTradeLimit {
		end := b.tradePacket(townTradeEnd, townTrade{id: trade.id, peer: trade.peer})
		*trade = townTrade{}
		return true, end
	}
	switch {
	case trade.id == 0:
		if b.index%2 == 0 || now.Before(t.nextTrade) {
			return false, nil
		}
		partner, visible := t.names[strings.ToUpper(generatedCharacterName(b.townPrefix(), townPartner(b.index)-1))]
		t.nextTrade = now.Add(time.Duration(12+b.rng.Intn(10)) * time.Second)
		if !visible {
			return false, nil
		}
		t.inviteID++
		b.counters.town.invited.Add(1)
		return true, b.tradePacket(townTradeInvite, townTrade{id: t.inviteID, peer: partner})
	case trade.invited:
		trade.invited = false
		return true, b.tradePacket(townTradeActive, *trade)
	case trade.active && trade.mine == nil:
		trade.mine = make([]byte, 140)
		for slot := range 15 {
			trade.mine[120+slot] = 0xFF
		}
		count, limit := 0, 1+b.rng.Intn(3)
		for slot, item := range t.carry[:townInventory] {
			if item.Index == townTradeItem && count < limit {
				wire.PutItem(trade.mine, 8*count, item)
				trade.mine[120+count] = byte(slot)
				count++
			}
		}
		if t.gold > 1_000_000 {
			binary.LittleEndian.PutUint32(trade.mine[136:], uint32(1+b.rng.Intn(100_000)))
		}
		trade.offered = now
		return true, b.tradePacket(townTradeUpdate, *trade)
	case trade.active && trade.theirs && !trade.checked && now.Sub(trade.offered) >= townTradeReview:
		trade.checked = true
		return true, b.tradePacket(townTradeUpdate, *trade)
	}
	return true, nil
}

func (b *bot) townPrefix() string {
	if b.config.CharacterPrefix == "" {
		return "Bot"
	}
	return b.config.CharacterPrefix
}

func (b *bot) near(at targetPosition) bool {
	return chebyshevDistance(uint16(b.predictedX.Load()), uint16(b.predictedY.Load()), at.x, at.y) <= townInteraction
}

// townGoal keeps the crafters at the Compositor and the buyers at the merchant.
func (b *bot) townGoal() targetPosition {
	if townCrafter(b.index) {
		return townCompositor.at
	}
	return townMerchant.at
}

// townBusy keeps a bot still during a trade. Movement cancels the trade.
func (b *bot) townBusy() bool {
	if b.town == nil {
		return false
	}
	b.town.mu.Lock()
	defer b.town.mu.Unlock()
	return b.town.trade.id != 0
}

func (b *bot) townAction(now time.Time) error {
	t := b.town
	t.mu.Lock()
	open, pkt := t.stepTrade(b, now)
	if !open {
		pkt = t.commerce(b, now)
	}
	t.mu.Unlock()
	if pkt == nil {
		return nil
	}
	return b.send(pkt)
}

func (t *town) commerce(b *bot, now time.Time) []byte {
	if townShopkeeper(b.index) {
		if t.selling == 0 && !now.Before(t.nextShop) && t.nextCargo+townShopSlots <= townCargoSlots {
			return t.openShop(b, now)
		}
		return nil
	}
	if townCrafter(b.index) {
		if !now.Before(t.nextCraft) && b.near(townCompositor.at) {
			t.nextCraft = now.Add(time.Duration(10+b.rng.Intn(10)) * time.Second)
			return t.craft(b)
		}
		return nil
	}
	t.turn++
	switch t.turn % 5 {
	case 0:
		if t.merchant != 0 && b.near(townMerchant.at) {
			request := wire.Build(wire.OpMerchantRequestV1, uint16(b.id.Load()), 20)
			binary.LittleEndian.PutUint16(request[12:], t.merchant)
			binary.LittleEndian.PutUint16(request[14:], 1)
			binary.LittleEndian.PutUint32(request[16:], uint32(t.turn))
			return request
		}
	case 1:
		for id := range t.shops { // the map order selects a shop
			t.browsing = id
			request := wire.Build(wire.OpReqTradeList, uint16(b.id.Load()), 16)
			binary.LittleEndian.PutUint32(request[12:], uint32(id))
			return request
		}
	case 2:
		return t.discard(b)
	case 3, 4:
		return t.pickUp(b)
	}
	return nil
}

func (t *town) openShop(b *bot, now time.Time) []byte {
	self := uint16(b.id.Load())
	pkt := wire.Build(wire.OpAutoTrade, self, 196)
	copy(pkt[12:], "load")
	for k := range townShopSlots {
		wire.PutItem(pkt, 36+8*k, model.Item{Index: townTradeItem})
		pkt[132+k] = byte(t.nextCargo + k)
		binary.LittleEndian.PutUint32(pkt[144+4*k:], uint32(1000+b.rng.Intn(50_000)))
	}
	binary.LittleEndian.PutUint16(pkt[194:], self)
	t.nextCargo += townShopSlots
	t.selling, t.nextShop = townShopSlots, now.Add(5*time.Second)
	b.counters.town.shops.Add(1)
	return pkt
}

func (t *town) craft(b *bot) []byte {
	pkt := wire.Build(wire.OpCombineCompositor, uint16(b.id.Load()), 84)
	used := map[int]bool{}
	for k, want := range TownRecipe {
		found := -1
		for slot, item := range t.carry[:townInventory] {
			if !used[slot] && item.Index == want.Index && item.Eff == want.Eff {
				found = slot
				break
			}
		}
		if found < 0 {
			return nil
		}
		used[found] = true
		wire.PutItem(pkt, 12+8*k, t.carry[found])
		pkt[76+k] = byte(found)
	}
	pkt[82], pkt[83] = 0xFF, 0xFF
	b.counters.town.crafts.Add(1)
	return pkt
}

// discard drops one unit, or deletes it when the inventory is almost full.
func (t *town) discard(b *bot) []byte {
	slot, free, cheap := -1, 0, -1
	for k, item := range t.carry[:townInventory] {
		switch {
		case item.Index == 0:
			free++
		case item.Index == townTradeItem:
			slot = k
		default:
			cheap = k
		}
	}
	self := uint16(b.id.Load())
	if free < 20 {
		if cheap < 0 {
			cheap = slot
		}
		if cheap < 0 {
			return nil
		}
		pkt := wire.Build(wire.OpDeleteItem, self, 20)
		binary.LittleEndian.PutUint32(pkt[12:], uint32(cheap))
		binary.LittleEndian.PutUint32(pkt[16:], uint32(t.carry[cheap].Index))
		b.counters.town.deletes.Add(1)
		return pkt
	}
	if slot < 0 {
		return nil
	}
	pkt := wire.Build(wire.OpDropItem, self, 32)
	binary.LittleEndian.PutUint32(pkt[12:], 1)
	binary.LittleEndian.PutUint32(pkt[16:], uint32(slot))
	binary.LittleEndian.PutUint16(pkt[24:], uint16(b.predictedX.Load()))
	binary.LittleEndian.PutUint16(pkt[26:], uint16(b.predictedY.Load()))
	b.counters.town.drops.Add(1)
	return pkt
}

func (t *town) pickUp(b *bot) []byte {
	free := -1
	for slot, item := range t.carry[:townInventory] {
		if item.Index == 0 {
			free = slot
			break
		}
	}
	x, y := uint16(b.predictedX.Load()), uint16(b.predictedY.Load())
	for id, at := range t.drops {
		if free < 0 {
			return nil
		}
		if chebyshevDistance(x, y, at.x, at.y) > 2 {
			continue
		}
		delete(t.drops, id) // another try needs a new view of the item
		pkt := wire.Build(wire.OpGetItem, uint16(b.id.Load()), 28)
		binary.LittleEndian.PutUint32(pkt[12:], 1)
		binary.LittleEndian.PutUint32(pkt[16:], uint32(free))
		binary.LittleEndian.PutUint16(pkt[20:], id)
		b.counters.town.pickUps.Add(1)
		return pkt
	}
	return nil
}

// answerTown sends the purchase that follows a list, as a player who clicks at once.
func (b *bot) answerTown(pkt []byte) error {
	h := wire.ParseHeader(pkt)
	self := uint16(b.id.Load())
	switch {
	case h.Type == wire.OpMerchantListV1 && len(pkt) == 352:
		best := -1
		for k := range 27 {
			price := binary.LittleEndian.Uint32(pkt[244+4*k:])
			if binary.LittleEndian.Uint16(pkt[16+8*k:]) != 0 && price != 0 &&
				(best < 0 || price < binary.LittleEndian.Uint32(pkt[244+4*best:])) {
				best = k
			}
		}
		if best < 0 {
			return nil
		}
		buy := wire.Build(wire.OpMerchantBuyV1, self, 40)
		copy(buy[12:14], pkt[236:238])
		binary.LittleEndian.PutUint16(buy[14:], uint16(best%9+27*(best/9)))
		copy(buy[24:28], pkt[240:244])
		copy(buy[28:36], pkt[16+8*best:])
		copy(buy[36:40], pkt[244+4*best:])
		b.counters.town.npcBuys.Add(1)
		return b.send(buy)
	case h.Type == wire.OpShopBrowse && len(pkt) == 208:
		shop := binary.LittleEndian.Uint16(pkt[194:])
		for k := range townShopSlots {
			if binary.LittleEndian.Uint16(pkt[36+8*k:]) == 0 {
				continue
			}
			buy := wire.Build(wire.OpReqBuyAutoTrade, self, 36)
			binary.LittleEndian.PutUint32(buy[12:], uint32(k))
			binary.LittleEndian.PutUint16(buy[16:], shop)
			copy(buy[20:24], pkt[144+4*k:])
			copy(buy[24:26], pkt[192:194])
			copy(buy[28:36], pkt[36+8*k:])
			b.counters.town.shopBuys.Add(1)
			return b.send(buy)
		}
	}
	return nil
}
