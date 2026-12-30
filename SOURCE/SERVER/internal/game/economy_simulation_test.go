package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"maps"
	"math/rand"
	"os"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// The economy simulation drives the packet handlers with random player actions
// and accounts for every item and gold unit. The ledger in
// economy_ledger_test.go explains each change of the live state, and each check
// proves that the durable state has the same totals.
//
// One seed gives one exact sequence: a single store worker runs in order, and
// the actor receives results only at points that the seed selects.
//
//	WYD_ECONOMY_SEEDS       number of seeds per mode
//	WYD_ECONOMY_STEPS       steps per seed
//	WYD_ECONOMY_FIRST_SEED  first seed, to repeat a reported failure
const (
	economyPlayers     = 10
	economyBaseX       = uint16(2100)
	economyBaseY       = uint16(2100)
	economyLastActions = 12
)

type economyConfig struct {
	seed  int64
	steps int
	// unknownCommits also loses COMMIT acknowledgements. Those accounts stay
	// fenced until recover, so the loss check waits for the last one.
	unknownCommits bool
	services       bool // adds the artisans and the gamble machine
	rewards        bool // adds kills, quests, Donate and the city treasury
	evolution      bool // adds seals and changes of the character
	instances      bool // adds a Water room and Rune Track claims
	// defect corrupts the durable copy of each write after the first 50, as a
	// wrong handler would. before holds the replaced accounts.
	defect func(stored, before []*model.Account) bool
	mirror economyMirror
}

type economyStore struct {
	*criticalTestStore // unused entry points of store.Store
	cfg                economyConfig
	rejection          error

	mu        sync.Mutex
	accounts  map[string]*model.Account
	attempts  map[string]int
	writes    int
	rejected  int
	unknown   int
	corrupted bool
	guilds    *model.GuildRegistry
	applied   map[int64]bool // Donate credits
	unnamed   string         // first item that reached the store without a UID
	mirror    economyMirror  // receives each stored write, in the same order
	mirrorErr error
	lose      string // the next write of this account loses its answer
}

var errEconomyUnknownCommit = errors.New("economy simulation: commit acknowledgement lost")

// commit draws the outcome from the seed, the account and its attempt number.
// The World may submit independent accounts in map order, so a shared random
// stream would not repeat.
func (s *economyStore) commit(accounts ...*model.Account) error {
	return s.commitGuilds(nil, accounts...)
}

func (s *economyStore) commitGuilds(guilds *model.GuildRegistry, accounts ...*model.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, account := range accounts {
		economyHoldings(account, func(_ string, item *model.Item) {
			if item.Index != 0 && item.UID == "" && s.unnamed == "" {
				s.unnamed = fmt.Sprintf("item %d of %s", item.Index, account.Name)
			}
		})
	}
	name := "instances" // a room without a member
	for i, account := range accounts {
		if i == 0 || account.Name < name {
			name = account.Name
		}
	}
	s.attempts[name]++
	hash := fnv.New64a()
	fmt.Fprintf(hash, "%d/%s/%d", s.cfg.seed, name, s.attempts[name])
	rng := rand.New(rand.NewSource(int64(hash.Sum64())))
	roll := rng.Float64()
	lose := s.lose != "" && slices.ContainsFunc(accounts, func(account *model.Account) bool { return account.Name == s.lose })
	if lose {
		s.lose = ""
	} else if roll < 0.02 {
		s.rejected++
		return s.rejection
	}
	if lose || s.cfg.unknownCommits && (roll < 0.022 || name == "economy03" && s.attempts[name] == s.cfg.certainLoss()) {
		s.unknown++
		xid := economyXID(s.unknown, rng.Intn(2) == 0)
		if strings.HasSuffix(xid, " committed") {
			s.put(accounts)
			s.putGuilds(guilds)
		}
		return &store.UnresolvedCommitError{XID: xid, Cause: errEconomyUnknownCommit}
	}
	s.put(accounts)
	s.putGuilds(guilds)
	return nil
}

func (s *economyStore) putGuilds(guilds *model.GuildRegistry) {
	if guilds != nil {
		s.guilds = guilds.Clone()
	}
}

func (s *economyStore) put(accounts []*model.Account) (stored, before []*model.Account) {
	s.writes++
	if s.mirror != nil && s.mirrorErr == nil && len(accounts) != 0 { // a room write can have no account
		s.mirrorErr = s.mirror.SaveCriticalAccounts(accounts...)
	}
	for _, account := range accounts {
		before = append(before, s.accounts[account.Name])
		s.accounts[account.Name] = accountPersistenceSnapshot(account)
		stored = append(stored, s.accounts[account.Name])
	}
	if s.cfg.defect != nil && s.writes > 50 && s.cfg.defect(stored, before) {
		s.corrupted = true
	}
	return stored, before
}

func (s *economyStore) load(name string) *model.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return accountPersistenceSnapshot(s.accounts[name])
}

func (s *economyStore) counters() (writes, rejected, unknown int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes, s.rejected, s.unknown
}

func (s *economyStore) SaveAccount(a *model.Account) error             { return s.commit(a) }
func (s *economyStore) SaveAccounts(a ...*model.Account) error         { return s.commit(a...) }
func (s *economyStore) SaveCriticalAccounts(a ...*model.Account) error { return s.commit(a...) }
func (s *economyStore) SavePlayerStateBatch(g *model.GuildRegistry, _ string, _ *model.CharState, a ...*model.Account) error {
	return s.commitGuilds(g, a...)
}
func (s *economyStore) SaveCriticalInstanceState(_ *model.InstanceStateSnapshot, a ...*model.Account) error {
	return s.commit(a...)
}
func (s *economyStore) SaveCriticalGameState(g *model.GuildRegistry, _ *model.InstanceStateSnapshot,
	_ string, _ *model.CharState, a ...*model.Account) error {
	return s.commitGuilds(g, a...)
}
func (s *economyStore) SaveCriticalGameStateRows(g *model.GuildRegistry, _ []store.GuildParticipant, _ *model.InstanceStateSnapshot,
	_ []store.InstanceParticipant, _ string, _ *model.CharState, a ...*model.Account) error {
	return s.commitGuilds(g, a...)
}

// economyTotals counts units, so a split or a merge does not change it.
type economyTotals struct {
	gold  uint64
	items map[uint16]uint64
	uids  map[string]economyItem
}

type economyItem struct {
	where string
	item  model.Item
}

// economyChanges lists what moved between two checks, to explain a failure.
func economyChanges(before, after economyTotals, index uint16) string {
	var lines []string
	for uid, old := range before.uids {
		if now, exists := after.uids[uid]; old.item.Index == index && (!exists || now != old) {
			lines = append(lines, fmt.Sprintf("%s %v %s -> %v %s", uid, old.item.Eff, old.where, now.item.Eff, now.where))
		}
	}
	for uid, now := range after.uids {
		if _, existed := before.uids[uid]; now.item.Index == index && !existed {
			lines = append(lines, fmt.Sprintf("%s new -> %v %s", uid, now.item.Eff, now.where))
		}
	}
	sort.Strings(lines)
	return "\nchanges of the item:\n  " + strings.Join(lines, "\n  ")
}

