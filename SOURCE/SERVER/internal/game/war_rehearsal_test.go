package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

// A rehearsal plays one event with the real World code, a controlled clock and
// a store that keeps what a restart would load. One write can fail in each way
// that PostgreSQL allows. Each run must end with the same totals.
type warOutcome string

const (
	warCommit      warOutcome = "commit"
	warReject      warOutcome = "certified rejection"
	warUnknownKept warOutcome = "unknown commit that committed"
	warUnknownLost warOutcome = "unknown commit that did not commit"
)

var warOutcomes = []warOutcome{warCommit, warReject, warUnknownKept, warUnknownLost}

// warFault selects one write and its outcome. During runs in the World actor
// while the store still holds the write.
type warFault struct {
	match   func(before, after *warState) bool
	outcome warOutcome
	during  func()
	hits    int
}

// warState is the durable content: guilds with all channels, and accounts.
type warState struct {
	guilds   *model.GuildRegistry
	accounts map[string]*model.Account
}

func (s *warState) clone() *warState {
	next := &warState{accounts: make(map[string]*model.Account, len(s.accounts))}
	if s.guilds != nil {
		next.guilds = s.guilds.Clone()
	}
	for name, account := range s.accounts {
		next.accounts[name] = account
	}
	return next
}

type warStore struct {
	*criticalTestStore // unused entry points of store.Store
	rejection          error
	entered, resume    chan struct{}

	mu    sync.Mutex
	state *warState
	fault *warFault
	audit func(before, after *warState) error // examines each stored write
	wrong error
}

func (s *warStore) commit(guilds *model.GuildRegistry, accounts ...*model.Account) error {
	s.mu.Lock()
	next := s.state.clone()
	if guilds != nil {
		next.guilds = guilds.Clone()
	}
	for _, account := range accounts {
		next.accounts[accountSessionKey(account.Name)] = accountPersistenceSnapshot(account)
	}
	outcome, fault := warCommit, s.fault
	if fault != nil && fault.hits == 0 && fault.match(s.state, next) {
		fault.hits++
		outcome = fault.outcome
	} else {
		fault = nil
	}
	s.mu.Unlock()
	if fault != nil && fault.during != nil {
		s.entered <- struct{}{}
		<-s.resume
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if outcome == warReject {
		return s.rejection
	}
	if outcome != warUnknownLost {
		if s.audit != nil && s.wrong == nil {
			s.wrong = s.audit(s.state, next)
		}
		s.state = next
	}
	if outcome != warCommit {
		return &store.UnresolvedCommitError{XID: "7", Cause: errors.New("war rehearsal: acknowledgement lost")}
	}
	return nil
}

func (s *warStore) stored() *warState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.clone()
}

func (s *warStore) SaveAccount(a *model.Account) error             { return s.commit(nil, a) }
func (s *warStore) SaveAccounts(a ...*model.Account) error         { return s.commit(nil, a...) }
func (s *warStore) SaveCriticalAccounts(a ...*model.Account) error { return s.commit(nil, a...) }
func (s *warStore) SaveCriticalInstanceState(_ *model.InstanceStateSnapshot, a ...*model.Account) error {
	return s.commit(nil, a...)
}
func (s *warStore) SaveCriticalGameState(g *model.GuildRegistry, _ *model.InstanceStateSnapshot,
	_ string, _ *model.CharState, a ...*model.Account) error {
	return s.commit(g, a...)
}
func (s *warStore) SavePlayerState(g *model.GuildRegistry, a *model.Account, _ string, _ *model.CharState) error {
	return s.commit(g, a)
}
func (s *warStore) SavePlayerStateBatch(g *model.GuildRegistry, _ string, _ *model.CharState, a ...*model.Account) error {
	return s.commit(g, a...)
}

// warRehearsal owns the current process. A restart replaces the World.
type warRehearsal struct {
	recoveries int // restarts that ended a contained write
	t          *testing.T
	w          *World
	st         *warStore
	clock      *fakeClock
	build      func() *World
	names      []string // account names in player order
	step       func(now time.Time)
	pg         *warPostgres // nil: the memory store
	closed     map[*net.Session]bool
}

func (h *warRehearsal) stored() *warState {
	if h.pg != nil {
		return h.pg.stored(h)
	}
	return h.st.stored()
}

