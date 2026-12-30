package game

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// inlineWorld gives a test World the production write queue, without workers.
// A test calls settleWrites where the database answers.
func inlineWorld(w *World) *World {
	const capacity = 256
	queue := &criticalPersistence{
		store: certified(&inlineStore{w: w}), capacity: capacity, now: w.now,
		jobs:       make(chan criticalPersistenceJob, capacity),
		results:    make(chan criticalPersistenceResult, capacity),
		stopped:    make(chan struct{}),
		pending:    make(map[uint64]*criticalPersistencePending),
		accounts:   make(map[string]uint64),
		characters: make(map[string]uint64),
	}
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.criticalWrites.activeWorld = w
	claimPlayers(w)
	return w
}

// claimPlayers registers each player of a test World as the owner of its
// account and character, as a login and a world entry do.
func claimPlayers(w *World) {
	if w.accountSessions == nil {
		w.accountSessions = make(map[string]*net.Session)
	}
	for session, p := range w.players {
		if p == nil || p.Account == nil || session == nil {
			continue
		}
		if p.Session == nil {
			p.Session = session
		}
		key := accountSessionKey(p.Account.Name)
		if owner := w.accountSessions[key]; key == "" || owner != nil && owner != session {
			p.Account.Name = fmt.Sprintf("%s%d", p.Account.Name, session.ID)
			key = accountSessionKey(p.Account.Name)
		}
		w.accountSessions[key] = session
		if p.Char != nil && p.Char.UID == "" {
			p.Char.UID = testCharacterUID(uint16(session.ID), p.Char.Name)
		}
		if p.InWorld && p.ID == 0 {
			p.ID = uint16(session.ID)
		}
		if p.InWorld && p.ID != 0 {
			if w.playersByID == nil {
				w.playersByID = make(map[uint16]*Player)
			}
			w.playersByID[p.ID] = p
			if p.Char != nil && p.Char.UID != "" {
				if w.playersByCharacterUID == nil {
					w.playersByCharacterUID = make(map[string]*Player)
				}
				w.playersByCharacterUID[p.Char.UID] = p
			}
		}
	}
}

// settleWrites runs each accepted write of an inlineWorld and applies its result, as
// the World loop does. It has no effect on a World with a real queue.
func settleWrites(w *World) {
	if w == nil || w.criticalWrites == nil || w.criticalWrites.queue == nil {
		return
	}
	queue := w.criticalWrites.queue
	if _, inline := uncertified(queue.store).(*inlineStore); !inline {
		return
	}
	for {
		select {
		case job, open := <-queue.jobs:
			if !open {
				return
			}
			queue.results <- queue.execute(job)
			w.processCriticalCompletions(1)
		default:
			return
		}
	}
}

// settled applies the pending writes of the action that produced value.
func settled[T any](w *World, value T) T {
	settleWrites(w)
	return value
}

// tickWarsNow repeats the war tick of one instant while it queues writes, as
// the World loop does in the next cycles.
func tickWarsNow(w *World, now time.Time) {
	for range 16 {
		w.tickGuildWars(now)
		if w.criticalWrites == nil || w.criticalWrites.queue == nil || len(w.criticalWrites.queue.jobs) == 0 {
			return
		}
		settleWrites(w)
		w.warNextTick = time.Time{}
	}
}

// tickRoomsNow repeats the room tick of one instant while it queues writes.
func tickRoomsNow(w *World, now time.Time) {
	for range 4 {
		w.tickItemInstances(now)
		settleWrites(w)
	}
}

// tickHellGateNow repeats the Hell Gate tick until its reward is durable.
func tickHellGateNow(w *World, inst *ItemInstance, now time.Time) {
	w.itemInstances[inst.RuntimeID] = inst
	for range 4 {
		w.tickHellGate(w.itemInstances[inst.RuntimeID], now)
		settleWrites(w)
	}
}

