package game

import (
	"context"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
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
	settleWrites(w)
	w.registerMobSpatial(mob)
	settleWrites(w)
	w.activeMobs[id] = mob
	return mob
}

func TestPoisonFinalPulsePublishesPersonalKillConfirmationAfterAck(t *testing.T) {
	for _, reject := range []bool{false, true} {
		name := "commit"
		if reject {
			name = "rejection"
		}
		t.Run(name, func(t *testing.T) {
			owner, _ := networkedTestPlayer(1, "PulseOwner", 2175, 2100)
			member, _ := networkedTestPlayer(2, "PulseMember", 2174, 2100)
			dead, _ := networkedTestPlayer(3, "DeadMember", 2174, 2101)
			otherSector, _ := networkedTestPlayer(4, "AcrossSector", 2176, 2101)
			private, _ := networkedTestPlayer(5, "PrivateMember", 2174, 2099)
			laterCaster, _ := networkedTestPlayer(6, "LaterCaster", 2175, 2099)
			players := []*Player{owner, member, dead, otherSector, private, laterCaster}
			party := &Party{Members: players[:5]}
			for _, p := range party.Members {
				p.Party = party
			}
			setPlayerCurHP(dead.Char, 0)
			w := worldWithNetworkedPlayers(players...)
			w.clock = newFakeClock(time.Unix(1_800_000_000, 0))
			w.rng, w.gameplay = fixedRNG{}, model.DefaultGameplayConfig()
			w.itemInstances = map[string]*ItemInstance{
				"other-room": {RuntimeID: "other-room", State: "combat", MemberIDs: []uint16{private.ID}},
			}
			w.rebuildPlayerInstanceIndex()
			claimCriticalTestPlayers(t, w, players...)
			mob := addFinalPoisonTickMob(w, owner, 1400, w.now())
			before := make(map[*Player]uint32, len(players))
			for _, p := range players {
				p.Char.Exp = uint32(p.ID) * 10
				p.show(mob.ID)
				before[p] = p.Char.Exp
			}
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			if reject {
				backend.failure = criticalCertifiedRejection(t)
			}
			queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.applySkillMobEffects(laterCaster, mob, model.SkillDef{Index: 40, AffectType: 20, AffectValue: 1}, 1)
			w.tickMobAffects(w.now(), 0, 1)
			proposal := awaitCriticalWrite(t, backend.entered)
			if len(proposal.accounts) != 2 {
				t.Fatalf("reward proposal contains %d accounts, want 2", len(proposal.accounts))
			}
			proposed := make(map[string]uint32, len(proposal.accounts))
			for _, account := range proposal.accounts {
				proposed[account.Name] = account.Chars[0].Exp
			}
			for _, p := range []*Player{owner, member} {
				if proposed[p.Account.Name] <= before[p] {
					t.Fatalf("missing EXP credit for %s", p.Char.Name)
				}
			}
			checkFrames := func(acknowledged bool) {
				t.Helper()
				for _, p := range players {
					exp := before[p]
					paid := acknowledged && !reject && (p == owner || p == member)
					if paid {
						exp = proposed[p.Account.Name]
					}
					if p.Char.Exp != exp {
						t.Fatalf("%s has EXP %d, want %d", p.Char.Name, p.Char.Exp, exp)
					}
					var deaths, balances int
					for _, packet := range readPvPTestPackets(t, p) {
						header := wire.ParseHeader(packet)
						switch header.Type {
						case wire.OpCNFMobKill:
							deaths++
							if len(packet) != 24 || binary.LittleEndian.Uint16(packet[16:18]) != mob.ID ||
								binary.LittleEndian.Uint16(packet[18:20]) != owner.ID || binary.LittleEndian.Uint32(packet[20:24]) != exp {
								t.Fatalf("wrong personal kill confirmation for %s: %x", p.Char.Name, packet)
							}
						case wire.OpUpdateEtc:
							balances++
							if header.ID != p.ID {
								t.Fatalf("wrong balance recipient: got %d, want %d", header.ID, p.ID)
							}
						}
					}
					if (deaths == 1) != (acknowledged && !reject && p != private) || deaths > 1 || (balances == 1) != paid || balances > 1 {
						t.Fatalf("%s: confirmations=%d balance frames=%d after acknowledgement=%t", p.Char.Name, deaths, balances, acknowledged)
					}
				}
			}
			checkFrames(false)
			release()
			awaitReadyCriticalResults(t, queue, 1)
			checkFrames(false)
			w.processCriticalCompletions(1)
			checkFrames(true)
		})
	}
}