func (e *economySimulation) units(item model.Item) uint64 {
	if model.IsMount(item.Index) || model.IsMountEgg(item.Index) {
		return 1 // the effect bytes hold its state, not an amount
	}
	if e.stackable[item.Index] {
		if _, count, ok := stackSignature(item); ok && count > 0 {
			return uint64(count)
		}
	}
	// A packet of an item that players cannot join also holds units.
	return uint64(itemStackAmount(item))
}

func (e *economySimulation) addItem(total *economyTotals, item model.Item, where string) error {
	if item.Index == 0 {
		return nil
	}
	total.items[item.Index] += e.units(item)
	if item.UID == "" {
		return fmt.Errorf("item %d has no UID in %s", item.Index, where)
	}
	if other, duplicated := total.uids[item.UID]; duplicated {
		return fmt.Errorf("duplicated UID %s of item %d in %s and %s", item.UID, item.Index, other.where, where)
	}
	total.uids[item.UID] = economyItem{where, item}
	return nil
}

func (e *economySimulation) addAccount(total *economyTotals, account *model.Account) error {
	total.gold += uint64(account.CargoGold)
	if net := netDonate(account); net != 0 {
		total.items[economyDonate] += uint64(net) // the sum wraps, and the ledger reads it as signed
	}
	for c := range account.Chars {
		total.gold += uint64(account.Chars[c].Gold)
	}
	var failure error
	economyHoldings(account, func(where string, item *model.Item) {
		if failure == nil && item.Index != 0 {
			failure = e.addItem(total, *item, account.Name+" "+where)
		}
	})
	return failure
}

// economyHoldings visits every item of an account. The other form and the
// sealed characters keep their own equipment.
func economyHoldings(account *model.Account, visit func(where string, item *model.Item)) {
	each := func(where string, items []model.Item) {
		for i := range items {
			visit(where, &items[i])
		}
	}
	char := func(char *model.Char) {
		each("inventory", char.Inv[:])
		each("equipment", char.Equip[:])
		if char.AlternateCelestial != nil {
			visit("other form", &char.AlternateCelestial.Face)
		}
	}
	each("cargo", account.Cargo[:])
	for c := range account.Chars {
		char(&account.Chars[c])
	}
	for c := range account.CelestialCapsules {
		char(&account.CelestialCapsules[c].Character)
	}
}

type economySimulation struct {
	cfg     economyConfig
	w       *World
	st      *economyStore
	clock   *fakeClock
	rng     *rand.Rand
	bank    *Mob
	shop    *Mob
	recipe  [combineSlots]model.Item
	recipes []economyRecipe
	names   []string
	players []*Player
	session int64

	history []economyPacket
	recent  []string
	step    int

	base    economyTotals // durable state at the last check
	live    economyCount
	booked  economyCount // expected durable totals
	intents []economyIntent
	fault   error

	supplied       int    // items that the services profile created
	jackpot        uint32 // shared pool before the current event
	loot           []model.Item
	kills          int
	credits        int64
	sent           []*economyCredit
	requests       uint32
	finished       map[int]bool    // accounts that finished the single quest
	joined         map[int]bool    // accounts that the guild recruited
	answered       map[string]bool // quiz rounds that an account used
	evolved        map[string]bool // one-time changes that an account made
	souls          int             // characters, active or sealed
	sealed         int             // characters that became a seal
	released       int             // seals that became a character
	held, previous economyHoldingState
	moved          int            // transfers between players
	changes        map[string]int // items changed by each action
	recoveries     map[uint64]*economyRecovery
	recovered      map[string]int // final status of the recovered writes
	rooms          map[*Mob]bool  // room monsters that a player killed
	runes          *ItemInstance  // the open Uxmal room
	runeRooms      int
	exp            economyExpRooms // rooms that pay experience
	nightmare      economyNightmare
	holds          map[string]economyRoomHold // rooms with a pending write
	runesPaid      int                        // earlier payments when the open room began
	switched       int                        // changes between the two Celestial forms
	capsules       int                        // sealed characters at the last check

	stackable map[uint16]bool

	grounded    map[string]int  // kills whose loot fell on the ground
	paid        map[string]bool // one-time exchanges of an account
	lost        int             // chosen writes that lost their answer and recovered
	quizRound   string
	quizClaimed map[string]bool
	quizLost    int // rounds that kept a claim after a lost answer

	attempts, committed, settled map[string]int

	trace func(string) // receives the state before each step
}

type economyPacket struct {
	player int
	pkt    []byte
}

func newEconomySimulation(t *testing.T, cfg economyConfig) *economySimulation {
	t.Helper()
	fixtures, err := eventFixtures()
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	e := &economySimulation{cfg: cfg, rng: rand.New(rand.NewSource(cfg.seed)),
		finished: map[int]bool{}, recoveries: map[uint64]*economyRecovery{}, changes: map[string]int{}, recovered: map[string]int{},
		clock:    newFakeClock(economyStart(cfg.evolution)),
		attempts: map[string]int{}, committed: map[string]int{}, settled: map[string]int{}, stackable: map[uint16]bool{}}
	e.st = &economyStore{criticalTestStore: &criticalTestStore{}, cfg: cfg, rejection: criticalCertifiedRejection(t), mirror: cfg.mirror,
		accounts: map[string]*model.Account{}, attempts: map[string]int{}, applied: map[int64]bool{},
	}
	e.w, err = NewWorld(e.st, npcs, nil, model.Catalog{Items: fixtures.items}, [model.MaxCarry]int{},
		fixtures.volatiles, model.CharacterTemplateFile{}, fixtures.terrain, WithClock(e.clock),
		WithRNG(rand.New(rand.NewSource(cfg.seed))), WithGameplayLog("quiet"), WithNPCGenerLog("quiet"),
		WithCriticalPersistence(1, 256))
	if err != nil {
		t.Fatal(err)
	}
	// The testing package retains cleanup functions until the parent test ends.
	// Release the world here, or many seeds fill the memory.
	stop := e.w.criticalWrites.queue.closeAdmission
	t.Cleanup(func() {
		stop()
		stop = nil
	})
	for index := range fixtures.items {
		e.stackable[index] = e.w.isStackableItem(index)
	}
	var found bool
	if e.recipe, found = e.findRecipe(); !found {
		t.Fatal("the catalog has no Compositor recipe")
	}
	stock := make([]model.Item, 0, 9)
	stock = append(stock, model.Item{Index: economyMoneyItem, Eff: [6]byte{effectAmount, 1}}, model.Item{Index: economyPotion})
	stock = append(stock, e.recipe[:3]...)
	e.shop = &Mob{ID: 1501, X: economyBaseX, Y: economyBaseY + 1, Def: &model.NPCDef{Name: "EconomyShop", Vende: stock,
		Score: &model.Score{Merchant: nativeShopMerchant, MaxHP: 10, CurHP: 10}}}
	artisan := &Mob{ID: 1502, X: economyBaseX + 1, Y: economyBaseY + 1, Def: &model.NPCDef{Name: "Compositor",
		Score: &model.Score{Merchant: craftingMerchant, MaxHP: 10, CurHP: 10}}}
	e.bank = &Mob{ID: 1500, X: economyBaseX, Y: economyBaseY, Def: &model.NPCDef{Name: "EconomyBank",
		Score: &model.Score{Merchant: cargoMerchantType, MaxHP: 10, CurHP: 10}}}
	for _, npc := range []*Mob{e.bank, e.shop, artisan} {
		e.w.mobs = append(e.w.mobs, npc)
		e.w.mobsByID[npc.ID] = npc
		e.w.registerMobSpatial(npc)
	}
	if cfg.services {
		if err := e.addServices(); err != nil {
			t.Fatal(err)
		}
	}
	if cfg.rewards {
		e.addRewards()
		e.addEvents()
		e.addBosses()
		if err := errors.Join(e.fault, e.addQuests()); err != nil {
			t.Fatal(err)
		}
	}
	if cfg.evolution {
		e.addEvolution()
	}
	if cfg.instances {
		e.addInstances()
	}
	e.seedAccounts(t, fixtures.items)
	e.players = make([]*Player, economyPlayers)
	for i := range e.players {
		e.enter(i)
	}
	for _, p := range e.players {
		e.w.refreshPlayerVisibility(p)
	}
	return e
}