func newWarRehearsal(t *testing.T, w *World, clock *fakeClock, build func() *World, players ...*Player) *warRehearsal {
	t.Helper()
	h := &warRehearsal{t: t, clock: clock, build: build, closed: map[*net.Session]bool{}, st: &warStore{criticalTestStore: &criticalTestStore{},
		rejection: criticalCertifiedRejection(t), entered: make(chan struct{}), resume: make(chan struct{}),
		state: &warState{accounts: map[string]*model.Account{}}}}
	h.step = func(now time.Time) { h.w.tickGuildWars(now) }
	if w.guilds != nil {
		h.st.state.guilds = w.guilds.Clone()
	}
	for _, p := range players {
		h.names = append(h.names, p.Account.Name)
		h.st.state.accounts[accountSessionKey(p.Account.Name)] = accountPersistenceSnapshot(p.Account)
	}
	h.adopt(w)
	settleWrites(w)
	claimCriticalTestPlayers(t, w, players...)
	settleWrites(w)
	return h
}

func (h *warRehearsal) adopt(w *World) {
	var backend store.Store = h.st
	if h.pg != nil {
		backend = h.pg.open(h.t, w)
		settleWrites(w)
	}
	w.store, w.clock = backend, h.clock
	w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(h.t, backend, 1, 256))
	h.w = w
}

// newScheduledRehearsal gives two rival guild leaders with gold, one item and
// guild fame. The date is local to Sao Paulo.
func newScheduledRehearsal(t *testing.T, date string, setup func(*World)) *warRehearsal {
	t.Helper()
	w, _, a, b, clock := scheduledWarWorld(t, date)
	for i, p := range []*Player{a, b} {
		p.Char.UID = fmt.Sprintf("%032x", p.ID)
		claimPlayers(w)
		p.Char.Gold, p.Account.CargoGold = uint32(1000*(i+1)), 500
		p.Char.Inv[0] = model.Item{Index: 400, UID: fmt.Sprintf("%032x", 0x400+i)}
		w.indexPlayerCharacter(p)
		settleWrites(w)
	}
	w.guilds.FindByID(1).Fame, w.guilds.FindByID(2).Fame = 2000, 2000
	w.guilds.FindByID(1).Citizenship, w.guilds.FindByID(2).Citizenship = 1, 1
	// Fame belongs to the current week. The first tick does not reset it.
	w.guilds.FameResetDay = clock.Now().AddDate(0, 0, -int(clock.Now().Weekday())).Format("2006-01-02")
	w.guilds.Wars.FameResetDay = w.guilds.FameResetDay
	w.guilds.Wars.Cities.Territories[0].Treasury = 700
	w.guilds.BindStoredWars(w.channel)
	content := func(w *World) {
		if setup != nil {
			setup(w)
			settleWrites(w)
		}
	}
	content(w)
	settleWrites(w)
	return settled(w, newWarRehearsal(t, w, clock, func() *World {
		fresh, _, x, y, _ := scheduledWarWorld(t, date)
		content(fresh)
		settleWrites(fresh)
		for _, p := range []*Player{x, y} {
			fresh.unregisterPlayerSpatial(p)
			settleWrites(fresh)
			delete(fresh.players, p.Session)
			delete(fresh.playersByID, p.ID)
			delete(fresh.playersByCharacterUID, p.Char.UID)
			delete(fresh.accountSessions, accountSessionKey(p.Account.Name))
		}
		return fresh
	}, a, b))
}

func (h *warRehearsal) player(i int) *Player {
	for _, p := range h.w.players {
		if p != nil && p.Account != nil && !p.Session.IsClosed() && accountSessionKey(p.Account.Name) == accountSessionKey(h.names[i]) {
			return p
		}
	}
	return nil
}

// login reads the stored account. Position is transient test setup.
func (h *warRehearsal) login(i int, x, y uint16) *Player {
	h.t.Helper()
	if p := h.player(i); p != nil {
		h.place(p, x, y)
		return p
	}
	account := accountPersistenceSnapshot(h.stored().accounts[accountSessionKey(h.names[i])])
	p, _ := networkedTestPlayer(uint16(i+1), account.Chars[0].Name, x, y)
	p.Account, p.Char = account, &account.Chars[0]
	h.w.players[p.Session], h.w.playersByID[p.ID] = p, p
	claimCriticalTestPlayers(h.t, h.w, p)
	h.place(p, x, y)
	h.w.reconcileColosseumPendingCreditsOnAdmission(p.Session, p, &loginResult{}, func() {})
	h.settle()
	return p
}

