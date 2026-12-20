package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type criticalHeldGamblePostgresStore struct{ *criticalHeldPostgresStore }

func (s *criticalHeldGamblePostgresStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot,
	keys []store.InstanceParticipant, accounts ...*model.Account) error {
	s.attempts++
	s.entered <- criticalWrite{accounts: accountStateSnapshotsForTest(accounts), instances: state, instanceKeys: keys}
	<-s.release
	if s.attempts == 1 && s.foreign.Index != 0 {
		accounts[0].Chars[0].Inv[0] = s.foreign
	}
	return s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...)
}

func TestCriticalGamblePostgresCommitAndRejection(t *testing.T) {
	for _, mode := range []string{"loss", "silver", "silver-ledger-rejection"} {
		t.Run(mode, func(t *testing.T) {
			st := newIsolatedAccountStore(t)
			w, p, fallback := handlerTestWorld(t)
			w.clock = newFakeClock(time.Unix(100, 0))
			stops := findGambleStops(t, func(r [5]byte) bool {
				if mode == "loss" {
					return gamblePrize(1000, r) == 0
				}
				return r[1] == 14
			})
			rng := configureCriticalGamble(w, p, stops)
			bet := uint32(1000)
			if mode == "loss" {
				p.Char.Gold, bet = 2_000_000, 1_000_000
			} else {
				p.Char.Gold, w.gambleJackpot, w.gamblePool = maxCharacterGold, gambleJackpotMax, gamblePoolMax
			}
			p.Account.Name, p.Char.Name = "gamblepg", "GamblePG"
			delete(w.playersByCharacterUID, p.Char.UID)
			p.Char.UID = ""
			foreign := &model.Account{Name: "gambleforeign", PasswordHash: "hash", Chars: []model.Char{{
				Name: "ForeignPG", Score: &model.Score{Version: model.ScoreVersion}, Inv: [64]model.Item{{Index: 4011}},
			}}}
			for _, account := range []*model.Account{p.Account, foreign} {
				if err := st.CreateAccount(account); err != nil {
					t.Fatal(err)
				}
			}
			w.indexPlayerCharacter(p)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("PostgreSQL Gamble account admission failed")
			}
			retainedState := w.instanceStateSnapshot()
			if err := st.SaveCriticalInstanceState(retainedState); err != nil {
				t.Fatal(err)
			}
			gate, release := criticalGate(t)
			backend := &criticalHeldGamblePostgresStore{&criticalHeldPostgresStore{
				PostgresStore: st, entered: make(chan criticalWrite, 2), release: gate,
			}}
			reject := mode == "silver-ledger-rejection"
			if reject {
				backend.foreign = foreign.Chars[0].Inv[0]
			}
			q := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			before := accountStateSnapshot(p.Account)
			assertDurable := func(account *model.Account, state *model.InstanceStateSnapshot) {
				t.Helper()
				loaded, err := st.LoadAccount(p.Account.Name)
				if err != nil || loaded == nil || loaded.Chars[0].Gold != account.Chars[0].Gold || loaded.Chars[0].Inv != account.Chars[0].Inv {
					t.Fatalf("durable Gamble gold/items were partially committed or rolled back: %v", err)
				}
				pools, err := st.LoadInstanceState()
				if err != nil || pools == nil {
					t.Fatalf("durable Gamble pools were partially committed or rolled back: %v", err)
				}
				gotJSON, err := json.Marshal(pools)
				if err != nil {
					t.Fatal(err)
				}
				wantJSON, err := json.Marshal(state)
				if err != nil || !bytes.Equal(gotJSON, wantJSON) {
					t.Fatalf("durable Gamble aggregate differs from its JSON contract: got=%s want=%s error=%v", gotJSON, wantJSON, err)
				}
			}
			w.handle(command{s: p.Session, pkt: criticalGambleRequest(p, bet)})
			proposal := awaitCriticalWrite(t, backend.entered)
			wantKeys := []store.InstanceParticipant{{Channel: w.instanceRowChannel()}}
			if !reflect.DeepEqual(proposal.instanceKeys, wantKeys) {
				t.Fatalf("Gamble write must select the channel row: got=%v want=%v", proposal.instanceKeys, wantKeys)
			}
			if mode == "loss" && (proposal.accounts[0].Chars[0].Gold != 1_000_000 ||
				proposal.instances.GambleJackpot != 100_100) {
				t.Fatal("million-gold loss must debit the full wager and add 100,000 to the jackpot")
			}
			w.handle(command{s: p.Session, pkt: criticalGambleRequest(p, bet)})
			assertDurable(before, retainedState)
			release()
			result := awaitCriticalResult(t, q)
			if reject != store.IsWriteRejected(result.err) || (!reject && result.err != nil) {
				t.Fatalf("unexpected PostgreSQL Gamble outcome: %v", result.err)
			}
			if reject {
				assertDurable(before, retainedState)
			} else {
				assertDurable(proposal.accounts[0], proposal.instances)
			}
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Session.QueuedPacketsForTest() != 0 ||
				!w.criticalInstanceReserved() || !w.criticalPlayerReserved(p) || rng.next != 4 || len(backend.entered) != 0 {
				t.Fatal("database completion bypassed Gamble actor acknowledgement or rerolled")
			}
			discardCriticalDeferredDuplicates(w)
			w.applyCriticalCompletion(result)
			if reject {
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !reflect.DeepEqual(w.instanceStateSnapshot(), retainedState) {
					t.Fatal("certified Gamble rejection changed retained economic state")
				}
				assertCriticalPickupPacket(t, p, wire.FieldActionRejection("The Gamble bet could not be completed.", wire.RejectedGamble))
				if len(q.pending) != 0 || len(backend.entered) != 0 || rng.next != 4 {
					t.Fatal("certified Gamble rejection automatically replayed")
				}
				w.handle(command{s: p.Session, pkt: criticalGambleRequest(p, 1000)})
				proposal = awaitCriticalWrite(t, backend.entered)
				w.applyCriticalCompletion(awaitCriticalResult(t, q))
				assertDurable(proposal.accounts[0], proposal.instances)
			}
			if p.Char.Gold != proposal.accounts[0].Chars[0].Gold || p.Char.Inv != proposal.accounts[0].Chars[0].Inv ||
				w.gambleJackpot != proposal.instances.GambleJackpot || w.gamblePool != proposal.instances.GamblePool ||
				len(q.pending) != 0 || w.criticalInstanceReserved() || w.shuttingDown || fallback.saves != 0 ||
				p.Session.QueuedPacketsForTest() != 3 {
				t.Fatal("production Gamble did not settle one atomic account/pool proposal")
			}
		})
	}
}