func (e *economySimulation) seedAccounts(t *testing.T, catalog map[uint16]model.ItemDef) {
	tradable := func(index uint16) bool {
		return e.w.validateTradableItems([maxTradeItems]model.Item{{Index: index}}) == nil &&
			!e.w.itemIsAccountBound(model.Item{Index: index})
	}
	var stacks, uniques []uint16
	for index := uint16(400); index < 6500; index++ {
		def, exists := catalog[index]
		if !exists || !tradable(index) {
			continue
		}
		if e.w.isStackableItem(index) {
			// A recall selects its cell outside the seeded generator. The minimum
			// activity was measured with powders, not with basic potions.
			if rule, _, _ := e.w.volatiles.Rule(index); len(stacks) < 2 && rule.Action != "recall" && rule.Action != "restore" {
				stacks = append(stacks, index)
			}
		} else if index >= 1100 && def.Price > 100 && len(uniques) < 4 {
			uniques = append(uniques, index)
		}
	}
	if len(stacks) != 2 || len(uniques) != 4 {
		t.Fatalf("catalog fixture has stacks=%v uniques=%v", stacks, uniques)
	}
	e.loot = []model.Item{amountOf(420, 3), {Index: economyPotion}, {Index: uniques[0]}}
	uid := 0
	item := func(index uint16, amount byte) model.Item {
		uid++
		it := model.Item{Index: index, UID: fmt.Sprintf("%032x", uid)}
		if amount > 0 {
			it.Eff[0], it.Eff[1] = effectAmount, amount
		}
		return it
	}
	for i := range economyPlayers {
		name := fmt.Sprintf("economy%02d", i)
		account := &model.Account{Name: name, PasswordHash: "hash", CargoGold: 500_000, Chars: []model.Char{{
			Name: fmt.Sprintf("Economy%02d", i), UID: fmt.Sprintf("%032x", 0xC000+i),
			X: economyBaseX + uint16(i%5), Y: economyBaseY + uint16(i/5), Gold: uint32(1_000_000 * (i + 1)),
			Score: &model.Score{Version: model.ScoreVersion, Level: 300, MaxHP: 1_000_000, CurHP: 1_000_000, MaxMP: 1000, CurMP: 1000}}}}
		char := &account.Chars[0]
		if i < 2 { // two accounts start at the gold limit
			char.Gold, account.CargoGold = maxCharacterGold-1000, maxCharacterGold-1000
		}
		for slot := range 22 {
			if slot < 14 {
				char.Inv[slot] = item(stacks[slot%2], byte(1+e.rng.Intn(120)))
				account.Cargo[slot] = item(stacks[slot%2], byte(1+e.rng.Intn(120)))
			} else {
				char.Inv[slot] = item(uniques[slot%4], 0)
				account.Cargo[slot] = item(uniques[slot%4], 0)
			}
		}
		if e.cfg.services {
			prepareServiceAccount(i, char)
			char.Equip[circleSlot] = item([]uint16{447, 692}[i%2], 0)
		}
		if e.cfg.rewards {
			char.GuildID, char.GuildRank = 0, 0
			if i == 0 {
				char.GuildID, char.GuildRank = 1, model.GuildRankLeader
			}
			char.Equip[1] = item(economyHelmet, 0)
			if economyNovice(i) {
				char.Score.Level = 10
				char.Equip[6] = item(economyWeapon, 0)
			}
		}
		char.Inv[22], char.Inv[23] = item(economyMoneyItem, 5), item(economyMoneyItem, 5)
		char.Inv[24], char.Inv[25] = item(economyEyeWax, 0), item(economyPotion, 0)
		if e.cfg.evolution {
			e.prepareEvolution(i, account, item)
		}
		if e.cfg.instances {
			e.prepareNightmare(i, char)
		}
		account.Cargo[22], account.Cargo[23] = item(economyEyeWax, 0), item(economyMoneyItem, 5)
		e.names = append(e.names, name)
		e.st.accounts[name] = accountPersistenceSnapshot(account)
		if e.cfg.mirror != nil {
			if err := e.cfg.mirror.SaveCriticalAccounts(e.st.accounts[name]); err != nil {
				e.st.mirrorErr = err
			}
		}
	}
}

// enter admits a player from the durable account, as a login does.
func (e *economySimulation) enter(i int) {
	account := e.st.load(e.names[i])
	slot := 0
	if e.cfg.evolution {
		for c := range account.Chars {
			if account.Chars[c].Name != "" && e.rng.Intn(2) == 0 {
				slot = c
			}
		}
	}
	e.session++
	s := net.NewTestSession(e.session, 1<<14)
	p := &Player{ID: uint16(i + 1), Session: s, Account: account, Char: &account.Chars[slot], CharSlot: slot, InWorld: true,
		Visible: map[uint16]struct{}{}, criticalLifecycle: &criticalPlayerLifecycle{}}
	// A login does not use a tile that a pending teleport reserved.
	p.X, p.Y = e.w.findFreePlayerPosition(economyBaseX+uint16(i%5), economyBaseY+uint16(i/5), 5, p)
	e.w.players[s], e.w.playersByID[p.ID] = p, p
	e.w.accountSessions[accountSessionKey(account.Name)] = s
	e.w.indexPlayerCharacter(p)
	e.w.refreshPlayerVisibility(p)
	e.players[i] = p
}