// completeRoom settles the reward of a cleared room.
func completeRoom(w *World, inst *ItemInstance, now time.Time) bool {
	if w.itemInstances == nil {
		w.itemInstances = make(map[string]*ItemInstance)
	}
	w.itemInstances[inst.RuntimeID] = inst
	err := w.queueCriticalInstanceReward(inst, now)
	settleWrites(w)
	return err == nil && inst.RewardGranted
}

// useTicket uses the item of a carry slot with one instance rule.
func useTicket(w *World, p *Player, slot byte, rule model.VolatileRule) {
	index := p.Char.Inv[slot].Index
	w.volatiles.Items = map[uint16]model.VolatileRule{index: rule}
	w.volatiles.ItemCodes = map[uint16]int{index: 21}
	if w.items == nil {
		w.items = make(map[uint16]model.ItemDef)
	}
	if _, known := w.items[index]; !known {
		w.items[index] = model.ItemDef{Index: index}
	}
	w.onUseItem(p.Session, useItemPacket(uint32(slot), 0))
	settleWrites(w)
}

// refusalPackets empties the queue of a player. It reports a packet that a
// refused durable action must not send: only slots, wealth and notices return.
func refusalPackets(t *testing.T, p *Player) int {
	t.Helper()
	packets := readPvPTestPackets(t, p)
	for _, packet := range packets {
		switch wire.ParseHeader(packet).Type {
		case wire.OpSendItem, wire.OpUpdateEtc, wire.OpMessagePanel, wire.OpUpdateCarry, wire.OpUpdateCargoGold, wire.OpUpdateScore:
		default:
			t.Fatalf("a refused action published packet %#x", wire.ParseHeader(packet).Type)
		}
	}
	return len(packets)
}

// storedCharacters counts the used slots of an account.
func storedCharacters(account *model.Account) int {
	used := 0
	for _, ch := range account.Chars {
		if ch.Name != "" {
			used++
		}
	}
	return used
}

// teleportNow completes a public teleport as the World loop does.
func teleportNow(w *World, p *Player, x, y uint16) bool {
	done := false
	if !w.requestPlayerTeleport(p, x, y, func() { done = true }, nil) {
		return false
	}
	settleWrites(w)
	return done
}

// Simple test stores record a save through one of these forms.
type (
	tradeBatchStore interface {
		SaveAccounts(...*model.Account) error
	}
	playerStateBatchStore interface {
		SavePlayerStateBatch(*model.GuildRegistry, string, *model.CharState, ...*model.Account) error
	}
	guildSaver interface {
		SaveGameState(*model.GuildRegistry, ...*model.Account) error
	}
	roomSaver interface {
		SaveGameStateWithInstanceState(*model.GuildRegistry, *model.InstanceStateSnapshot, ...*model.Account) error
	}
	charStateSaver interface {
		SaveCharState(string, *model.CharState) error
	}
)

// inlineStore serves the certified write forms from the simple store of a
// test. A failure of that store is a certified rejection.
type inlineStore struct{ w *World }

func (s *inlineStore) LoadAccount(name string) (*model.Account, error) {
	return s.w.store.LoadAccount(name)
}

func (s *inlineStore) SaveAccount(account *model.Account) error {
	return s.SaveCriticalAccounts(account)
}

func inlineRejection(err error) error {
	if err == nil || store.IsWriteRejected(err) {
		return err
	}
	return fmt.Errorf("%w: %w", err, (&store.PostgresStore{}).SaveCriticalAccounts())
}

func (s *inlineStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	if s.w.store == nil {
		return nil
	}
	if certified, ok := s.w.store.(criticalAccountStore); ok {
		return certified.SaveCriticalAccounts(accounts...)
	}
	if len(accounts) == 1 {
		return inlineRejection(s.w.store.SaveAccount(accounts[0]))
	}
	if batch, ok := s.w.store.(tradeBatchStore); ok {
		return inlineRejection(batch.SaveAccounts(accounts...))
	}
	if state, ok := s.w.store.(guildSaver); ok {
		return inlineRejection(state.SaveGameState(nil, accounts...))
	}
	return inlineRejection(errors.New("test store does not support multi-account transactions"))
}

