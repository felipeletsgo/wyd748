package game

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type bossAddSettlementStore struct {
	store.Store
	addAccount string
	entered    chan criticalWrite
	release    <-chan struct{}
	save       func(...*model.Account) error
}

func (s *bossAddSettlementStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	if accounts[0].Name == s.addAccount {
		s.entered <- criticalWrite{accounts: accounts}
		<-s.release
	}
	return s.save(accounts...)
}

func TestBossAddSettlesAfterEncounterCloses(t *testing.T) {
	for _, outcome := range []string{"rejected", "committed", "unknown", "live-encounter"} {
		t.Run(outcome, func(t *testing.T) {
			testBossAddSettlement(t, outcome, nil)
		})
	}
}

func TestBossAddSettlementWithPostgresRejection(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	testBossAddSettlement(t, "rejected", func(add, boss *model.Account) (store.Store, func(...*model.Account) error) {
		for _, account := range []*model.Account{add, boss} {
			account.Chars[0].UID = ""
			if err := pg.CreateAccount(account); err != nil {
				t.Fatal(err)
			}
		}
		// Keep the fixture row readable but force the pending add update to roll back.
		if _, err := conn.Exec(context.Background(), `ALTER TABLE accounts
			ADD CONSTRAINT reject_add_reward CHECK (name_key <> 'addfighter') NOT VALID`); err != nil {
			t.Fatal(err)
		}
		return pg, pg.SaveCriticalAccounts
	})
}

func testBossAddSettlement(t *testing.T, outcome string,
	prepareStore func(*model.Account, *model.Account) (store.Store, func(...*model.Account) error)) {
	t.Helper()
	w, boss, encounter, _ := newBossTestWorld(t, testBossProfile(t), 100)
	w.gameplay = model.DefaultGameplayConfig()
	w.rng = fixedRNG{value: 0}
	boss.Def.Gold = 11
	w.npcs[0].Gold = 7
	addKiller := addZonePlayer(w, 1, 2099, 2100, 100)
	settleWrites(w)
	bossKiller := addZonePlayer(w, 2, 2102, 2100, 100)
	settleWrites(w)
	addKiller.Account.Name, bossKiller.Account.Name = "addfighter", "bossfighter"
	claimPlayers(w)
	for _, p := range []*Player{addKiller, bossKiller} {
		p.Char.Name = p.Account.Name
		p.Account.PasswordHash = "test-only"
		p.show(boss.ID)
	}
	var backend store.Store
	var save func(...*model.Account) error
	if prepareStore != nil {
		backend, save = prepareStore(addKiller.Account, bossKiller.Account)
	} else {
		var addErr error
		switch outcome {
		case "rejected", "live-encounter":
			addErr = criticalCertifiedRejection(t)
		case "unknown":
			addErr = errors.New("add write acknowledgement unavailable")
		}
		backend = w.store
		addAccount := addKiller.Account.Name
		save = func(accounts ...*model.Account) error {
			if accounts[0].Name == addAccount {
				return addErr
			}
			return nil
		}
	}
	claimCriticalTestPlayers(t, w, addKiller, bossKiller)
	settleWrites(w)
	w.bossSummonAdds(encounter, boss, BossActionDef{SummonNPC: "Skeleton", SummonCount: 1, SummonMax: 1})
	settleWrites(w)
	if len(encounter.Adds) != 1 {
		t.Fatal("fixture did not summon one add")
	}
	var add *Mob
	for id := range encounter.Adds {
		add = w.mobsByID[id]
	}
	if add == nil || !addKiller.hasVisible(add.ID) || !bossKiller.hasVisible(add.ID) {
		t.Fatal("fixture add is unavailable to observers")
	}
	gate, release := criticalGate(t)
	adapter := &bossAddSettlementStore{Store: backend, addAccount: addKiller.Account.Name,
		entered: make(chan criticalWrite, 1), release: gate, save: save}
	q := newCriticalTestQueue(t, adapter, 2, 4)
	t.Cleanup(release)
	w.store, w.criticalWrites = backend, newCriticalPersistenceOwner(q)
	w.killMobState(addKiller, add, 100, 100)
	settleWrites(w)
	proposal := awaitCriticalWrite(t, adapter.entered)
	wantGold := proposal.accounts[0].Chars[0].Gold
	if wantGold == 0 || addKiller.Char.Gold != 0 || !add.Dead {
		t.Fatal("held add death did not isolate its reward")
	}
	if outcome != "live-encounter" {
		w.killMobState(bossKiller, boss, 100, 100)
		settleWrites(w)
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		w.applyCriticalCompletion(result)
		settleWrites(w)
		if w.bossFor(boss.ID) != nil || w.mobsByID[boss.ID] != nil || bossKiller.Char.Gold == 0 ||
			w.mobsByID[add.ID] != add || !add.Dead || !w.criticalAccountReserved(addKiller.Account.Name) {
			t.Fatal("boss completion invalidated the held add kill")
		}
	}
	for _, p := range []*Player{addKiller, bossKiller} {
		for _, ok := p.Session.DequeuePacketForTest(); ok; _, ok = p.Session.DequeuePacketForTest() {
		}
	}
	release()
	result := awaitCriticalResult(t, q)
	if (result.err == nil) != (outcome == "committed") || store.IsWriteRejected(result.err) != (outcome == "rejected" || outcome == "live-encounter") {
		t.Fatalf("unexpected write outcome: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	settleWrites(w)
	if outcome == "unknown" {
		if w.shuttingDown || !w.criticalAccountReserved(addKiller.Account.Name) || w.mobsByID[add.ID] != add || !add.Dead || addKiller.Char.Gold != 0 {
			t.Fatal("unknown write released the account, replayed the reward, or changed the held add")
		}
		return
	}
	if w.shuttingDown || w.criticalAccountReserved(addKiller.Account.Name) {
		t.Fatal("known settlement left the account fenced")
	}
	if outcome == "live-encounter" {
		if w.bossFor(boss.ID) != encounter || w.mobsByID[add.ID] != add || add.Dead || !bossKiller.hasVisible(add.ID) || addKiller.Char.Gold != 0 {
			t.Fatal("rejection did not restore its add to the live encounter")
		}
		return
	}
	if w.mobsByID[add.ID] != nil || !add.Dead || addKiller.hasVisible(add.ID) || bossKiller.hasVisible(add.ID) {
		t.Fatal("settled add survived its encounter")
	}
	if outcome == "committed" {
		if addKiller.Char.Gold != wantGold {
			t.Fatal("confirmed add reward was lost")
		}
		return
	}
	if addKiller.Char.Gold != 0 {
		t.Fatal("rejected add granted gold")
	}
	for _, p := range []*Player{addKiller, bossKiller} {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) || len(packet) != 16 || wire.ParseHeader(packet).Type != wire.OpRemoveMob ||
			wire.ParseHeader(packet).ID != add.ID || binary.LittleEndian.Uint32(packet[12:16]) != 0 || p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("rejected add did not send one removal to each observer")
		}
	}
	if prepareStore != nil {
		for _, p := range []*Player{addKiller, bossKiller} {
			loaded, err := backend.LoadAccount(p.Account.Name)
			if err != nil || loaded == nil || loaded.Chars[0].Gold != p.Char.Gold {
				t.Fatalf("PostgreSQL did not preserve the independently settled rewards: %v", err)
			}
		}
	}
}