func (e *economySimulation) quarantined(i int) bool {
	return e.w.criticalWrites.queue.failedAccounts[accountSessionKey(e.names[i])] != 0
}

func (e *economySimulation) online(i int) bool {
	p := e.players[i]
	return !e.quarantined(i) && !p.Session.IsClosed() && e.w.players[p.Session] == p && p.InWorld
}

// deliver applies up to limit results. It waits before each one, because a
// continuation may start the next write, whose timing must not change the run.
func (e *economySimulation) deliver(limit int) error {
	queue := e.w.criticalWrites.queue
	deadline := time.Now().Add(10 * time.Second)
	for range limit {
		for {
			running := 0
			for _, pending := range queue.pending {
				if !pending.completed && pending.parked == nil {
					running++
				}
			}
			if len(queue.results) >= running {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("the store worker did not finish %d write(s)", running)
			}
			runtime.Gosched()
		}
		if len(queue.results) == 0 {
			return nil
		}
		e.w.processCriticalCompletions(1)
		e.observe("a completed write")
		e.noteQuarantines()
	}
	return nil
}

func (e *economySimulation) idle() bool {
	return len(e.w.criticalWrites.queue.pending) == e.w.criticalWrites.queue.quarantined
}

// settle delivers every result, including rejected final saves that wait for
// their next attempt.
func (e *economySimulation) settle() error {
	for range 200 {
		if err := e.deliver(64); err != nil {
			return err
		}
		if !e.idle() {
			continue
		}
		waiting := false
		for _, retained := range e.w.criticalDisconnects {
			waiting = waiting || !e.w.criticalPlayerWriteReserved(retained.player)
		}
		if !waiting || e.roomsContained() {
			return nil
		}
		e.clock.Advance(criticalRetryMaxDelay)
		e.w.resumeCriticalDisconnects(8)
	}
	return fmt.Errorf("writes or disconnects never settled: pending=%d disconnects=%d",
		len(e.w.criticalWrites.queue.pending), len(e.w.criticalDisconnects))
}

func (e *economySimulation) send(i int, action string, pkt []byte) {
	if !e.online(i) {
		return
	}
	p := e.players[i]
	binary.LittleEndian.PutUint16(pkt, uint16(len(pkt)))
	e.attempts[action]++
	e.recent = append(e.recent, fmt.Sprintf("step %d %s %s %x", e.step, e.names[i], action, pkt[4:min(len(pkt), 36)]))
	if len(e.recent) > economyLastActions {
		e.recent = e.recent[1:]
	}
	saved := economyPacket{i, slices.Clone(pkt)}
	if len(e.history) < 200 {
		e.history = append(e.history, saved)
	} else {
		e.history[e.rng.Intn(len(e.history))] = saved
	}
	e.nightmare.otherAction(p, action)
	e.declare(i, action, pkt)
	e.w.handle(command{s: p.Session, pkt: slices.Clone(pkt)})
	e.observe(action)
}

func (e *economySimulation) packet(op uint16, p *Player, size int) []byte {
	return wire.Build(op, p.ID, size)
}

// slot prefers an occupied slot, but also returns empty ones.
func (e *economySimulation) slot(p *Player, cargo bool) int {
	for range 6 {
		slot := e.rng.Intn(26)
		if cargo && p.Account.Cargo[slot].Index != 0 || !cargo && p.Char.Inv[slot].Index != 0 {
			return slot
		}
	}
	return e.rng.Intn(model.PlayerCarrySlots)
}

func (e *economySimulation) split(i int) {
	p := e.players[i]
	slot := e.slot(p, false)
	amount := uint32(1)
	if _, count, ok := stackSignature(p.Char.Inv[slot]); ok && count > 1 {
		amount = uint32(1 + e.rng.Intn(int(count)-1))
	}
	b := e.packet(wire.OpSplitItem, p, 24)
	binary.LittleEndian.PutUint32(b[12:], uint32(slot))
	binary.LittleEndian.PutUint32(b[16:], uint32(p.Char.Inv[slot].Index))
	binary.LittleEndian.PutUint32(b[20:], amount)
	e.send(i, "split", b)
}

func (e *economySimulation) move(i int) {
	p := e.players[i]
	b := e.packet(wire.OpSwapItem, p, 20)
	b[12], b[14] = byte(1+e.rng.Intn(2)), byte(1+e.rng.Intn(2))
	b[13], b[15] = byte(e.slot(p, b[12] == 2)), byte(e.slot(p, b[14] == 2))
	if e.rng.Intn(3) == 0 {
		b[15] = byte(e.rng.Intn(64))
	}
	binary.LittleEndian.PutUint32(b[16:], uint32(e.bank.ID))
	e.send(i, "move", b)
}

func (e *economySimulation) cargoGold(i int) {
	p, op := e.players[i], uint16(wire.OpDeposit)
	if e.rng.Intn(2) == 0 {
		op = wire.OpWithdraw
	}
	b := e.packet(op, p, 16)
	binary.LittleEndian.PutUint32(b[12:], uint32(e.rng.Intn(3_000_000)))
	e.send(i, "cargo gold", b)
}

func (e *economySimulation) drop(i int) {
	p := e.players[i]
	b := e.packet(wire.OpDropItem, p, 32)
	place := 1 + e.rng.Intn(2)
	binary.LittleEndian.PutUint32(b[12:], uint32(place))
	binary.LittleEndian.PutUint32(b[16:], uint32(e.slot(p, place == 2)))
	binary.LittleEndian.PutUint16(b[24:], p.X)
	binary.LittleEndian.PutUint16(b[26:], p.Y)
	e.send(i, "drop", b)
}

func (e *economySimulation) remove(i int) {
	p := e.players[i]
	slot := e.slot(p, false)
	b := e.packet(wire.OpDeleteItem, p, 20)
	binary.LittleEndian.PutUint32(b[12:], uint32(slot))
	binary.LittleEndian.PutUint32(b[16:], uint32(p.Char.Inv[slot].Index))
	e.send(i, "delete", b)
}

// expireDrops removes old drops, as the World tick does.
func (e *economySimulation) expireDrops() {
	e.w.tickGroundItems(e.clock.Now())
	e.observe("ground expiry")
}