func (s *inlineStore) SavePlayerState(guilds *model.GuildRegistry, account *model.Account, uid string, state *model.CharState) error {
	return s.SaveCriticalGameState(guilds, nil, uid, state, account)
}

func (s *inlineStore) SavePlayerStateBatch(guilds *model.GuildRegistry, uid string, state *model.CharState, accounts ...*model.Account) error {
	if real, ok := s.w.store.(*store.PostgresStore); ok {
		return real.SavePlayerStateBatch(guilds, uid, state, accounts...)
	}
	return s.SaveCriticalGameState(guilds, nil, uid, state, accounts...)
}

func (s *inlineStore) SaveCriticalInstanceState(instances *model.InstanceStateSnapshot, accounts ...*model.Account) error {
	return s.SaveCriticalGameState(nil, instances, "", nil, accounts...)
}

func (s *inlineStore) SaveCriticalGameState(guilds *model.GuildRegistry, instances *model.InstanceStateSnapshot,
	uid string, state *model.CharState, accounts ...*model.Account) error {
	backend := s.w.store
	if certified, ok := backend.(criticalGameStateStore); ok {
		return certified.SaveCriticalGameState(guilds, instances, uid, state, accounts...)
	}
	if instances != nil {
		if certified, ok := backend.(criticalInstanceStore); ok && guilds == nil && uid == "" {
			return certified.SaveCriticalInstanceState(instances, accounts...)
		}
		if rooms, ok := backend.(roomSaver); ok {
			if err := rooms.SaveGameStateWithInstanceState(guilds, instances, accounts...); err != nil {
				return inlineRejection(err)
			}
			return s.saveCharState(uid, state)
		}
		if rooms, ok := backend.(instanceRuntimeStore); ok && len(accounts) == 0 && guilds == nil {
			return inlineRejection(rooms.SaveInstanceState(instances))
		}
	}
	if guilds != nil {
		if registry, ok := backend.(guildSaver); ok {
			if err := registry.SaveGameState(guilds, accounts...); err != nil {
				return inlineRejection(err)
			}
			return s.saveCharState(uid, state)
		}
		if len(accounts) == 0 {
			return nil
		}
	}
	if uid != "" {
		if batch, ok := backend.(playerStateBatchStore); ok {
			return inlineRejection(batch.SavePlayerStateBatch(nil, uid, state, accounts...))
		}
		if single, ok := backend.(playerStateStore); ok && len(accounts) == 1 {
			return inlineRejection(single.SavePlayerState(nil, accounts[0], uid, state))
		}
	}
	if len(accounts) != 0 {
		if err := s.SaveCriticalAccounts(accounts...); err != nil {
			return err
		}
	}
	return s.saveCharState(uid, state)
}

func (s *inlineStore) saveCharState(uid string, state *model.CharState) error {
	if states, ok := s.w.store.(charStateSaver); ok && uid != "" {
		return inlineRejection(states.SaveCharState(uid, state))
	}
	return nil
}

func (w *World) showPlayerPair(a, b *Player) {
	w.showPlayerTo(a, b)
	w.showPlayerTo(b, a)
}

type timedAccountItemsSnapshot struct {
	equip [][model.MaxEquipSlots]model.Item
	inv   [][model.MaxCarry]model.Item
	cargo [model.MaxCargo]model.Item
}

func snapshotTimedAccountItems(account *model.Account) timedAccountItemsSnapshot {
	snapshot := timedAccountItemsSnapshot{}
	if account == nil {
		return snapshot
	}
	snapshot.equip = make([][model.MaxEquipSlots]model.Item, len(account.Chars))
	snapshot.inv = make([][model.MaxCarry]model.Item, len(account.Chars))
	for i := range account.Chars {
		snapshot.equip[i] = account.Chars[i].Equip
		snapshot.inv[i] = account.Chars[i].Inv
	}
	snapshot.cargo = account.Cargo
	return snapshot
}

