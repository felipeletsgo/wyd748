package game

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type runeTrackClaimBackend interface {
	store.Store
	CreateAccount(*model.Account) error
	SaveCriticalAccounts(...*model.Account) error
	LoadInstanceState() (*model.InstanceStateSnapshot, error)
	SaveInstanceState(*model.InstanceStateSnapshot) error
	SaveCriticalInstanceState(*model.InstanceStateSnapshot, ...*model.Account) error
	SaveCriticalInstanceRows(*model.InstanceStateSnapshot, []store.InstanceParticipant, ...*model.Account) error
	SaveCriticalGameState(*model.GuildRegistry, *model.InstanceStateSnapshot, string, *model.CharState, ...*model.Account) error
	SaveCriticalGameStateRows(*model.GuildRegistry, []store.GuildParticipant, *model.InstanceStateSnapshot,
		[]store.InstanceParticipant, string, *model.CharState, ...*model.Account) error
}

// runeTrackMemoryBackend keeps only what a new process can read again.
type runeTrackMemoryBackend struct {
	accounts map[string][]byte
	globals  map[byte][]byte
}

func (s *runeTrackMemoryBackend) LoadAccount(name string) (*model.Account, error) {
	payload := s.accounts[accountSessionKey(name)]
	if payload == nil {
		return nil, nil
	}
	var account model.Account
	return &account, json.Unmarshal(payload, &account)
}

func (s *runeTrackMemoryBackend) SaveAccount(account *model.Account) error {
	payload, err := json.Marshal(account)
	s.accounts[accountSessionKey(account.Name)] = payload
	return err
}

func (s *runeTrackMemoryBackend) CreateAccount(account *model.Account) error {
	return s.SaveAccount(account)
}
func (*runeTrackMemoryBackend) CharacterNameExists(string) (bool, error) { return false, nil }

func (s *runeTrackMemoryBackend) SaveCriticalAccounts(accounts ...*model.Account) error {
	for _, account := range accounts {
		if err := s.SaveAccount(account); err != nil {
			return err
		}
	}
	return nil
}

func (s *runeTrackMemoryBackend) LoadInstanceState() (*model.InstanceStateSnapshot, error) {
	root := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	for channel, payload := range s.globals {
		target := root
		if channel != 1 {
			target = &model.InstanceStateSnapshot{}
			root.Channels = map[byte]*model.InstanceStateSnapshot{channel: target}
		}
		if err := json.Unmarshal(payload, target); err != nil {
			return nil, err
		}
	}
	return root, nil
}

func (s *runeTrackMemoryBackend) SaveInstanceState(state *model.InstanceStateSnapshot) error {
	return s.SaveCriticalInstanceRows(state, nil)
}

func (s *runeTrackMemoryBackend) SaveCriticalInstanceState(state *model.InstanceStateSnapshot, accounts ...*model.Account) error {
	return s.SaveCriticalInstanceRows(state, nil, accounts...)
}

func (s *runeTrackMemoryBackend) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if keys == nil {
		keys = []store.InstanceParticipant{{Channel: 1}}
	}
	for _, key := range keys {
		row := state
		if key.Channel != 1 {
			row = state.Channels[key.Channel]
		}
		if key.RuntimeID != "" || row == nil {
			continue
		}
		payload, err := json.Marshal(model.InstanceStateSnapshot{Version: row.Version, HellGateRewards: row.HellGateRewards,
			NightmarePartyRuns: row.NightmarePartyRuns, GambleJackpot: row.GambleJackpot, GamblePool: row.GamblePool})
		if err != nil {
			return err
		}
		s.globals[key.Channel] = payload
	}
	return s.SaveCriticalAccounts(accounts...)
}

func (s *runeTrackMemoryBackend) SaveCriticalGameState(_ *model.GuildRegistry, state *model.InstanceStateSnapshot,
	_ string, _ *model.CharState, accounts ...*model.Account) error {
	return s.SaveCriticalInstanceRows(state, nil, accounts...)
}