// pickUp makes the player on the cell and another player compete for one item.
func (e *economySimulation) pickUp(j int) {
	ids := make([]uint16, 0, len(e.w.groundItems))
	for id, ground := range e.w.groundItems {
		if !ground.Permanent {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	slices.Sort(ids)
	id := ids[e.rng.Intn(len(ids))]
	ground := e.w.groundItems[id]
	owner := int(ground.X-economyBaseX) + 5*int(ground.Y-economyBaseY)
	competitors := []int{owner, j}
	if e.rng.Intn(2) == 0 {
		competitors = []int{j, owner}
	}
	for _, player := range competitors {
		if player < 0 || player >= economyPlayers {
			continue
		}
		b := e.packet(wire.OpGetItem, e.players[player], 28)
		binary.LittleEndian.PutUint32(b[12:], 1)
		binary.LittleEndian.PutUint32(b[16:], uint32(e.rng.Intn(model.PlayerCarrySlots)))
		binary.LittleEndian.PutUint16(b[20:], id)
		e.send(player, "pick up", b)
	}
}

func (e *economySimulation) tradePacket(p, peer *Player, action byte, id uint64, checked bool, offer *TradeState) []byte {
	b := e.packet(wire.OpTradeDecision, p, 172)
	for k := range maxTradeItems {
		b[132+k] = 0xFF
	}
	if offer != nil {
		for k, slot := range offer.CarryPos {
			if slot >= 0 {
				wire.PutItem(b, 12+k*8, offer.Items[k])
				b[132+k] = byte(slot)
			}
		}
		binary.LittleEndian.PutUint32(b[148:], offer.Gold)
	}
	if checked {
		b[152] = 1
	}
	binary.LittleEndian.PutUint16(b[154:], peer.ID)
	b[156], b[157] = 1, action
	binary.LittleEndian.PutUint64(b[160:], id)
	if peer.Trade != nil && offer != nil {
		binary.LittleEndian.PutUint32(b[168:], peer.Trade.revision)
	}
	return b
}

func (e *economySimulation) offer(p *Player) *TradeState {
	offer := &TradeState{CarryPos: emptyTradePositions()}
	used := map[int]bool{}
	for k := range e.rng.Intn(5) {
		if slot := e.slot(p, false); !used[slot] && p.Char.Inv[slot].Index != 0 {
			used[slot] = true
			offer.CarryPos[k], offer.Items[k] = int8(slot), p.Char.Inv[slot]
		}
	}
	if e.rng.Intn(2) == 0 {
		offer.Gold = uint32(e.rng.Intn(200_000))
	}
	return offer
}

func (e *economySimulation) trade(i, j int) {
	if i == j || !e.online(j) {
		return
	}
	p, q := e.players[i], e.players[j]
	e.send(i, "trade invite", e.tradePacket(p, q, tradeInvite, uint64(e.step+1), false, nil))
	if p.Trade == nil {
		return
	}
	id := p.Trade.id
	e.send(j, "trade accept", e.tradePacket(q, p, tradeActive, id, false, nil))
	mine, theirs := e.offer(p), e.offer(q)
	e.send(i, "trade offer", e.tradePacket(p, q, tradeUpdate, id, false, mine))
	e.send(j, "trade offer", e.tradePacket(q, p, tradeUpdate, id, false, theirs))
	if e.rng.Intn(6) == 0 {
		e.remove(i) // the inventory changes under an open offer
	}
	e.clock.Advance(3 * time.Second)
	e.send(i, "trade confirm", e.tradePacket(p, q, tradeUpdate, id, true, mine))
	e.clock.Advance(3 * time.Second)
	e.send(j, "trade", e.tradePacket(q, p, tradeUpdate, id, true, theirs))
	if e.rng.Intn(4) == 0 {
		e.send(j, "trade repeat", e.tradePacket(q, p, tradeUpdate, id, true, theirs))
	}
	if e.rng.Intn(8) == 0 {
		e.disconnect(j) // the peer leaves while the exchange commits
	}
}

func (e *economySimulation) openShop(i int) {
	p := e.players[i]
	b := e.packet(wire.OpAutoTrade, p, 196)
	copy(b[12:], "economy")
	for k := range 12 {
		b[132+k] = 0xFF
	}
	for k := range 3 {
		if slot := e.slot(p, true); p.Account.Cargo[slot].Index != 0 {
			wire.PutItem(b, 36+k*8, p.Account.Cargo[slot])
			b[132+k] = byte(slot)
			binary.LittleEndian.PutUint32(b[144+k*4:], uint32(1+e.rng.Intn(100_000)))
		}
	}
	binary.LittleEndian.PutUint16(b[194:], p.ID)
	e.send(i, "shop open", b)
}

// buy makes two players compete for the same shop slot.
func (e *economySimulation) buy(i, j int) {
	ids := make([]uint16, 0, len(e.w.ghostShops))
	for id := range e.w.ghostShops {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return
	}
	slices.Sort(ids)
	id := ids[e.rng.Intn(len(ids))]
	shop := e.w.ghostShops[id]
	list := e.packet(wire.OpReqTradeList, e.players[i], 16)
	binary.LittleEndian.PutUint32(list[12:], uint32(id))
	e.send(i, "shop list", list)
	for k, item := range shop.Items {
		if item.Index == 0 {
			continue
		}
		price, tax := shop.Prices[k], shop.Tax
		for _, player := range []int{i, j} {
			b := e.packet(wire.OpReqBuyAutoTrade, e.players[player], 36)
			binary.LittleEndian.PutUint32(b[12:], uint32(k))
			binary.LittleEndian.PutUint16(b[16:], id)
			binary.LittleEndian.PutUint32(b[20:], price)
			binary.LittleEndian.PutUint32(b[24:], uint32(tax))
			wire.PutItem(b, 28, item)
			e.send(player, "shop buy", b)
		}
		return
	}
}

func (e *economySimulation) disconnect(i int) {
	if e.online(i) {
		e.attempts["disconnect"]++
		e.recent = append(e.recent, fmt.Sprintf("step %d %s disconnect", e.step, e.names[i]))
		e.w.handle(command{s: e.players[i].Session})
		e.observe("disconnect")
	}
}

// replay repeats an old packet and changes one bit in half of the cases.
func (e *economySimulation) replay() {
	if len(e.history) == 0 {
		return
	}
	old := e.history[e.rng.Intn(len(e.history))]
	pkt := slices.Clone(old.pkt)
	if e.rng.Intn(2) == 0 && len(pkt) > 12 {
		pkt[12+e.rng.Intn(len(pkt)-12)] ^= byte(1 << e.rng.Intn(8))
	}
	e.resend(old.player, pkt)
}

func (e *economySimulation) resend(i int, pkt []byte) {
	e.askReplayedTicket(i, pkt)
	e.send(i, "replay", pkt)
}

func (e *economySimulation) act(i, j int) string {
	if e.cfg.services && e.rng.Intn(2) == 0 {
		return e.service(i, j)
	}
	if e.cfg.rewards && e.rng.Intn(2) == 0 {
		return e.reward(i, j)
	}
	if e.cfg.instances && e.rng.Intn(3) == 0 {
		return e.visit(i, j)
	}
	if e.cfg.evolution && (e.players[i].CharSlot != 0 || e.rng.Intn(2) == 0) {
		return e.evolve(i)
	}
	switch roll := e.rng.Intn(100); {
	case roll < 9:
		e.split(i)
		return "split"
	case roll < 23:
		e.move(i)
		return "move"
	case roll < 28:
		e.cargoGold(i)
		return "cargo gold"
	case roll < 34:
		e.drop(i)
		return "drop"
	case roll < 36:
		e.remove(i)
		return "delete"
	case roll < 44:
		e.pickUp(j)
		return "pick up"
	case roll < 60:
		e.trade(i, j)
		return "trade"
	case roll < 65:
		e.openShop(i)
		return "shop open"
	case roll < 71:
		e.buy(i, j)
		return "shop buy"
	case roll < 73:
		e.disconnect(i)
		return "disconnect"
	case roll < 78:
		e.buyNPC(i, 0)
		return "npc buy"
	case roll < 83:
		e.sellNPC(i)
		return "npc sell"
	case roll < 88:
		e.use(i)
		return "use"
	case roll < 95:
		if i -= i % 3; e.online(i) {
			e.craft(i)
		}
		return "craft"
	default:
		e.replay()
		return "replay"
	}
}

// snapshot counts the durable accounts and the items on the ground.
func (e *economySimulation) snapshot() (economyTotals, error) {
	total := economyTotals{items: map[uint16]uint64{}, uids: map[string]economyItem{}}
	e.st.mu.Lock()
	e.st.mu.Unlock()
	for _, name := range e.names {
		if err := e.addAccount(&total, e.st.load(name)); err != nil {
			return total, err
		}
	}
	for id, ground := range e.w.groundItems {
		if ground.Permanent || ground.criticalDrop != 0 {
			continue // a reserved drop does not exist for the players
		}
		if _, stored := total.uids[ground.Item.UID]; stored && ground.criticalReserved() {
			total.items[ground.Item.Index] += e.units(ground.Item)
			continue // an unknown pickup fences this object; nobody can take it
		}
		if err := e.addItem(&total, ground.Item, fmt.Sprintf("ground %d", id)); err != nil {
			return total, err
		}
	}
	return total, nil
}

// sameEconomy ignores slot positions. A move inside one account waits for the
// next autosave, but every other change must already be durable.
func sameEconomy(live, stored *model.Account) error {
	if live.Donate != stored.Donate || live.DonateDebt != stored.DonateDebt {
		return fmt.Errorf("donate %d/%d, debt %d/%d", live.Donate, stored.Donate, live.DonateDebt, stored.DonateDebt)
	}
	if live.Donate != 0 && live.DonateDebt != 0 {
		return fmt.Errorf("donate %d with a debt of %d", live.Donate, live.DonateDebt)
	}
	if live.CargoGold != stored.CargoGold {
		return fmt.Errorf("cargo gold %d/%d", live.CargoGold, stored.CargoGold)
	}
	// A rejected extraction can leave an empty slot in memory only.
	slot := func(account *model.Account, c int) (string, uint32) {
		if c >= len(account.Chars) {
			return "", 0
		}
		return account.Chars[c].Name, account.Chars[c].Gold
	}
	for c := range max(len(live.Chars), len(stored.Chars)) {
		name, gold := slot(live, c)
		storedName, storedGold := slot(stored, c)
		if name != storedName || gold != storedGold {
			return fmt.Errorf("slot %d is %q with %d gold, stored %q with %d", c, name, gold, storedName, storedGold)
		}
	}
	owned := func(account *model.Account) map[string]model.Item {
		items := map[string]model.Item{}
		economyHoldings(account, func(_ string, item *model.Item) {
			if item.Index != 0 {
				items[item.UID] = *item
			}
		})
		return items
	}
	a, b := owned(live), owned(stored)
	for uid, item := range a {
		if b[uid] != item {
			return fmt.Errorf("live item %+v is stored as %+v", item, b[uid])
		}
	}
	for uid, item := range b {
		if a[uid] != item {
			return fmt.Errorf("stored item %+v is live as %+v", item, a[uid])
		}
	}
	return nil
}

func (e *economySimulation) accept(now economyTotals) {
	e.base = now
	if e.w.criticalDeferredCount == 0 {
		// Every packet has run. Only the debts of the server remain.
		e.intents = slices.DeleteFunc(e.intents, func(intent economyIntent) bool { return !intent.kept })
	}
}

// check settles all writes and compares the economy with the last check. Run
// it often: a later save of correct live state hides an earlier bad write.
func (e *economySimulation) check() error {
	if err := e.settle(); err != nil {
		return err
	}
	if e.w.shuttingDown {
		return fmt.Errorf("the world entered maintenance: %w", e.w.shutdownErr)
	}
	now, err := e.snapshot()
	if err != nil {
		return err
	}
	e.st.mu.Lock()
	unnamed, mirrorErr := e.st.unnamed, e.st.mirrorErr
	e.st.mu.Unlock()
	if mirrorErr != nil {
		return fmt.Errorf("PostgreSQL refused a write that the simulation accepted: %w", mirrorErr)
	}
	if unnamed != "" {
		return fmt.Errorf("%s reached the store without a UID", unnamed)
	}
	if e.fault != nil {
		return e.fault
	}
	if err := e.checkBooks(now); err != nil {
		return err
	}
	if e.cfg.evolution {
		if err := e.checkSouls(); err != nil {
			return err
		}
	}
	if err := e.checkPaidOnce(); err != nil {
		return err
	}
	for i, p := range e.players {
		if !e.online(i) || p.PersistencePoisoned {
			continue
		}
		if err := sameEconomy(p.Account, e.st.load(e.names[i])); err != nil {
			return fmt.Errorf("live and durable state of %s differ: %w", e.names[i], err)
		}
	}
	e.accept(now)
	return nil
}

func (e *economySimulation) run() (err error) {
	defer func() {
		if err != nil {
			// CI keeps only the end of a failure, so the seed comes last.
			cause, details, _ := strings.Cut(err.Error(), "\n")
			err = fmt.Errorf("last actions:\n  %s\n%s\neconomy simulation seed=%d step=%d unknown=%t: %s",
				strings.Join(e.recent, "\n  "), details, e.cfg.seed, e.step, e.cfg.unknownCommits, cause)
		}
	}()
	start, err := e.snapshot()
	if err != nil {
		return err
	}
	e.accept(start)
	e.live, e.held = e.liveCount(), e.holdings()
	e.booked = economyCount{gold: e.live.gold, items: maps.Clone(e.live.items)}
	for e.step = range e.cfg.steps {
		if e.fault != nil {
			return e.fault
		}
		e.clock.Advance(time.Duration(120+e.rng.Intn(400)) * time.Millisecond)
		i, j := e.rng.Intn(economyPlayers), e.rng.Intn(economyPlayers)
		e.expireDrops()
		if e.cfg.instances {
			e.tickInstances()
		}
		if e.trace != nil {
			e.trace(fmt.Sprintf("step=%d player=%d peer=%d gold=%d intents=%d last=%q pending=%d disconnects=%d ground=%d shops=%d", e.step, i, j,
				e.live.gold, len(e.intents), e.recent[max(0, len(e.recent)-1):], len(e.w.criticalWrites.queue.pending), len(e.w.criticalDisconnects), len(e.w.groundItems), len(e.w.ghostShops)))
		}
		if e.quarantined(i) {
			if e.rng.Intn(4) == 0 {
				if err := e.recover(i); errors.Is(err, errEconomyContained) {
					return nil
				} else if err != nil {
					return err
				}
			}
			continue
		}
		if !e.online(i) {
			if p := e.players[i]; !p.InWorld && !p.Session.IsClosed() && e.w.players[p.Session] == p && !e.quarantined(i) {
				// A seal returned the player to the character selection.
				e.w.handle(command{s: p.Session})
				e.observe("selection")
			}
			if err := e.settle(); err != nil {
				return err
			}
			if e.quarantined(i) {
				continue
			}
			if p := e.players[i]; e.w.players[p.Session] == p {
				if e.roomsContained() {
					continue
				}
				return fmt.Errorf("%s stayed attached after its disconnect settled", e.names[i])
			}
			e.enter(i)
			e.observe("relogin")
			e.committed["relogin"]++
			continue
		}
		p := e.players[i]
		for {
			if _, queued := p.Session.DequeuePacketForTest(); !queued {
				break
			}
		}
		// Only an action that starts without a pending write can be credited.
		measured := e.idle()
		before, _, _ := e.st.counters()
		action := e.act(i, j)
		if measured && e.rng.Intn(2) == 0 {
			if err := e.check(); err != nil {
				return err
			}
			if after, _, _ := e.st.counters(); after > before {
				e.committed[action]++
			}
		} else if e.rng.Intn(3) == 0 {
			if err := e.deliver(1 + e.rng.Intn(4)); err != nil {
				return err
			}
		}
	}
	return e.check()
}

// activity rejects a run that passed because nothing happened.
// economyBaseActions gives the steps for each required change.
var economyBaseActions = map[string]int{"npc buy": 100, "npc sell": 100, "use": 100, "craft": 400, "delete": 1000}

// certainLoss is the write of one account that always loses its answer.
func (cfg economyConfig) certainLoss() int {
	if cfg.instances {
		return 15 // rooms leave fewer writes for each account
	}
	return 40
}

func (e *economySimulation) activity() error {
	writes, rejected, _ := e.st.counters()
	if (e.cfg.services || e.cfg.instances) && !e.cfg.unknownCommits {
		return e.enough()
	}
	if e.cfg.rewards && !e.cfg.unknownCommits {
		return e.rewardActivity()
	}
	if e.cfg.evolution && !e.cfg.unknownCommits {
		return e.evolutionActivity()
	}
	if e.roomsContained() {
		return nil // the other rooms and accounts wait for a restart
	}
	if writes < e.cfg.steps/8 || rejected == 0 {
		return fmt.Errorf("too little activity: writes=%d rejected=%d steps=%d", writes, rejected, e.cfg.steps)
	}
	if e.cfg.unknownCommits {
		if e.cfg.rewards && e.lost < max(1, e.cfg.steps/1000) {
			return fmt.Errorf("only %d chosen write(s) lost their answer and recovered in %d steps", e.lost, e.cfg.steps)
		}
		return nil // fenced accounts leave the session; economyTally checks all seeds together
	}
	for action, divisor := range map[string]int{"move": 100, "split": 400, "cargo gold": 400, "drop": 400, "pick up": 400,
		"trade": 100, "shop buy": 400, "relogin": 100} {
		if e.committed[action] < max(1, e.cfg.steps/divisor) {
			return fmt.Errorf("action %q committed %d time(s) in %d steps: %s", action, e.committed[action], e.cfg.steps, e.summary())
		}
	}
	if e.moved < max(1, e.cfg.steps/200) {
		return fmt.Errorf("the owner check explained only %d transfer(s) in %d steps", e.moved, e.cfg.steps)
	}
	return e.enough()
}

// enough checks the changes of one session. A random session can have far fewer
// changes than the usual one, so a quarter is sufficient here. economyTally
// requires the full number as the mean of all sessions.
func (e *economySimulation) enough() error {
	for action := range e.cfg.actions() {
		if e.settled[action] < e.cfg.required(action)/4 {
			return fmt.Errorf("action %q changed the economy %d time(s) in %d steps: %v", action, e.settled[action], e.cfg.steps, e.settled)
		}
	}
	return nil
}

func (e *economySimulation) summary() string {
	writes, rejected, unknown := e.st.counters()
	actions := make([]string, 0, len(e.committed))
	for action, count := range e.committed {
		actions = append(actions, fmt.Sprintf("%s=%d", action, count))
	}
	sort.Strings(actions)
	return fmt.Sprintf("writes=%d rejected=%d unknown=%d recovered=%v committed[%s] %s", writes, rejected, unknown, e.recovered, strings.Join(actions, " "), e.ledgerSummary())
}

func economyEnv(t *testing.T, name string, fallback int64) int64 {
	t.Helper()
	text := os.Getenv(name)
	if text == "" {
		return fallback
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil || value < 1 {
		t.Fatalf("%s must be a positive number: %q", name, text)
	}
	return value
}

func quietEconomyLog(t *testing.T) {
	previous := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(previous) })
}

func TestEconomySimulation(t *testing.T) {
	runEconomySeeds(t, economyConfig{}, 4)
}

// economyTally adds the changes of the sessions of one mode. A session with
// unknown commits can lose its accounts early, and a rare action can miss one
// session, but each action must still succeed in one session of each mode.
type economyTally struct {
	mu       sync.Mutex
	sessions int
	settled  map[string]int
	unknown  int // unknown commits; the chance leaves some sessions without one
	quizLost int // quiz claims that passed a recovery; one session can have none
}

func (c *economyTally) add(settled map[string]int, unknown, quizLost int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessions++
	c.unknown += unknown
	c.quizLost += quizLost
	for action, count := range settled {
		c.settled[action] += count
	}
}

func (c *economyTally) check(cfg economyConfig) error {
	if cfg.unknownCommits && c.unknown < c.sessions {
		return fmt.Errorf("only %d unknown commit(s) in %d session(s)", c.unknown, c.sessions)
	}
	if least := c.sessions * max(1, cfg.steps/2000); cfg.rewards && cfg.unknownCommits && c.quizLost < least {
		return fmt.Errorf("only %d quiz claim(s) passed a recovery in %d session(s) instead of %d", c.quizLost, c.sessions, least)
	}
	for action := range cfg.actions() {
		least := 1
		if !cfg.unknownCommits {
			least = max(1, cfg.required(action)*c.sessions)
		}
		if c.settled[action] < least {
			return fmt.Errorf("%d session(s) with unknown=%t completed %q %d time(s) instead of %d: %v",
				c.sessions, cfg.unknownCommits, action, c.settled[action], least, c.settled)
		}
	}
	return nil
}

func (cfg economyConfig) actions() map[string]int {
	switch {
	case cfg.services:
		return economyServiceActions
	case cfg.rewards:
		return economyRewardActions
	case cfg.instances:
		return economyInstanceActions
	case cfg.evolution:
		return economyEvolutionActions
	}
	return economyBaseActions
}

// required gives the usual changes of one session. The tables hold a number for
// each session, a number for 4000 steps or the steps for each change.
func (cfg economyConfig) required(action string) int {
	value := cfg.actions()[action]
	switch {
	case cfg.rewards && slices.Contains(economyRareRewards, action):
		return 0
	case cfg.evolution:
		return value
	case cfg.instances:
		return max(1, value*cfg.steps/4000)
	}
	return max(1, cfg.steps/value)
}

func runEconomySeeds(t *testing.T, cfg economyConfig, fallback int64) {
	t.Helper()
	quietEconomyLog(t)
	seeds, steps := economyEnv(t, "WYD_ECONOMY_SEEDS", fallback), economyEnv(t, "WYD_ECONOMY_STEPS", 4000)
	first := economyEnv(t, "WYD_ECONOMY_FIRST_SEED", 1)
	// Index 0 has the sessions without unknown commits and index 1 the others.
	tallies := [2]*economyTally{{settled: map[string]int{}}, {settled: map[string]int{}}}
	if seeds >= 3 {
		t.Cleanup(func() {
			cfg.steps = int(steps)
			for mode, tally := range tallies {
				cfg.unknownCommits = mode == 1
				if err := tally.check(cfg); err != nil && !t.Failed() {
					t.Error(err)
				}
			}
		})
	}
	for _, unknown := range []bool{false, true} {
		for seed := first; seed < first+seeds; seed++ {
			t.Run(fmt.Sprintf("unknown=%t/seed=%d", unknown, seed), func(t *testing.T) {
				t.Parallel()
				cfg := cfg
				cfg.seed, cfg.steps, cfg.unknownCommits = seed, int(steps), unknown
				e := newEconomySimulation(t, cfg)
				if err := e.run(); err != nil {
					t.Fatal(err)
				}
				if err := e.activity(); err != nil {
					t.Fatal(err)
				}
				_, _, lost := e.st.counters()
				if unknown {
					tallies[1].add(e.settled, lost, e.quizLost)
				} else {
					tallies[0].add(e.settled, lost, e.quizLost)
				}
				t.Log(e.summary(), e.settled, "quiz recoveries", e.quizLost)
			})
		}
	}
}

// economyToken finds the secret random values of the quiz and of the stone and
// soul offers. They change neither the order nor the result of the actions.
var economyToken = regexp.MustCompile(`((?:117f|527f|770e)[0-9a-f]{16})[0-9a-f]+`)

// A reported seed is useful only if it repeats the same run.
func TestEconomySimulationIsRepeatable(t *testing.T) {
	quietEconomyLog(t)
	for name, cfg := range map[string]economyConfig{"base": {}, "services": {services: true}, "rewards": {rewards: true},
		"evolution": {evolution: true}, "instances": {instances: true}} {
		for _, unknown := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/unknown=%t", name, unknown), func(t *testing.T) {
				t.Parallel()
				cfg := cfg
				cfg.seed, cfg.steps, cfg.unknownCommits = 1278, 1500, unknown
				var runs [2][]string
				for run := range runs {
					e := newEconomySimulation(t, cfg)
					e.trace = func(state string) { runs[run] = append(runs[run], economyToken.ReplaceAllString(state, "$1")) }
					if err := e.run(); err != nil {
						t.Fatal(err)
					}
					runs[run] = append(runs[run], e.summary())
				}
				if len(runs[0]) != len(runs[1]) {
					t.Fatalf("one seed made %d and %d steps", len(runs[0]), len(runs[1]))
				}
				for step := range runs[0] {
					if runs[0][step] != runs[1][step] {
						t.Fatalf("one seed produced two runs:\n%s\n%s\n%s",
							strings.Join(runs[0][max(0, step-3):step], "\n"), runs[0][step], runs[1][step])
					}
				}
			})
		}
	}
}

