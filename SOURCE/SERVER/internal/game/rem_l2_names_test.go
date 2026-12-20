package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func remL2CertifiedRejectErr(cause string) error {
	base := (&store.PostgresStore{}).SaveCriticalAccounts()
	return fmt.Errorf("%s: %w", cause, base)
}

type remL2NamesStore struct {
	mu            sync.Mutex
	names         map[string]string // lowercase name -> lowercase account
	staleBoot     map[string]struct{}
	existsCalls   int
	entered       chan criticalWrite
	release       <-chan struct{}
	nextErr       error
	txStatus      string
	lastKeys      []store.InstanceParticipant
	lastInstances *model.InstanceStateSnapshot
}

func newRemL2NamesStore() *remL2NamesStore {
	return &remL2NamesStore{
		names:   make(map[string]string),
		entered: make(chan criticalWrite, 8),
	}
}

func (s *remL2NamesStore) LoadAccount(string) (*model.Account, error) { return nil, nil }
func (s *remL2NamesStore) SaveAccount(acc *model.Account) error {
	return s.commit(criticalWrite{accounts: []*model.Account{acc}})
}
func (s *remL2NamesStore) CharacterNameExists(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.existsCalls++
	_, ok := s.names[strings.ToLower(name)]
	return ok, nil
}
func (s *remL2NamesStore) CharacterNames() (map[string]struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]struct{}, len(s.staleBoot))
	for k := range s.staleBoot {
		out[k] = struct{}{}
	}
	return out, nil
}
func (s *remL2NamesStore) LoadInstanceState() (*model.InstanceStateSnapshot, error) {
	return &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}, nil
}
func (s *remL2NamesStore) SaveInstanceState(state *model.InstanceStateSnapshot) error {
	return s.commit(criticalWrite{instances: state})
}
func (s *remL2NamesStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	return s.commit(criticalWrite{accounts: accounts})
}
func (s *remL2NamesStore) SavePlayerStateBatch(_ *model.GuildRegistry, uid string, state *model.CharState, accounts ...*model.Account) error {
	return s.commit(criticalWrite{accounts: accounts, character: &criticalCharacterState{uid: uid, state: state}})
}
func (s *remL2NamesStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, accounts ...*model.Account) error {
	return s.commit(criticalWrite{accounts: accounts, instances: state, instanceKeys: keys})
}
func (s *remL2NamesStore) SaveCriticalGameState(guilds *model.GuildRegistry, instances *model.InstanceStateSnapshot, uid string, state *model.CharState, accounts ...*model.Account) error {
	return s.SaveCriticalGameStateRows(guilds, nil, instances, nil, uid, state, accounts...)
}
func (s *remL2NamesStore) SaveCriticalGameStateRows(guilds *model.GuildRegistry, guildKeys []store.GuildParticipant,
	instances *model.InstanceStateSnapshot, instanceKeys []store.InstanceParticipant, uid string, state *model.CharState, accounts ...*model.Account) error {
	var cs *criticalCharacterState
	if uid != "" {
		cs = &criticalCharacterState{uid: uid, state: state}
	}
	return s.commit(criticalWrite{
		accounts: accounts, character: cs, guilds: guilds, guildKeys: guildKeys,
		instances: instances, instanceKeys: instanceKeys,
	})
}
func (s *remL2NamesStore) TransactionStatus(string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.txStatus, nil
}