func (s *runeTrackMemoryBackend) SaveCriticalGameStateRows(_ *model.GuildRegistry, _ []store.GuildParticipant,
	state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, _ string, _ *model.CharState, accounts ...*model.Account) error {
	return s.SaveCriticalInstanceRows(state, keys, accounts...)
}

var errRuneTrackLostReceipt = errors.New("commit acknowledgement lost")

// runeTrackClaimStore selects the result of the next save.
type runeTrackClaimStore struct {
	runeTrackClaimBackend
	outcome  string
	rejected error
}

func (s *runeTrackClaimStore) save(write func() error) error {
	outcome := s.outcome
	s.outcome = ""
	switch outcome {
	case "rejected":
		return s.rejected
	case "aborted":
		return errRuneTrackLostReceipt
	}
	if err := write(); err != nil || outcome == "" {
		return err
	}
	return errRuneTrackLostReceipt
}

func (s *runeTrackClaimStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	return s.save(func() error { return s.runeTrackClaimBackend.SaveCriticalAccounts(accounts...) })
}

func (s *runeTrackClaimStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	return s.save(func() error { return s.runeTrackClaimBackend.SaveCriticalInstanceRows(state, keys, accounts...) })
}

func (s *runeTrackClaimStore) SaveCriticalGameStateRows(guilds *model.GuildRegistry, guildKeys []store.GuildParticipant,
	state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, uid string, character *model.CharState, accounts ...*model.Account) error {
	return s.save(func() error {
		return s.runeTrackClaimBackend.SaveCriticalGameStateRows(guilds, guildKeys, state, keys, uid, character, accounts...)
	})
}

type runeTrackClaimFixture struct {
	*testing.T
	w              *World
	q              *criticalPersistence
	store          *runeTrackClaimStore
	clock          *fakeClock
	leader, member *Player
	inst           *ItemInstance
	channel        byte
}

const runeTrackClaimGold = 3_000_000

func eachRuneTrackBackend(t *testing.T, run func(*testing.T, runeTrackClaimBackend)) {
	t.Run("memory", func(t *testing.T) {
		run(t, &runeTrackMemoryBackend{accounts: map[string][]byte{}, globals: map[byte][]byte{}})
	})
	t.Run("postgres", func(t *testing.T) {
		if os.Getenv("WYD_TEST_POSTGRES_URL") == "" {
			t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
		}
		run(t, newIsolatedAccountStore(t))
	})
}