func TestL6GamblePoolsBeforeAckPostgres(t *testing.T) {
	st := final3Database(t)
	w, p, _ := handlerTestWorld(t)
	w.clock = newFakeClock(time.Unix(120, 0))
	stops := findGambleStops(t, func(r [5]byte) bool { return gamblePrize(1000, r) == 0 })
	configureCriticalGamble(w, p, stops)
	p.Account.Name, p.Char.Name = "lot6reel", "Lot6Reel"
	w.unindexPlayerCharacter(p)
	p.Char.UID = ""
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	w.indexPlayerCharacter(p)
	claimCriticalTestPlayers(t, w, p)
	if err := st.SaveCriticalInstanceState(w.instanceStateSnapshot()); err != nil {
		t.Fatal(err)
	}
	q := newCriticalTestQueue(t, st, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	for _, kind := range []uint32{2, 1} {
		oldGold, jack, pool := p.Char.Gold, w.gambleJackpot, w.gamblePool
		bet := kind * 3000
		pkt := criticalGambleRequest(p, bet)
		pkt[12] = byte(kind)
		w.handle(command{s: p.Session, pkt: pkt})
		if len(q.pending) != 1 {
			t.Fatal("no pending wager")
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil || acc.Chars[0].Gold != oldGold-bet || p.Char.Gold != oldGold {
			t.Fatalf("gold before World acknowledgement %v", err)
		}
		state, err := st.LoadInstanceState()
		if err != nil || state.GambleJackpot != jack+bet/10 || state.GamblePool != pool+uint64(bet/100)*3 || w.gambleJackpot != jack || w.gamblePool != pool {
			t.Fatalf("pool before acknowledgement %v", err)
		}
		w.applyCriticalCompletion(result)
		if p.Char.Gold != acc.Chars[0].Gold || w.gamblePool != state.GamblePool || w.gambleJackpot != state.GambleJackpot || len(q.pending) != 0 || p.pendingGamble {
			t.Fatal("publication mismatch")
		}
	}
}