// indexMembers records the room of each member of a test fixture.
func indexMembers(w *World, inst *ItemInstance) {
	if w == nil || inst == nil {
		return
	}
	for _, id := range inst.MemberIDs {
		w.setPlayerInstanceIndex(id, inst.RuntimeID)
	}
}

// loadSidecar reads and installs the stored buffs and counters of a player.
func loadSidecar(w *World, p *Player) error {
	state, err := w.store.(charStateStore).LoadCharState(p.Char.UID)
	if err == nil {
		w.installCharState(p, state)
	}
	return err
}

// contained reports that an unknown outcome stayed fenced while the World
// continued to run.
func contained(w *World) bool {
	return len(w.criticalQuarantine) != 0 && !w.shuttingDown && w.shutdownErr == nil && !w.criticalWrites.queue.stopping
}

// containedError is the retained cause of the fenced outcomes.
func containedError(w *World) error {
	var causes []error
	for id := range w.criticalQuarantine {
		causes = append(causes, w.criticalWrites.continuations[id].err)
	}
	return errors.Join(causes...)
}

// failedClosed reports that a failed outcome published nothing. An unknown
// outcome keeps its accounts fenced. A known commit only ends the sessions, so
// that the next login loads the stored state.
func failedClosed(w *World, unknown bool, players ...*Player) bool {
	fenced := len(w.criticalQuarantine) != 0
	for _, p := range players {
		if !p.PersistencePoisoned || !p.Session.IsClosed() || p.Session.QueuedPacketsForTest() != 0 ||
			w.criticalPlayerReserved(p) != fenced {
			return false
		}
	}
	if fenced {
		return contained(w) && len(w.criticalWrites.queue.pending) == 1
	}
	return !unknown && !w.shuttingDown && len(w.criticalWrites.queue.pending) == 0
}

// shutdownKept runs the final save and reports that it lost no failure.
func shutdownKept(w *World) bool {
	fenced := len(w.criticalQuarantine) != 0
	done := make(chan error, 1)
	w.runShutdown(done)
	return (<-done != nil) == fenced
}

type criticalAccountStore interface {
	SaveCriticalAccounts(...*model.Account) error
}

type criticalInstanceStore interface {
	SaveCriticalInstanceState(*model.InstanceStateSnapshot, ...*model.Account) error
}

type criticalGameStateStore interface {
	SaveCriticalGameState(*model.GuildRegistry, *model.InstanceStateSnapshot, string, *model.CharState, ...*model.Account) error
}

// certifiedStore completes a test store for the queue. A write form that the
// store does not have goes to its nearest form, or else to its recorder.
type certifiedStore struct{ store.Store }

func certified(backend store.Store) criticalStore {
	if backend == nil {
		return nil
	}
	if full, ok := backend.(criticalStore); ok {
		return full
	}
	return &certifiedStore{backend}
}

// uncertified returns the store that a test gave to the queue.
func uncertified(backend criticalStore) store.Store {
	if wrapped, ok := backend.(*certifiedStore); ok {
		return wrapped.Store
	}
	return backend
}

func (s *certifiedStore) record(write criticalWrite) error {
	if recorder, ok := s.Store.(interface{ record(criticalWrite) error }); ok {
		return recorder.record(write)
	}
	return errors.New("the test store does not have this write form")
}

func (s *certifiedStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	if full, ok := s.Store.(criticalAccountStore); ok {
		return full.SaveCriticalAccounts(accounts...)
	}
	if batch, ok := s.Store.(tradeBatchStore); ok && len(accounts) > 1 {
		return batch.SaveAccounts(accounts...)
	}
	if len(accounts) == 1 {
		return s.SaveAccount(accounts[0])
	}
	return s.record(criticalWrite{accounts: accounts})
}