func (h *warRehearsal) place(p *Player, x, y uint16) {
	p.X, p.Y, p.Char.X, p.Char.Y = x, y, x, y
	setPlayerCurHP(p.Char, playerMaxHP(p.Char))
	h.w.updatePlayerSpatial(p)
}

func (h *warRehearsal) disconnect(i int) {
	if p := h.player(i); p != nil && !h.closed[p.Session] {
		h.closed[p.Session] = true
		p.Session.Close()
		h.w.handle(command{s: p.Session})
	}
}

// settle delivers every completion that can arrive.
func (h *warRehearsal) settle() {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	q := h.w.criticalWrites.queue
	for len(q.pending)-q.quarantined > 0 {
		if time.Now().After(deadline) {
			h.t.Fatalf("critical writes did not settle: %d pending, %d quarantined", len(q.pending), q.quarantined)
		}
		select {
		case <-h.st.entered:
			h.st.mu.Lock()
			fault := h.st.fault
			h.st.mu.Unlock()
			fault.during()
			h.st.resume <- struct{}{}
		default:
		}
		h.w.processCriticalCompletions(criticalCompletionBatchLimit)
		if len(q.pending)-q.quarantined > 0 {
			time.Sleep(50 * time.Microsecond)
		}
	}
	// The sockets read every packet. A closed socket reports its end once.
	for session, p := range h.w.players {
		drainPlayerPackets(p)
		if session.IsClosed() && !h.closed[session] {
			h.closed[session] = true
			h.w.handle(command{s: session})
		}
	}
	if h.w.shutdownErr != nil {
		h.t.Fatalf("the World entered maintenance: %v", h.w.shutdownErr)
	}
}

// restart loads the stored state into a new World. No player is online.
func (h *warRehearsal) restart() {
	h.t.Helper()
	h.settle()
	if h.contained() {
		h.recoveries++
	}
	fresh := h.build()
	stored := h.stored()
	if stored.guilds != nil {
		data, err := json.Marshal(stored.guilds)
		if err != nil {
			h.t.Fatal(err)
		}
		fresh.guilds = &model.GuildRegistry{}
		if err := json.Unmarshal(data, fresh.guilds); err != nil {
			h.t.Fatal(err)
		}
		fresh.channel = h.w.channel
		fresh.guilds.BindStoredWars(fresh.channel)
		if err := fresh.guilds.Validate(); err != nil {
			h.t.Fatalf("the stored guild registry is invalid: %v", err)
		}
	}
	h.adopt(fresh)
	settleWrites(fresh)
}

// contained reports a write that only a restart can resolve.
func (h *warRehearsal) contained() bool { return h.w.criticalWrites.queue.quarantined != 0 }

// tick runs one second of the event and delivers its writes.
func (h *warRehearsal) tick() {
	h.t.Helper()
	h.clock.Advance(time.Second)
	h.step(h.clock.Now())
	h.w.resumeCriticalDisconnects(criticalCompletionBatchLimit)
	h.settle()
}

// until runs the event to a local clock time of the same day.
func (h *warRehearsal) until(hhmmss string) {
	h.t.Helper()
	for h.clock.Now().Format("15:04:05") < hhmmss {
		h.tick()
	}
}

// jump moves the clock over a quiet period and runs the first tick after it.
func (h *warRehearsal) jump(date string) {
	h.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04:05", date, h.clock.Now().Location())
	if err != nil || at.Before(h.clock.Now()) {
		h.t.Fatalf("cannot jump to %s: %v", date, err)
	}
	h.clock.Advance(at.Sub(h.clock.Now()) - time.Second)
	h.tick()
}

// inject arms one fault. It must happen before the rehearsal ends.
func (h *warRehearsal) inject(outcome warOutcome, during func(), match func(before, after *warState) bool) {
	h.st.mu.Lock()
	defer h.st.mu.Unlock()
	h.st.fault = &warFault{match: match, outcome: outcome, during: during}
}

func (h *warRehearsal) requireFault() {
	h.t.Helper()
	h.st.mu.Lock()
	defer h.st.mu.Unlock()
	if h.st.fault == nil || h.st.fault.hits != 1 {
		h.t.Fatal("the selected write did not occur")
	}
}