func (s *remL2NamesStore) commit(write criticalWrite) error {
	s.entered <- write
	s.mu.Lock()
	release := s.release
	s.mu.Unlock()
	if release != nil {
		<-release
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nextErr != nil {
		err := s.nextErr
		s.nextErr = nil
		return err
	}
	// Mirror PostgreSQL character_names reservation per account.
	for _, acc := range write.accounts {
		accKey := accountSessionKey(acc.Name)
		desired := make(map[string]struct{}, len(acc.Chars))
		for _, ch := range acc.Chars {
			if ch.Name == "" {
				continue
			}
			key := strings.ToLower(ch.Name)
			if owner, taken := s.names[key]; taken && owner != accKey {
				return remL2CertifiedRejectErr(fmt.Sprintf("store: character %q already belongs to another account", key))
			}
			desired[key] = struct{}{}
		}
		for existing, owner := range s.names {
			if owner == accKey {
				if _, keep := desired[existing]; !keep {
					delete(s.names, existing)
				}
			}
		}
		for key := range desired {
			s.names[key] = accKey
		}
	}
	if write.instances != nil {
		s.lastKeys = append([]store.InstanceParticipant(nil), write.instanceKeys...)
		s.lastInstances = write.instances.Clone()
	}
	return nil
}

func remL2CreateCharPacket(slot int, name string, class int) []byte {
	pkt := make([]byte, 36)
	binary.LittleEndian.PutUint16(pkt[4:6], wire.OpCreateCharacter)
	binary.LittleEndian.PutUint32(pkt[12:16], uint32(slot))
	copy(pkt[16:32], name)
	binary.LittleEndian.PutUint32(pkt[32:36], uint32(class))
	return pkt
}

func remL2World(t *testing.T, backend *remL2NamesStore, channel byte) (*World, *criticalPersistence) {
	t.Helper()
	queue := newCriticalTestQueue(t, backend, 1, 8)
	owner := newCriticalPersistenceOwner(queue)
	w := &World{
		store:                      backend,
		channel:                    channel,
		commands:                   make(chan command, 16),
		players:                    make(map[*gameNet.Session]*Player),
		playersByID:                make(map[uint16]*Player),
		playersByCharacterUID:      make(map[string]*Player),
		playersByName:              make(map[string]*Player),
		accountSessions:            make(map[string]*gameNet.Session),
		charNameClaims:             make(map[string]*characterNameClaim),
		itemInstances:              make(map[string]*ItemInstance),
		playerInstance:             make(map[uint16]string),
		pendingInstanceMembers:     make(map[string]map[string]struct{}),
		pendingInstanceLeaders:     make(map[string]string),
		nightmarePartyRuns:         make(map[string]int),
		criticalWrites:             owner,
		criticalAccountContainment: true,
		clock:                      newFakeClock(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)),
		charSpawn:                  model.CharacterSpawn{X: 2100, Y: 2100},
		items:                      map[uint16]model.ItemDef{model.CelestialSealItem: {Index: model.CelestialSealItem}},
	}
	w.charTemplates[0] = model.CharacterTemplate{
		Name: "TK", Class: 0,
		Score: model.Score{Version: model.ScoreVersion, Level: 1, MaxHP: 100, CurHP: 100, MaxMP: 50, CurMP: 50},
	}
	owner.activeWorld = w
	return w, queue
}

func remL2AttachSelectionPlayer(w *World, sessionID int64, accName string, chars ...model.Char) *Player {
	s := gameNet.NewTestSession(sessionID, 16)
	acc := &model.Account{Name: accName, PasswordHash: "hash", Chars: chars}
	p := &Player{Session: s, Account: acc, CharSlot: -1}
	w.players[s] = p
	w.accountSessions[accountSessionKey(accName)] = s
	return p
}

