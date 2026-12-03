package game

import (
	"context"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestPeriodicKillSettlementExceedsSingleWriteCapacity(t *testing.T) {
	const playerCount = criticalPersistenceMaxAccounts + 2
	players := make([]*Player, playerCount)
	for i := range players {
		players[i], _ = networkedTestPlayer(uint16(i+1), fmt.Sprintf("PoisonOwner%d", i), 2100, 2100)
	}
	w := worldWithNetworkedPlayers(players...)
	w.rng = fixedRNG{value: 0}
	w.gameplay = model.DefaultGameplayConfig()
	w.clock = newFakeClock(time.Unix(1_800_000_000, 0))
	now := w.now()
	party := &Party{Members: players[:2]}
	players[0].Party, players[1].Party = party, party
	claimCriticalTestPlayers(t, w, players...)
	mobs := make([]*Mob, len(players))
	for i, player := range players {
		mobs[i] = addFinalPoisonTickMob(w, player, uint16(1400+i), now)
	}
	backend := &criticalBatchTestStore{&criticalTestStore{entered: make(chan criticalWrite, playerCount)}}
	queue := newCriticalTestQueue(t, backend, 2, playerCount)
	w.criticalWrites = newCriticalPersistenceOwner(queue)

	w.tickMobAffects(now, 0, 1)

	const wantWrites = playerCount - 1 // The first two mob deaths share a party.
	if got := len(queue.pending); got != wantWrites {
		t.Fatalf("queued %d reward groups, want %d", got, wantWrites)
	}
	partyWrites := 0
	for range wantWrites {
		proposal := awaitCriticalWrite(t, backend.entered)
		if len(proposal.accounts) == 2 {
			partyWrites++
			for _, account := range proposal.accounts {
				if account.Name != players[0].Account.Name && account.Name != players[1].Account.Name {
					t.Fatalf("unrelated account in party transaction: %s", account.Name)
				}
			}
		} else if len(proposal.accounts) != 1 {
			t.Fatalf("unexpected transaction size: %d", len(proposal.accounts))
		}
	}
	if partyWrites != 1 {
		t.Fatalf("party reward transactions = %d, want 1", partyWrites)
	}
	awaitReadyCriticalResults(t, queue, wantWrites)
	w.processCriticalCompletions(wantWrites)
	for i, player := range players {
		if !mobs[i].Dead || w.mobsByID[mobs[i].ID] != nil || player.Char.Exp == 0 {
			t.Fatalf("kill %d did not settle and award XP", i)
		}
	}
	if players[0].Char.Exp != players[1].Char.Exp || players[0].Char.Exp <= players[2].Char.Exp {
		t.Fatal("both party members must receive rewards for the two party deaths")
	}
}

func TestPeriodicKillSettlementPostgresRetriesRejectedFinalTick(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	players := make([]*Player, 3)
	for i, name := range []string{"RetryOwner", "RejectMember", "SoloOwner"} {
		players[i], _ = networkedTestPlayer(uint16(i+1), name, 2100, 2100)
		players[i].Char.UID = ""
		if err := pg.CreateAccount(players[i].Account); err != nil {
			t.Fatal(err)
		}
	}
	owner, member, solo := players[0], players[1], players[2]
	w := worldWithNetworkedPlayers(players...)
	w.store, w.rng, w.gameplay = pg, fixedRNG{value: 0}, model.DefaultGameplayConfig()
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	party := &Party{Members: players[:2]}
	owner.Party, member.Party = party, party
	claimCriticalTestPlayers(t, w, players...)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts ADD CONSTRAINT reject_periodic_member
		CHECK (name_key <> 'rejectmemberaccount') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	partyMob := addFinalPoisonTickMob(w, owner, 1400, clock.Now())
	soloMob := addFinalPoisonTickMob(w, solo, 1401, clock.Now())
	finalTick := partyMob.Affects[0]
	queue := newCriticalTestQueue(t, pg, 2, 4)
	w.criticalWrites = newCriticalPersistenceOwner(queue)

	w.tickMobAffects(clock.Now(), 0, 1)
	if !partyMob.Dead || !soloMob.Dead || len(queue.pending) != 2 {
		t.Fatal("expected separate pending deaths for the party and solo player")
	}
	rejections := 0
	for range 2 {
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			if !store.IsWriteRejected(result.err) {
				t.Fatalf("unexpected outcome: %v", result.err)
			}
			rejections++
		}
		w.applyCriticalCompletion(result)
	}
	if rejections != 1 || partyMob.Dead || partyMob.HP != 100 || partyMob.Affects[0] != finalTick ||
		!soloMob.Dead || w.mobByID(soloMob.ID) != nil || w.shuttingDown {
		t.Fatal("rejection changed a different group or consumed the final poison tick")
	}
	for _, player := range players {
		account, err := pg.LoadAccount(player.Account.Name)
		if err != nil {
			t.Fatal(err)
		}
		if got := account.Chars[0].Exp; got != player.Char.Exp || (got > 0) != (player == solo) {
			t.Fatalf("unexpected XP for %s after rejection: database=%d live=%d", player.Char.Name, got, player.Char.Exp)
		}
	}
	oldSoloExp := solo.Char.Exp
	if _, err := conn.Exec(ctx, `ALTER TABLE accounts DROP CONSTRAINT reject_periodic_member`); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)
	w.tickMobAffects(clock.Now(), 0, 1)
	if partyMob.Dead || len(queue.pending) != 0 {
		t.Fatal("rejected mob retried before the next poison interval")
	}
	clock.Advance(7 * time.Second)
	w.tickMobAffects(clock.Now(), 0, 1)
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	w.tickMobAffects(clock.Now(), 0, 1)
	if !partyMob.Dead || w.mobByID(partyMob.ID) != nil || len(queue.pending) != 0 ||
		owner.Char.Exp == 0 || owner.Char.Exp != member.Char.Exp || solo.Char.Exp != oldSoloExp {
		t.Fatal("expired final tick did not settle exactly once on retry")
	}
}

func addFinalPoisonTickMob(w *World, owner *Player, id uint16, at time.Time) *Mob {
	mob := &Mob{ID: id, X: owner.X + 1, Y: owner.Y, HP: 100, GenerIndex: -1,
		Def: &model.NPCDef{Name: "Poison target", Tipo: model.TipoMonstro, ExpReward: 100,
			Score: testScore(model.Score{Level: 10, MaxHP: 100, CurHP: 100})}}
	mob.Affects[0] = model.Affect{Type: 20, Value: 100, OwnerID: owner.ID,
		OwnerCharacterUID: owner.Char.UID, ExpiresAt: at, NextTick: at, FinalTickAtExpiry: true}
	w.appendMobInstance(mob)
	w.registerMobSpatial(mob)
	w.activeMobs[id] = mob
	return mob
}
