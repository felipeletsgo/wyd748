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

func (s *criticalHeldGamblePostgresStore) SaveCriticalInstanceState(state *model.InstanceStateSnapshot, accounts ...*model.Account) error {
	s.attempts++
	s.entered <- criticalWrite{accounts: accountStateSnapshotsForTest(accounts), instances: state}
	<-s.release
	if s.attempts == 1 && s.foreign.Index != 0 {
		accounts[0].Chars[0].Inv[0] = s.foreign
	}
	return s.PostgresStore.SaveCriticalInstanceState(state, accounts...)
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