func TestRemL2NamesTransactionalWorkerConflictPeerChangesAndClusterClaims(t *testing.T) {
	backend := newRemL2NamesStore()
	backend.staleBoot = map[string]struct{}{"peerfreed": {}}
	backend.names["peertaken"] = "peeracc"

	// Open with a transactional store must not load stale charNames.
	prepared, err := PrepareWorld(nil, nil, model.Catalog{}, [model.MaxCarry]int{}, model.VolatileCatalog{},
		model.CharacterTemplateFile{}, model.TerrainMap{})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := prepared.Open(backend)
	if err != nil {
		t.Fatal(err)
	}
	if opened.charNames != nil {
		t.Fatal("transactional store populated a stale startup charNames cache")
	}

	gate, release := criticalGate(t)
	backend.release = gate
	t.Cleanup(release)

	w1, queue := remL2World(t, backend, 1)
	w2 := &World{
		store:                      backend,
		channel:                    2,
		commands:                   make(chan command, 16),
		players:                    make(map[*gameNet.Session]*Player),
		playersByID:                make(map[uint16]*Player),
		playersByCharacterUID:      make(map[string]*Player),
		playersByName:              make(map[string]*Player),
		accountSessions:            make(map[string]*gameNet.Session),
		itemInstances:              make(map[string]*ItemInstance),
		playerInstance:             make(map[uint16]string),
		pendingInstanceMembers:     make(map[string]map[string]struct{}),
		pendingInstanceLeaders:     make(map[string]string),
		nightmarePartyRuns:         make(map[string]int),
		criticalWrites:             w1.criticalWrites,
		criticalAccountContainment: true,
		clock:                      w1.clock,
		charSpawn:                  w1.charSpawn,
		charTemplates:              w1.charTemplates,
	}
	cluster, err := NewChannelCluster(backend)
	if err != nil {
		t.Fatal(err)
	}
	cluster.owner = w1.criticalWrites
	if err := cluster.attach(w1); err != nil {
		t.Fatal(err)
	}
	if err := cluster.attach(w2); err != nil {
		t.Fatal(err)
	}

	p1 := remL2AttachSelectionPlayer(w1, 1, "accOne")
	p2 := remL2AttachSelectionPlayer(w2, 2, "accTwo")

	// 1. Peer-freed name succeeds without blocking on CharacterNameExists.
	cluster.enter(w1)
	w1.onCreateCharacter(p1.Session, remL2CreateCharPacket(0, "PeerFreed", 0))
	awaitCriticalWrite(t, backend.entered)
	if backend.existsCalls != 0 {
		t.Fatalf("world actor scanned CharacterNameExists %d time(s)", backend.existsCalls)
	}
	// Concurrent claim on channel 2 for the same name is denied while in flight.
	cluster.enter(w2)
	w2.onCreateCharacter(p2.Session, remL2CreateCharPacket(0, "peerfreed", 0))
	if len(backend.entered) != 0 {
		t.Fatal("second channel admitted a duplicate in-flight name claim")
	}

	release()
	backend.mu.Lock()
	backend.release = nil
	backend.mu.Unlock()
	awaitReadyCriticalResults(t, queue, 1)
	cluster.enter(w1)
	w1.processCriticalCompletions(1)
	if len(p1.Account.Chars) == 0 || p1.Account.Chars[0].Name != "PeerFreed" {
		t.Fatalf("peer-freed name was not created: %+v", p1.Account.Chars)
	}
	if w1.charNameClaimed("PeerFreed") {
		t.Fatal("committed creation leaked its temporary in-flight claim")
	}

	// 2. Peer-taken name is rejected in the worker and clears its temporary claim.
	cluster.enter(w2)
	w2.onCreateCharacter(p2.Session, remL2CreateCharPacket(0, "PeerTaken", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w2.processCriticalCompletions(1)
	if len(p2.Account.Chars) != 0 && p2.Account.Chars[0].Name != "" {
		t.Fatalf("peer-taken name was created: %+v", p2.Account.Chars)
	}
	if p2.PersistencePoisoned || w2.charNameClaimed("PeerTaken") {
		t.Fatal("worker name conflict poisoned player or leaked temporary claim")
	}
	if backend.existsCalls != 0 {
		t.Fatalf("world actor called CharacterNameExists %d time(s)", backend.existsCalls)
	}

	// Peer releases "PeerTaken" directly in PostgreSQL: next attempt succeeds identically.
	backend.mu.Lock()
	delete(backend.names, "peertaken")
	backend.mu.Unlock()
	w2.onCreateCharacter(p2.Session, remL2CreateCharPacket(0, "PeerTaken", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w2.processCriticalCompletions(1)
	if len(p2.Account.Chars) == 0 || p2.Account.Chars[0].Name != "PeerTaken" {
		t.Fatalf("name freed by peer was not usable: %+v", p2.Account.Chars)
	}
}

func TestRemL2NamesQuarantineRecoveryStaleOutcomeAndSharedTwin(t *testing.T) {
	backend := newRemL2NamesStore()
	w, queue := remL2World(t, backend, 1)
	p1 := remL2AttachSelectionPlayer(w, 1, "accOne")
	p2 := remL2AttachSelectionPlayer(w, 2, "accTwo")

	// Unknown commit outcome quarantines and denies the name during uncertainty.
	backend.nextErr = &store.UnresolvedCommitError{XID: "9001", Cause: errors.New("lost commit ack")}
	backend.txStatus = "in progress"
	w.onCreateCharacter(p1.Session, remL2CreateCharPacket(0, "Uncertain", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !w.charNameClaimed("Uncertain") {
		t.Fatal("uncertain creation did not keep temporary claim")
	}
	w.onCreateCharacter(p2.Session, remL2CreateCharPacket(0, "Uncertain", 0))
	if len(backend.entered) != 0 {
		t.Fatal("name claim was admitted during quarantine uncertainty")
	}

	// Non-final status keeps the claim held.
	w.quarantineCheckAt = time.Time{}
	w.checkQuarantinedCommits(w.now())
	w.handle(<-w.commands)
	if !w.charNameClaimed("Uncertain") {
		t.Fatal("in-progress quarantine status released temporary claim")
	}

	// Confirmed abort releases the claim so a successor can claim the name.
	backend.mu.Lock()
	backend.txStatus = "aborted"
	backend.mu.Unlock()
	w.quarantineCheckAt = time.Time{}
	w.checkQuarantinedCommits(w.now())
	w.handle(<-w.commands)
	if w.charNameClaimed("Uncertain") {
		t.Fatal("verified quarantine abort did not release temporary claim")
	}
	w.onCreateCharacter(p2.Session, remL2CreateCharPacket(0, "Uncertain", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if len(p2.Account.Chars) == 0 || p2.Account.Chars[0].Name != "Uncertain" {
		t.Fatalf("successor could not use name after verified abort: %+v", p2.Account.Chars)
	}

	// Stale claim release must never clear a successor claim.
	stale, ok := w.claimCharacterName("GuardName")
	if !ok {
		t.Fatal("initial claim failed")
	}
	w.releaseCharacterNameClaim(stale)
	successor, ok := w.claimCharacterName("GuardName")
	if !ok {
		t.Fatal("successor claim failed")
	}
	w.releaseCharacterNameClaim(stale)
	if !w.charNameClaimed("GuardName") || w.charNameClaims["guardname"] != successor {
		t.Fatal("stale claim release cleared a successor claim")
	}
	w.releaseCharacterNameClaim(successor)

	// Shared Mortal+Arch twin name: deleting one twin retains the name; deleting the last releases it.
	pTwin := remL2AttachSelectionPlayer(w, 3, "accTwin",
		model.Char{UID: "11111111111111111111111111111111", Name: "TwinHero", Score: testScore(model.Score{Level: 100})},
		model.Char{UID: "22222222222222222222222222222222", Name: "TwinHero", Evolution: "arch", Score: testScore(model.Score{Level: 100})},
	)
	backend.mu.Lock()
	backend.names["twinhero"] = "acctwin"
	backend.mu.Unlock()

	req0 := &characterDeleteRequest{account: pTwin.Account, slot: 0, name: "TwinHero", uid: pTwin.Account.Chars[0].UID, hash: "hash"}
	pTwin.deleteRequest = req0
	w.onCharacterDeleteVerified(pTwin.Session, pTwin, req0, true, false)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if backend.names["twinhero"] != "acctwin" {
		t.Fatal("deleting one twin released the shared name")
	}

	// Deleting the last twin releases the name so another account can claim it.
	req1 := &characterDeleteRequest{account: pTwin.Account, slot: 1, name: "TwinHero", uid: pTwin.Account.Chars[1].UID, hash: "hash"}
	pTwin.deleteRequest = req1
	w.onCharacterDeleteVerified(pTwin.Session, pTwin, req1, true, false)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if _, stillOwned := backend.names["twinhero"]; stillOwned || w.charNameClaimed("TwinHero") {
		t.Fatal("deleting the last twin left the name reserved")
	}
	w.onCreateCharacter(p2.Session, remL2CreateCharPacket(1, "TwinHero", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if len(p2.Account.Chars) < 2 || p2.Account.Chars[1].Name != "TwinHero" {
		t.Fatalf("freed twin name could not be claimed: %+v", p2.Account.Chars)
	}
}

func TestRemL2NamesPutoutSealWorkerConflictReleasesClaim(t *testing.T) {
	backend := newRemL2NamesStore()
	backend.names["takenname"] = "peeracc"
	w, queue := remL2World(t, backend, 1)

	carrierUID := "33333333333333333333333333333333"
	sourceUID := "44444444444444444444444444444444"
	itemUID := "55555555555555555555555555555555"
	seal := model.NewCelestialSeal(itemUID, 1)
	carrier := model.Char{UID: carrierUID, Name: "Carrier", Score: testScore(model.Score{Level: 100, MaxHP: 100, CurHP: 100, MaxMP: 50, CurMP: 50})}
	carrier.Inv[0] = seal
	acc := &model.Account{
		Name:  "sealAcc",
		Chars: []model.Char{carrier},
		CelestialCapsules: []model.CelestialCapsule{{
			ID: 1, ItemUID: itemUID, SourceUID: sourceUID,
			Character: model.Char{UID: sourceUID, Name: "OldCel", Class: 1, Evolution: "celestial", Score: testScore(model.Score{Level: 90})},
		}},
	}
	s := gameNet.NewTestSession(10, 16)
	p := &Player{Session: s, Account: acc, Char: &acc.Chars[0], CharSlot: 0, ID: 1, InWorld: true, Visible: map[uint16]struct{}{}}
	w.players[s] = p
	w.playersByID[p.ID] = p
	w.accountSessions[accountSessionKey(acc.Name)] = s
	w.indexPlayerCharacter(p)

	w.onPutoutSeal(s, putoutSealPacket(placeInv, 0, 2100, 2100, "TakenName"))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)

	if w.charNameClaimed("TakenName") || len(acc.CelestialCapsules) != 1 || p.Char.Inv[0] != seal || p.PersistencePoisoned {
		t.Fatal("worker conflict on PutoutSeal did not cleanly retain capsule and release claim")
	}
}

func TestRemL2NamesDeletionRetiresFrozenAndDeferredHellGateClaims(t *testing.T) {
	backend := newRemL2NamesStore()
	w, queue := remL2World(t, backend, 1)
	now := w.now()

	uidFrozen := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	uidPreserved := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	uidDeferred := "cccccccccccccccccccccccccccccccc"
	uidSelectionKeep := "dddddddddddddddddddddddddddddddd"

	cfg := model.VolatileInstance{
		ID: "hell-gate-rem", StateMachine: "hell_gate",
		HellGate: &model.VolatileHellGate{Version: 2, RewardEXP: 100},
	}
	inst := &ItemInstance{
		Config: cfg, RuntimeID: cfg.ID, State: hellGateRewardPending,
		HardDeadline: now, HellGateDionysHP: 1,
		HellGatePendingRewards: []model.HellGateRewardClaim{
			{CharacterUID: uidFrozen, EXP: 100},
			{CharacterUID: uidPreserved, EXP: 100},
		},
	}
	w.itemInstances[inst.RuntimeID] = inst
	w.hellGateRewards = []model.HellGateRewardClaim{
		{CharacterUID: uidDeferred, EXP: 200},
		{CharacterUID: uidSelectionKeep, EXP: 200},
	}

	pFrozen := remL2AttachSelectionPlayer(w, 1, "accFrozen",
		model.Char{UID: uidFrozen, Name: "FrozenDel", Score: testScore(model.Score{Level: 50})})
	pDeferred := remL2AttachSelectionPlayer(w, 2, "accDeferred",
		model.Char{UID: uidDeferred, Name: "DeferredDel", Score: testScore(model.Score{Level: 50})})
	// Unrelated player at selection whose deferred claim must stay preserved.
	_ = remL2AttachSelectionPlayer(w, 3, "accKeep",
		model.Char{UID: uidSelectionKeep, Name: "KeepSel", Score: testScore(model.Score{Level: 50})})

	// 1. Certified rejection retains both character and frozen Hell Gate entitlement together.
	backend.nextErr = remL2CertifiedRejectErr("injected deletion rejection")
	reqReject := &characterDeleteRequest{account: pFrozen.Account, slot: 0, name: "FrozenDel", uid: uidFrozen, hash: "hash"}
	pFrozen.deleteRequest = reqReject
	w.onCharacterDeleteVerified(pFrozen.Session, pFrozen, reqReject, true, false)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if pFrozen.Account.Chars[0].UID != uidFrozen || len(inst.HellGatePendingRewards) != 2 {
		t.Fatal("rejected deletion did not retain character and frozen Hell Gate claim together")
	}

	// 2. Deletion before settlement retires only the exact UID from the runtime row.
	reqFrozen := &characterDeleteRequest{account: pFrozen.Account, slot: 0, name: "FrozenDel", uid: uidFrozen, hash: "hash"}
	pFrozen.deleteRequest = reqFrozen
	w.onCharacterDeleteVerified(pFrozen.Session, pFrozen, reqFrozen, true, false)
	awaitCriticalWrite(t, backend.entered)
	// Settlement must be serialized while deletion holds the Hell Gate runtime row.
	if err := w.queueCriticalInstanceReward(inst, now); !errors.Is(err, errCriticalPersistenceBusy) {
		t.Fatalf("settlement ran concurrently with deletion: %v", err)
	}
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if pFrozen.Account.Chars[0].Name != "" || len(inst.HellGatePendingRewards) != 1 ||
		inst.HellGatePendingRewards[0].CharacterUID != uidPreserved {
		t.Fatalf("frozen claim retirement failed: chars=%+v pending=%+v", pFrozen.Account.Chars, inst.HellGatePendingRewards)
	}
	if len(backend.lastKeys) != 1 || backend.lastKeys[0] != (store.InstanceParticipant{Channel: 1, RuntimeID: inst.RuntimeID}) {
		t.Fatalf("frozen retirement did not use row-scoped key: %+v", backend.lastKeys)
	}

	// 3. Subsequent settlement moves only the surviving UID to deferred claims; retired UID never appears.
	if err := w.queueCriticalInstanceReward(inst, now); err != nil {
		t.Fatalf("settlement after deletion failed: %v", err)
	}
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	for _, claim := range w.hellGateRewards {
		if claim.CharacterUID == uidFrozen {
			t.Fatal("retired UID reappeared in deferred Hell Gate claims after settlement")
		}
	}

	// 4. Deletion after settlement retires only the exact UID from the channel globals row.
	reqDeferred := &characterDeleteRequest{account: pDeferred.Account, slot: 0, name: "DeferredDel", uid: uidDeferred, hash: "hash"}
	pDeferred.deleteRequest = reqDeferred
	w.onCharacterDeleteVerified(pDeferred.Session, pDeferred, reqDeferred, true, false)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if pDeferred.Account.Chars[0].Name != "" {
		t.Fatal("character was not deleted after deferred claim retirement")
	}
	if len(backend.lastKeys) != 1 || backend.lastKeys[0] != (store.InstanceParticipant{Channel: 1, RuntimeID: ""}) {
		t.Fatalf("deferred retirement did not use globals row key: %+v", backend.lastKeys)
	}
	var keptPreserved, keptSelection bool
	for _, claim := range w.hellGateRewards {
		if claim.CharacterUID == uidDeferred || claim.CharacterUID == uidFrozen {
			t.Fatalf("retired UID remained in deferred claims: %+v", w.hellGateRewards)
		}
		if claim.CharacterUID == uidPreserved {
			keptPreserved = true
		}
		if claim.CharacterUID == uidSelectionKeep {
			keptSelection = true
		}
	}
	if !keptPreserved || !keptSelection {
		t.Fatalf("unrelated claims were not preserved: %+v", w.hellGateRewards)
	}

	// 5. Reusing the deleted character's exact name and slot yields a new UID and receives no retired claim.
	w.onCreateCharacter(pDeferred.Session, remL2CreateCharPacket(0, "DeferredDel", 0))
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	recreated := pDeferred.Account.Chars[0]
	if recreated.Name != "DeferredDel" || recreated.UID == "" || recreated.UID == uidDeferred {
		t.Fatalf("recreated character did not get a fresh UID: %+v", recreated)
	}
	pDeferred.Char, pDeferred.CharSlot, pDeferred.ID, pDeferred.InWorld = &pDeferred.Account.Chars[0], 0, 5, true
	w.playersByID[pDeferred.ID] = pDeferred
	w.indexPlayerCharacter(pDeferred)
	expBefore := pDeferred.Char.Exp
	if err := w.deliverDeferredHellGateExperience(now); err != nil {
		t.Fatal(err)
	}
	if len(backend.entered) != 0 || pDeferred.Char.Exp != expBefore {
		t.Fatal("reused name/slot received a Hell Gate claim")
	}
}
