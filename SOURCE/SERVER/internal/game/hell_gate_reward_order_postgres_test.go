package game

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestDeferredHellGatePostgresPreservesRecipientOrderAfterRejection(t *testing.T) {
	backend, conn := newIsolatedAccountStoreWithConn(t)
	ctx := context.Background()
	first, _ := networkedTestPlayer(1, "AuditFirst", 2100, 2100)
	second, _ := networkedTestPlayer(2, "AuditSecond", 2101, 2100)
	third, _ := networkedTestPlayer(3, "AuditThird", 2102, 2100)
	w := worldWithNetworkedPlayers(first, second, third)
	clock := newFakeClock(time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC))
	w.clock, w.store = clock, backend
	queue := newCriticalTestQueue(t, backend, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	players := []*Player{first, second, third}
	for _, p := range players {
		w.unindexPlayerCharacter(p)
		p.Char.UID = ""
		if err := backend.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		claimCriticalTestPlayers(t, w, p)
	}
	claims := []model.HellGateRewardClaim{
		{CharacterUID: first.Char.UID, EXP: 100},
		{CharacterUID: second.Char.UID, EXP: 200},
		{CharacterUID: third.Char.UID, EXP: 300},
		{CharacterUID: first.Char.UID, EXP: 400},
	}
	w.hellGateRewards = slices.Clone(claims)
	if err := backend.SaveCriticalInstanceRows(&model.InstanceStateSnapshot{Version: model.InstanceStateVersion, HellGateRewards: claims},
		[]store.InstanceParticipant{{Channel: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts ADD CONSTRAINT audit_hold_first_reward
		CHECK (name_key <> 'auditfirstaccount' OR (payload #>> '{chars,0,exp}')::bigint = 0)`); err != nil {
		t.Fatal(err)
	}
	step := func() error {
		t.Helper()
		if err := w.deliverDeferredHellGateExperience(clock.Now()); err != nil {
			t.Fatal(err)
		}
		result := awaitCriticalResult(t, queue)
		w.applyCriticalCompletion(result)
		if w.shuttingDown {
			t.Fatal("known settlement result entered maintenance")
		}
		return result.err
	}
	check := func(wantExp [3]uint32, pending ...model.HellGateRewardClaim) {
		t.Helper()
		state, err := backend.LoadInstanceState()
		if err != nil || state == nil || !slices.Equal(w.hellGateRewards, pending) || !slices.Equal(state.HellGateRewards, pending) {
			t.Fatalf("wrong claim order: live=%+v persisted=%+v expected=%+v error=%v", w.hellGateRewards, state, pending, err)
		}
		for i, p := range players {
			saved, err := backend.LoadAccount(p.Account.Name)
			if err != nil || saved == nil || saved.Chars[0].Exp != wantExp[i] || p.Char.Exp != wantExp[i] {
				t.Fatalf("recipient %d experience=%d, want %d (database: %+v)", i+1, p.Char.Exp, wantExp[i], err)
			}
		}
	}
	var pgerr *pgconn.PgError
	if err := step(); !store.IsWriteRejected(err) || !errors.As(err, &pgerr) || pgerr.ConstraintName != "audit_hold_first_reward" {
		t.Fatalf("expected certified refusal for first recipient: %v", err)
	}
	check([3]uint32{}, claims...)
	if err := step(); err != nil {
		t.Fatal(err)
	}
	check([3]uint32{0, 200, 0}, claims[0], claims[2], claims[3])
	clock.Advance(time.Second)
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts DROP CONSTRAINT audit_hold_first_reward`); err != nil {
		t.Fatal(err)
	}
	if err := step(); err != nil {
		t.Fatal(err)
	}
	check([3]uint32{0, 200, 300}, claims[0], claims[3])
	if err := step(); err != nil {
		t.Fatal(err)
	}
	check([3]uint32{100, 200, 300}, claims[3])
	if err := step(); err != nil {
		t.Fatal(err)
	}
	check([3]uint32{500, 200, 300})
	if err := w.deliverDeferredHellGateExperience(clock.Now()); err != nil || len(queue.pending) != 0 {
		t.Fatalf("empty queue resubmitted a reward: %v", err)
	}
}

type hellGateLostReceiptStore struct {
	*store.PostgresStore
}

var errHellGateLostReceipt = errors.New("Hell Gate commit acknowledgement lost")

func (s hellGateLostReceiptStore) SaveCriticalInstanceRows(state *model.InstanceStateSnapshot, keys []store.InstanceParticipant, accounts ...*model.Account) error {
	if err := s.PostgresStore.SaveCriticalInstanceRows(state, keys, accounts...); err != nil {
		return err
	}
	return errHellGateLostReceipt
}

func TestDeferredHellGatePostgresRestoresUnpaidClaimsAfterLostReceipt(t *testing.T) {
	backend := newIsolatedAccountStore(t)
	first, _ := networkedTestPlayer(1, "LostReceiptFirst", 2100, 2100)
	second, _ := networkedTestPlayer(2, "LostReceiptSecond", 2101, 2100)
	clock := newFakeClock(time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC))
	w := worldWithNetworkedPlayers(first, second)
	w.clock, w.store = clock, backend
	for _, p := range []*Player{first, second} {
		w.unindexPlayerCharacter(p)
		p.Char.UID = ""
		if err := backend.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		claimCriticalTestPlayers(t, w, p)
	}
	claims := []model.HellGateRewardClaim{
		{CharacterUID: first.Char.UID, EXP: 100},
		{CharacterUID: second.Char.UID, EXP: 200},
	}
	w.hellGateRewards = slices.Clone(claims)
	if err := backend.SaveCriticalInstanceRows(&model.InstanceStateSnapshot{Version: model.InstanceStateVersion, HellGateRewards: claims},
		[]store.InstanceParticipant{{Channel: 1}}); err != nil {
		t.Fatal(err)
	}
	queue := newCriticalTestQueue(t, hellGateLostReceiptStore{backend}, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.criticalAccountContainment = true
	if err := w.deliverDeferredHellGateExperience(clock.Now()); err != nil {
		t.Fatal(err)
	}
	result := awaitCriticalResult(t, queue)
	if !errors.Is(result.err, errHellGateLostReceipt) {
		t.Fatalf("expected lost acknowledgement after commit: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	if w.shuttingDown || !w.criticalInstanceRuntimeReserved("") || len(w.criticalQuarantine) != 1 ||
		!slices.Equal(w.hellGateRewards, claims) || first.Char.Exp != 0 || second.Char.Exp != 0 {
		t.Fatalf("incorrect containment: shutdown=%t rowReserved=%t quarantine=%d claims=%+v exp=%d,%d",
			w.shuttingDown, w.criticalInstanceRuntimeReserved(""), len(w.criticalQuarantine), w.hellGateRewards, first.Char.Exp, second.Char.Exp)
	}
	clock.Advance(time.Second)
	if err := w.deliverDeferredHellGateExperience(clock.Now()); err != nil || len(queue.pending) != 1 {
		t.Fatalf("quarantined shared row accepted another write: %v", err)
	}
	load := func(p *Player, want uint32) *model.Account {
		t.Helper()
		account, err := backend.LoadAccount(p.Account.Name)
		if err != nil || account == nil || account.Chars[0].Exp != want {
			t.Fatalf("expected durable %d experience for %s: %v", want, p.Account.Name, err)
		}
		return account
	}
	load(first, 100)
	restoredPlayer, _ := networkedTestPlayer(second.ID, second.Char.Name, second.X, second.Y)
	restoredPlayer.Account = load(second, 0)
	restoredPlayer.Char = &restoredPlayer.Account.Chars[0]
	restored := worldWithNetworkedPlayers(restoredPlayer)
	restored.clock, restored.store = clock, backend
	claimCriticalTestPlayers(t, restored, restoredPlayer)
	if err := restored.restoreInstanceState(); err != nil || !slices.Equal(restored.hellGateRewards, claims[1:]) {
		t.Fatalf("restore did not retain only the unpaid claim: %+v, %v", restored.hellGateRewards, err)
	}
	restoredQueue := newCriticalTestQueue(t, backend, 1, 2)
	restored.criticalWrites = newCriticalPersistenceOwner(restoredQueue)
	if err := restored.deliverDeferredHellGateExperience(clock.Now()); err != nil {
		t.Fatal(err)
	}
	result = awaitCriticalResult(t, restoredQueue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	restored.applyCriticalCompletion(result)
	load(first, 100)
	load(second, 200)
	state, err := backend.LoadInstanceState()
	if err != nil || state == nil || len(state.HellGateRewards) != 0 || len(restored.hellGateRewards) != 0 || restoredPlayer.Char.Exp != 200 {
		t.Fatalf("restored settlement did not clear the unpaid claim: %+v, %v", state, err)
	}
}