// newRuneTrackClaimFixture stops at the deadline of a room that its party won.
func newRuneTrackClaimFixture(t *testing.T, backend runeTrackClaimBackend, channel byte) *runeTrackClaimFixture {
	t.Helper()
	f := &runeTrackClaimFixture{T: t, channel: channel,
		store: &runeTrackClaimStore{runeTrackClaimBackend: backend, rejected: criticalCertifiedRejection(t)}}
	f.w, f.leader, f.member, _, f.clock = runeTrackTestWorld(t)
	for _, p := range []*Player{f.leader, f.member} {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		f.w.unindexPlayerCharacter(p)
		p.Char.UID = uid
		f.w.indexPlayerCharacter(p)
	}
	f.inst = enterRuneTrack(t, f.w, f.leader, f.clock, 0)
	f.clock.Advance(31 * time.Second)
	f.w.tickItemInstances(f.clock.Now())
	f.inst.RuneTrack.Parties[0].PendingReward = true
	f.inst.RuneTrack.Parties[0].Gold = runeTrackClaimGold
	for _, p := range []*Player{f.leader, f.member} {
		if err := backend.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	f.open()
	f.clock.Advance(f.inst.RuneTrack.Start.Add(runeTrackDuration).Sub(f.clock.Now()))
	return f
}

func (f *runeTrackClaimFixture) open() {
	f.Helper()
	claimCriticalTestPlayers(f.T, f.w, f.leader, f.member)
	f.q = newCriticalTestQueue(f.T, f.store, 1, 4)
	f.w.channel, f.w.store, f.w.criticalWrites = f.channel, f.store, newCriticalPersistenceOwner(f.q)
	f.w.criticalWrites.activeWorld, f.w.criticalAccountContainment = f.w, true
}

func (f *runeTrackClaimFixture) apply() {
	f.Helper()
	f.w.applyCriticalCompletion(awaitCriticalResult(f.T, f.q))
}

func (f *runeTrackClaimFixture) deliver() {
	f.clock.Advance(time.Second)
	f.w.deliverRuneTrackRewards(f.clock.Now())
}

// deliverAll repeats the tick more often than the claims need.
func (f *runeTrackClaimFixture) deliverAll() {
	f.Helper()
	for range 6 {
		f.deliver()
		for len(f.q.pending) > 0 {
			f.apply()
		}
	}
	if len(f.w.runeTrackRewards) != 0 {
		f.Fatalf("claims without a delivery: %v", f.w.runeTrackRewards)
	}
}

// saveClaims chooses the awards and saves them. The room must still be open.
func (f *runeTrackClaimFixture) saveClaims() {
	f.Helper()
	f.w.tickItemInstances(f.clock.Now())
	if f.inst.RuneTrack.Settled || f.w.playerRuntimeInstanceID(f.leader.ID) != f.inst.RuntimeID {
		f.Fatal("room closed before its awards were durable")
	}
	f.apply()
}

// settle closes the room after its awards are durable.
func (f *runeTrackClaimFixture) settle() {
	f.Helper()
	f.saveClaims()
	f.w.tickItemInstances(f.clock.Now())
	f.apply()
	if f.w.itemInstances[f.inst.RuntimeID] != nil || f.w.shuttingDown {
		f.Fatal("room did not close after its awards were durable")
	}
}

// restart replaces the process. Only the saved state remains.
func (f *runeTrackClaimFixture) restart() {
	f.Helper()
	leader, member := f.leader, f.member
	now := f.clock.Now()
	f.w, f.leader, f.member, _, f.clock = runeTrackTestWorld(f.T)
	f.clock.Advance(now.Sub(f.clock.Now()))
	for p, name := range map[*Player]string{f.leader: leader.Account.Name, f.member: member.Account.Name} {
		account, err := f.store.LoadAccount(name)
		if err != nil || account == nil {
			f.Fatalf("load %s: %v", name, err)
		}
		f.w.unindexPlayerCharacter(p)
		p.Account, p.Char = account, &account.Chars[0]
		f.w.indexPlayerCharacter(p)
	}
	f.open()
	if err := f.w.restoreInstanceState(); err != nil {
		f.Fatal(err)
	}
}

// runeTrackAwards counts the awards of one character in its saved account.
func (f *runeTrackClaimFixture) runeTrackAwards(p *Player) (runes, tickets int, gold uint32) {
	f.Helper()
	account, err := f.store.LoadAccount(p.Account.Name)
	if err != nil || account == nil {
		f.Fatalf("load %s: %v", p.Account.Name, err)
	}
	for _, item := range account.Chars[0].Inv {
		if slices.Contains(f.w.uxmal.Uxmal.Runes[0], item.Index) {
			runes++
		} else if item.Index == f.w.uxmal.Uxmal.TicketItem && itemSanc(item) == f.w.uxmal.Uxmal.TicketNextSanc[0] {
			tickets++
		}
	}
	return runes, tickets, account.Chars[0].Gold
}

func (f *runeTrackClaimFixture) wantAwards(p *Player, count int) {
	f.Helper()
	wantTickets, wantGold := 0, uint32(0)
	if p == f.leader {
		wantTickets, wantGold = count, uint32(count)*runeTrackClaimGold
	}
	if runes, tickets, gold := f.runeTrackAwards(p); runes != count || tickets != wantTickets || gold != wantGold {
		f.Fatalf("%s has runes=%d tickets=%d gold=%d, want %d/%d/%d", p.Char.Name, runes, tickets, gold, count, wantTickets, wantGold)
	}
}

func TestRuneTrackClaimSurvivesRestartBeforeDelivery(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.settle()
		chosen := map[string]model.Item{}
		for uid, rewards := range f.w.runeTrackRewards {
			chosen[uid] = rewards[0].items[0]
		}
		// The member logs out. A pending write makes the leader busy.
		f.w.unindexPlayerCharacter(f.member)
		if _, err := f.w.submitCriticalWritePhased(criticalWrite{accounts: []*model.Account{accountStateSnapshot(f.leader.Account)}},
			[]*Player{f.leader}, false, func(result criticalPersistenceResult) error { return result.err }, nil); err != nil {
			t.Fatal(err)
		}
		f.deliver()
		if len(f.q.pending) != 1 || len(f.w.runeTrackRewards) != 2 {
			t.Fatal("an unavailable character did not keep its award")
		}
		awaitCriticalResult(t, f.q)

		f.restart()
		f.wantAwards(f.leader, 0)
		f.wantAwards(f.member, 0)
		for uid, item := range chosen {
			if rewards := f.w.runeTrackRewards[uid]; len(rewards) != 1 || rewards[0].items[0] != item {
				t.Fatalf("restart changed the chosen award of %s: %v, want %v", uid, rewards, item)
			}
		}
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)

		f.restart()
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackClaimRestartBetweenCommitAndPublication(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.settle()
		f.w.unindexPlayerCharacter(f.member)
		f.deliver()
		if result := awaitCriticalResult(t, f.q); result.err != nil {
			t.Fatal(result.err)
		}
		f.restart()
		f.wantAwards(f.leader, 1)
		if len(f.w.runeTrackRewards) != 1 || len(f.w.runeTrackRewards[f.member.Char.UID]) != 1 {
			t.Fatalf("the paid claim is still durable: %v", f.w.runeTrackRewards)
		}
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackClaimRejectedWritesRetry(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.store.outcome = "rejected"
		f.saveClaims()
		leaderClaim := f.w.runeTrackRewards[f.leader.Char.UID]
		f.clock.Advance(time.Second)
		f.settle()
		if got := f.w.runeTrackRewards[f.leader.Char.UID]; len(got) != 1 || !slices.Equal(got, leaderClaim) {
			t.Fatalf("a rejected settlement chose another award: %v, want %v", got, leaderClaim)
		}
		f.w.unindexPlayerCharacter(f.member)
		f.store.outcome = "rejected"
		f.deliver()
		f.apply()
		if f.w.shuttingDown || len(f.w.runeTrackRewards) != 2 {
			t.Fatal("a rejected delivery lost its claim")
		}
		f.wantAwards(f.leader, 0)
		f.w.indexPlayerCharacter(f.member)
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackClaimUnknownCommit(t *testing.T) {
	for _, outcome := range []string{"committed", "aborted"} {
		t.Run(outcome, func(t *testing.T) {
			eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
				f := newRuneTrackClaimFixture(t, backend, 1)
				f.settle()
				f.w.unindexPlayerCharacter(f.member)
				f.store.outcome = outcome
				f.deliver()
				f.apply()
				if f.w.shuttingDown || len(f.w.criticalQuarantine) != 1 || !f.w.criticalInstanceRuntimeReserved("") ||
					len(f.w.runeTrackRewards) != 2 || f.leader.Char.Gold != 0 {
					t.Fatal("an unknown commit was not contained without a payment in memory")
				}
				f.w.indexPlayerCharacter(f.member)
				f.deliver()
				if len(f.q.pending) != 1 {
					t.Fatal("a claim was written over an unknown commit")
				}
				f.restart()
				f.deliverAll()
				f.wantAwards(f.leader, 1)
				f.wantAwards(f.member, 1)
			})
		})
	}
}

func TestRuneTrackSettlementUnknownCommitKeepsRoomOpen(t *testing.T) {
	for outcome, awards := range map[string]int{"committed": 1, "aborted": 0} {
		t.Run(outcome, func(t *testing.T) {
			eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
				f := newRuneTrackClaimFixture(t, backend, 1)
				f.store.outcome = outcome
				f.saveClaims()
				f.clock.Advance(time.Second)
				f.w.tickItemInstances(f.clock.Now())
				f.deliver()
				if f.inst.RuneTrack.Settled || len(f.q.pending) != 1 {
					t.Fatal("the room continued after an unknown commit")
				}
				f.restart()
				f.deliverAll()
				f.wantAwards(f.leader, awards)
				f.wantAwards(f.member, awards)
			})
		})
	}
}