// warLedger counts everything of value. A medal is one unit as a claim and as
// an item, so delivery does not change the ledger.
type warLedger map[string]int64

func (h *warRehearsal) ledger() warLedger {
	h.t.Helper()
	return warLedgerOf(h.t, h.stored())
}

func warLedgerOf(t *testing.T, state *warState) warLedger {
	t.Helper()
	l := warLedger{}
	medal := func(index uint16) bool {
		return index == model.WarMedalGreen || index == model.WarMedalGold || index == model.WarMedalRed
	}
	short := func(account string) string {
		return strings.TrimSuffix(accountSessionKey(account), "leaderaccount")
	}
	uids := map[string]string{}
	for _, account := range state.accounts {
		l["gold"] += int64(account.CargoGold)
		for i := range account.Chars {
			ch := &account.Chars[i]
			l["gold"] += int64(ch.Gold)
			if ch.ColosseumElixirCredit {
				l["credit"]++
			}
			if ch.ColosseumPendingCredit != "" {
				l["pending credit"]++
			}
		}
		economyHoldings(account, func(where string, item *model.Item) {
			if item.Index == 0 {
				return
			}
			if medal(item.Index) {
				l["medal/"+short(account.Name)]++
			} else {
				l[fmt.Sprintf("item/%d", item.Index)] += int64(itemStackAmount(*item))
			}
			if item.UID != "" {
				if other, twice := uids[item.UID]; twice {
					t.Fatalf("item %d has one UID in two places: %s and %s", item.Index, other, account.Name)
				}
				uids[item.UID] = account.Name
			}
		})
	}
	if state.guilds == nil {
		return l
	}
	for _, guild := range state.guilds.Guilds {
		l[fmt.Sprintf("fame/%d", guild.ID)] = int64(guild.Fame)
	}
	wars := state.guilds.Clone().ChannelWars
	if len(wars) == 0 {
		wars = map[byte]model.GuildWarState{1: state.guilds.Wars}
	}
	for channel, war := range wars {
		for _, claim := range war.Medals {
			l["medal/"+short(claim.Account)]++
		}
		for city, territory := range war.Cities.Territories {
			l["treasury"] += int64(territory.Treasury)
			l[fmt.Sprintf("owner/%d/%s", channel, cityWarZones[city].name)] = int64(territory.Owner)
		}
		l[fmt.Sprintf("owner/%d/Noatum", channel)] = int64(war.Castle.Owner)
		for _, entry := range war.Cities.Entries {
			l[fmt.Sprintf("bid/%d", entry.Guild)] += int64(entry.Bid)
		}
	}
	return l
}

// requireChange compares the stored totals. The list contains every
// legitimate change of the scenario; any other difference is an error.
func (h *warRehearsal) requireChange(before warLedger, want string) {
	h.t.Helper()
	after := h.ledger()
	keys := map[string]bool{}
	for key := range before {
		keys[key] = true
	}
	for key := range after {
		keys[key] = true
	}
	var changes []string
	for key := range keys {
		if delta := after[key] - before[key]; delta != 0 {
			changes = append(changes, fmt.Sprintf("%s%+d", key, delta))
		}
	}
	sort.Strings(changes)
	if got := strings.Join(changes, " "); got != want {
		h.t.Fatalf("totals changed by %q, want %q", got, want)
	}
	if h.contained() {
		return // the live World still waits for its restart
	}
	live := &warState{guilds: h.w.guilds, accounts: h.stored().accounts}
	for i := range h.names {
		if p := h.player(i); p != nil {
			live.accounts[accountSessionKey(h.names[i])] = accountPersistenceSnapshot(p.Account)
		}
	}
	for key, value := range warLedgerOf(h.t, live) {
		if after[key] != value {
			h.t.Fatalf("live %s is %d and stored is %d", key, value, after[key])
		}
	}
}

// warFaultCases runs one scenario for each outcome, with and without a
// disconnect of the acting player during the write.
func warFaultCases(t *testing.T, steps []string, run func(t *testing.T, step string, outcome warOutcome, disconnect bool)) {
	for _, step := range steps {
		for _, outcome := range warOutcomes {
			for _, disconnect := range []bool{false, true} {
				name := fmt.Sprintf("%s/%s", step, outcome)
				if disconnect {
					name += "/disconnect"
				}
				t.Run(name, func(t *testing.T) { run(t, step, outcome, disconnect) })
			}
		}
	}
}