// A simulation that cannot see a defect proves nothing.
func TestEconomySimulationDetectsDefects(t *testing.T) {
	quietEconomyLog(t)
	empty := func(account *model.Account) int {
		return slices.IndexFunc(account.Cargo[:], func(item model.Item) bool { return item.Index == 0 })
	}
	copies := 0
	for _, scenario := range []struct {
		name, want string
		defect     func(stored, before []*model.Account) bool
	}{
		{"two items share a UID", "duplicated UID", func(stored, _ []*model.Account) bool {
			inv := &stored[0].Chars[0].Inv
			if inv[0].Index == 0 || inv[1].Index == 0 {
				return false
			}
			inv[1].UID = inv[0].UID
			return true
		}},
		{"copied item gets a new UID", `without a reason: gold \+0, items map\[|item \d+ increased`, func(stored, _ []*model.Account) bool {
			slot := empty(stored[0])
			if slot < 0 || stored[0].Chars[0].Inv[0].Index == 0 {
				return false
			}
			stored[0].Cargo[slot] = stored[0].Chars[0].Inv[0]
			copies++
			stored[0].Cargo[slot].UID = fmt.Sprintf("f%031x", copies)
			return true
		}},
		{"trade debits only one side", "gold changed", func(stored, before []*model.Account) bool {
			for i := range stored {
				if gold := before[i].Chars[0].Gold; len(stored) == 2 && gold > stored[i].Chars[0].Gold {
					stored[i].Chars[0].Gold = gold
					return true
				}
			}
			return false
		}},
		{"item disappears", `without a reason: gold \+0, items map\[|item \d+ decreased`, func(stored, _ []*model.Account) bool {
			for slot, item := range stored[0].Chars[0].Inv {
				if item.Index != 0 {
					stored[0].Chars[0].Inv[slot] = model.Item{}
					return true
				}
			}
			return false
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			e := newEconomySimulation(t, economyConfig{seed: 3, steps: 3000, defect: scenario.defect})
			err := e.run()
			if !e.st.corrupted {
				t.Fatal("the defect was never injected")
			}
			if err == nil || !regexp.MustCompile(scenario.want).MatchString(err.Error()) || !strings.Contains(err.Error(), "last actions:") {
				t.Fatalf("the simulation missed the defect or hid its cause: %v", err)
			}
		})
	}
}