func TestRuneTrackTwoClaimsForOneCharacter(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.w.retainRuneTrackRewards(f.inst, &f.inst.RuneTrack.Parties[0])
		f.inst.RuneTrack.Parties[0].PendingReward = true
		f.settle()
		f.w.unindexPlayerCharacter(f.member)
		f.deliver()
		if result := awaitCriticalResult(t, f.q); result.err != nil {
			t.Fatal(result.err)
		}
		f.restart()
		f.wantAwards(f.leader, 1)
		if len(f.w.runeTrackRewards[f.leader.Char.UID]) != 1 || len(f.w.runeTrackRewards[f.member.Char.UID]) != 2 {
			t.Fatalf("one delivery changed more than one claim: %v", f.w.runeTrackRewards)
		}
		f.deliverAll()
		f.wantAwards(f.leader, 2)
		f.wantAwards(f.member, 2)
	})
}

func TestRuneTrackClaimRetiresWithCharacterDeletion(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.settle()
		uid, kept := f.leader.Char.UID, f.member.Char.UID
		f.w.unindexPlayerCharacter(f.leader)
		f.leader.InWorld = false
		remove := func() {
			t.Helper()
			f.leader.deleteRequest = &characterDeleteRequest{account: f.leader.Account, slot: 0,
				name: f.leader.Account.Chars[0].Name, uid: uid, hash: f.leader.Account.PasswordHash}
			f.w.onCharacterDeleteVerified(f.leader.Session, f.leader, f.leader.deleteRequest, true, false)
			f.apply()
		}
		f.store.outcome = "rejected"
		remove()
		if f.leader.Account.Chars[0].UID != uid || len(f.w.runeTrackRewards[uid]) != 1 {
			t.Fatal("a rejected deletion separated the character and its claim")
		}
		remove()
		if f.leader.Account.Chars[0].UID != "" || len(f.w.runeTrackRewards[uid]) != 0 || len(f.w.runeTrackRewards[kept]) != 1 {
			t.Fatalf("deletion did not retire exactly its own claim: %v", f.w.runeTrackRewards)
		}
		f.restart()
		if len(f.w.runeTrackRewards) != 1 || len(f.w.runeTrackRewards[kept]) != 1 {
			t.Fatalf("restart restored a retired claim: %v", f.w.runeTrackRewards)
		}
		f.deliverAll()
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackClaimWithFullBagDropsOnce(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.settle()
		f.restart()
		f.w.unindexPlayerCharacter(f.member)
		for slot := range model.PlayerCarrySlots {
			item, err := materializeItem(model.Item{Index: 100})
			if err != nil {
				t.Fatal(err)
			}
			f.leader.Char.Inv[slot] = item
		}
		f.deliver()
		f.apply()
		if len(f.w.groundItems) != 2 || f.leader.Char.Gold != runeTrackClaimGold {
			t.Fatalf("full bag: ground=%d gold=%d", len(f.w.groundItems), f.leader.Char.Gold)
		}
		for _, drop := range f.w.groundItems {
			if drop.criticalDrop != 0 || drop.OwnerUID != f.leader.Char.UID || drop.InstanceID != "" || drop.ProtectedUntil.IsZero() {
				t.Fatalf("overflow object lost its owner or publication: %+v", drop)
			}
		}
		f.deliver()
		f.restart()
		f.w.unindexPlayerCharacter(f.member)
		f.deliver()
		if len(f.q.pending) != 0 || len(f.w.groundItems) != 0 || f.leader.Char.Gold != runeTrackClaimGold {
			t.Fatal("a delivered overflow award was paid again after a restart")
		}
	})
}

