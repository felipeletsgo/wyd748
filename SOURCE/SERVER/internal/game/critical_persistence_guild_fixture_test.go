package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

type criticalTreasuryTestStore struct {
	*criticalGameStateTestStore
	finalRelease <-chan struct{}
}

func (s *criticalTreasuryTestStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	return s.record(criticalWrite{accounts: accounts})
}

func (s *criticalTreasuryTestStore) SaveCriticalInstanceState(state *model.InstanceStateSnapshot,
	accounts ...*model.Account) error {
	return s.record(criticalWrite{accounts: accounts, instances: state})
}

func (s *criticalTreasuryTestStore) SavePlayerState(guilds *model.GuildRegistry, account *model.Account,
	uid string, state *model.CharState) error {
	return s.SavePlayerStateBatch(guilds, uid, state, account)
}

func (s *criticalTreasuryTestStore) SavePlayerStateBatch(guilds *model.GuildRegistry,
	uid string, state *model.CharState, accounts ...*model.Account) error {
	write := criticalWrite{accounts: accounts, guilds: guilds,
		character: &criticalCharacterState{uid: uid, state: state}}
	if s.finalRelease != nil {
		s.entered <- write
		<-s.finalRelease
		return nil
	}
	return s.record(write)
}

func configureCriticalTreasury(w *World, p *Player, amount uint64) *Mob {
	w.warLocation = time.UTC
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{{ID: 1, Name: "Treasury", Members: []model.GuildMember{{
			Character: p.Char.Name, Account: p.Account.Name, Rank: model.GuildRankLeader,
		}}}}}
	p.Char.GuildID, p.Char.GuildRank = 1, model.GuildRankLeader
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	w.guilds.Wars.Cities.Territories[0].Treasury = amount
	p.X, p.Y, p.Char.X, p.Char.Y = 2107, 2143, 2107, 2143
	w.updatePlayerSpatial(p)
	settleWrites(w)
	collector := &Mob{ID: 3100, X: 2107, Y: 2144,
		Def: &model.NPCDef{Name: "Collector", Tipo: model.TipoNPC, Score: &model.Score{Merchant: 6, Level: 0}}}
	w.registerMobSpatial(collector)
	settleWrites(w)
	p.show(collector.ID)
	return collector
}

func criticalTreasuryFixture(t *testing.T, amount uint64) (*World, *Player, *Mob, *guildFlowStore,
	*criticalTestStore, *criticalPersistence, func()) {
	t.Helper()
	w, p, _ := handlerTestWorld(t)
	w.clock = newFakeClock(time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC))
	collector := configureCriticalTreasury(w, p, amount)
	settleWrites(w)
	w.warConfig.Enabled = false
	// Admission precedes the due-tick probe; handle also runs the scheduler.
	w.warNextTick = w.now().Add(time.Minute)
	settleWrites(w)
	fallback := &guildFlowStore{}
	w.store = fallback
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("treasury fixture account admission failed")
	}
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 8), release: gate}
	q := newCriticalTestQueue(t, &criticalTreasuryTestStore{criticalGameStateTestStore: &criticalGameStateTestStore{base}}, 2, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return w, p, collector, fallback, base, q, release
}

// queueGuildGold submits one write that changes the guild registry and the
// gold of one member. Fence tests use it as their pending guild write.
func queueGuildGold(w *World, p *Player, amount uint32) error {
	proposed, account := w.criticalGuildSnapshot(), accountStateSnapshot(p.Account)
	settleWrites(w)
	proposed.Guilds[0].Fame++
	account.Chars[p.CharSlot].Gold += amount
	return settled(w, w.queueGuildAccountChange(p, []*Player{p}, proposed, map[*Player]*model.Account{p: account},
		"The guild test write failed.", func() { p.Char.Gold += amount }, func() {
			p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		}))
}