func (s *certifiedStore) SavePlayerStateBatch(guilds *model.GuildRegistry, uid string, state *model.CharState, accounts ...*model.Account) error {
	if batch, ok := s.Store.(playerStateBatchStore); ok {
		return batch.SavePlayerStateBatch(guilds, uid, state, accounts...)
	}
	if single, ok := s.Store.(playerStateStore); ok && len(accounts) == 1 {
		return single.SavePlayerState(guilds, accounts[0], uid, state)
	}
	return s.record(criticalWrite{accounts: accounts, character: &criticalCharacterState{uid: uid, state: state}})
}

func (s *certifiedStore) SaveCriticalInstanceState(instances *model.InstanceStateSnapshot, accounts ...*model.Account) error {
	return s.SaveCriticalInstanceRows(instances, nil, accounts...)
}

func (s *certifiedStore) SaveCriticalInstanceRows(instances *model.InstanceStateSnapshot, keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if rows, ok := s.Store.(criticalInstanceRowsStore); ok && keys != nil {
		return rows.SaveCriticalInstanceRows(instances, keys, accounts...)
	}
	if full, ok := s.Store.(criticalInstanceStore); ok {
		return full.SaveCriticalInstanceState(instances, accounts...)
	}
	if room, ok := s.Store.(instanceRuntimeStore); ok && len(accounts) == 0 {
		return room.SaveInstanceState(instances)
	}
	if both, ok := s.Store.(roomSaver); ok && len(accounts) != 0 {
		return both.SaveGameStateWithInstanceState(nil, instances, accounts...)
	}
	return s.record(criticalWrite{instances: instances, instanceKeys: keys, accounts: accounts})
}

func (s *certifiedStore) SaveCriticalGameState(guilds *model.GuildRegistry, instances *model.InstanceStateSnapshot, uid string,
	state *model.CharState, accounts ...*model.Account) error {
	return s.SaveCriticalGameStateRows(guilds, nil, instances, nil, uid, state, accounts...)
}

func (s *certifiedStore) SaveCriticalGameStateRows(guilds *model.GuildRegistry, guildKeys []store.GuildParticipant, instances *model.InstanceStateSnapshot,
	instanceKeys []store.InstanceParticipant, uid string, state *model.CharState, accounts ...*model.Account) error {
	if rows, ok := s.Store.(interface {
		SaveCriticalGameStateRows(*model.GuildRegistry, []store.GuildParticipant, *model.InstanceStateSnapshot,
			[]store.InstanceParticipant, string, *model.CharState, ...*model.Account) error
	}); ok && (guildKeys != nil || instanceKeys != nil) {
		return rows.SaveCriticalGameStateRows(guilds, guildKeys, instances, instanceKeys, uid, state, accounts...)
	}
	if full, ok := s.Store.(criticalGameStateStore); ok {
		return full.SaveCriticalGameState(guilds, instances, uid, state, accounts...)
	}
	write := criticalWrite{guilds: guilds, guildKeys: guildKeys, instances: instances, instanceKeys: instanceKeys, accounts: accounts}
	if uid != "" {
		write.character = &criticalCharacterState{uid: uid, state: state}
	}
	return s.record(write)
}

func (s *certifiedStore) SaveDonateAccount(account *model.Account, credits []int64, ledger []store.DonateLedgerEntry, version uint32) error {
	if donate, ok := s.Store.(interface {
		SaveDonateAccount(*model.Account, []int64, []store.DonateLedgerEntry, uint32) error
	}); ok {
		return donate.SaveDonateAccount(account, credits, ledger, version)
	}
	return s.record(criticalWrite{accounts: []*model.Account{account},
		donate: &criticalDonateWrite{credits: credits, ledger: ledger, catalogVersion: version}})
}