// Other channel state shares the row of the claims. A write of that state that
// starts before the room deadline must neither fail nor remove a claim.
func TestRuneTrackClaimsKeepOtherChannelRewards(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.w.hellGateRewards = []model.HellGateRewardClaim{
			{CharacterUID: f.leader.Char.UID, EXP: 100}, {CharacterUID: f.leader.Char.UID, EXP: 200}}
		if err := f.w.deliverDeferredHellGateExperience(f.clock.Now()); err != nil {
			t.Fatal(err)
		}
		f.w.tickItemInstances(f.clock.Now())
		if f.inst.RuneTrack.Settled {
			t.Fatal("room closed before its awards were durable")
		}
		f.apply()
		f.settle()
		if err := f.w.deliverDeferredHellGateExperience(f.clock.Now()); err != nil {
			t.Fatal(err)
		}
		f.apply()
		f.restart()
		if f.leader.Char.Exp != 300 || len(f.w.hellGateRewards) != 0 {
			t.Fatalf("Hell Gate reward: exp=%d claims=%v", f.leader.Char.Exp, f.w.hellGateRewards)
		}
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackPlannedShutdownSavesChosenAwards(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 1)
		f.w.hellGateRewards = []model.HellGateRewardClaim{{CharacterUID: f.leader.Char.UID, EXP: 100}}
		if err := f.w.deliverDeferredHellGateExperience(f.clock.Now()); err != nil {
			t.Fatal(err)
		}
		f.w.tickItemInstances(f.clock.Now()) // the claims wait for the pending row
		f.w.runShutdown(nil)
		for len(f.q.pending) > 0 {
			f.apply()
		}
		if !f.w.shutdownFinished || f.w.shutdownErr != nil {
			t.Fatalf("shutdown did not finish: %v", f.w.shutdownErr)
		}
		f.restart()
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

// A claim stays on the channel of its room, as a Hell Gate claim does.
func TestRuneTrackClaimWaitsOnItsOwnChannel(t *testing.T) {
	eachRuneTrackBackend(t, func(t *testing.T, backend runeTrackClaimBackend) {
		f := newRuneTrackClaimFixture(t, backend, 2)
		f.settle()
		f.channel = 1
		f.restart()
		f.deliverAll()
		f.wantAwards(f.leader, 0)
		f.wantAwards(f.member, 0)
		f.channel = 2
		f.restart()
		f.deliverAll()
		f.wantAwards(f.leader, 1)
		f.wantAwards(f.member, 1)
	})
}

func TestRuneTrackClaimBlocksCelestialSealing(t *testing.T) {
	w := &World{runeTrackRewards: map[string][]*runeTrackReward{"owed": {{gold: 1}}}}
	if !w.hasPendingCelestialSealRewards("owed") || w.hasPendingCelestialSealRewards("paid") {
		t.Fatal("sealing must wait for exactly the characters with a claim")
	}
}

// A result for a claim that is no longer live must not pay the character.
func TestRuneTrackDeliveryRequiresItsClaim(t *testing.T) {
	f := newRuneTrackClaimFixture(t, &runeTrackMemoryBackend{accounts: map[string][]byte{}, globals: map[byte][]byte{}}, 1)
	f.settle()
	f.w.unindexPlayerCharacter(f.member)
	f.deliver()
	f.w.runeTrackRewards[f.leader.Char.UID] = []*runeTrackReward{{gold: 1}}
	f.apply()
	if f.leader.Char.Gold != 0 || len(f.w.criticalQuarantine) != 1 || len(f.w.runeTrackRewards[f.leader.Char.UID]) != 1 {
		t.Fatal("a delivery paid without its own claim")
	}
}

func TestHellGateClaimRowKeepsItsFormat(t *testing.T) {
	const saved = `{"characterUid":"owed","exp":5}`
	var claim model.HellGateRewardClaim
	if err := json.Unmarshal([]byte(saved), &claim); err != nil || claim.RuneTrack != nil {
		t.Fatalf("a row of the previous version did not load: %+v, %v", claim, err)
	}
	if payload, err := json.Marshal(claim); err != nil || string(payload) != saved {
		t.Fatalf("a Hell Gate claim changed its row: %s, %v", payload, err)
	}
}
