package game

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestPvPPhysicalDeathSettlesWithPostgres(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, mode := range []string{"physical", "iron-spear"} {
		t.Run(mode, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			class := 0
			if mode == "iron-spear" {
				class = 3
			}
			w, killer, victim, clock := fixture.duel(class, 0)
			w.store, w.gameplay = pg, model.DefaultGameplayConfig()
			blocker := addPvPTestPlayer(w, 3, "OtherAccount", victim.X, victim.Y+30)
			killer.Char.CP, victim.Char.CP, victim.Char.Exp, victim.Char.Hold = 20, -10, 800_000, 7
			setPlayerCurHP(victim.Char, 1)
			wantHold := cloneCharacterState(victim.Char)
			addHeldExperienceDeathDebt(&wantHold)
			beforeGold := killer.Char.Gold

			var mob *Mob
			if mode == "iron-spear" {
				killer.Char.LearnedSkill = 0x40
				mob = &Mob{ID: 1000, X: victim.X, Y: victim.Y + 1, HP: 1, GenerIndex: -1,
					Def: testNPCDef(model.Score{MaxHP: 1000})}
				mob.Def.Gold = 11
				w.appendMobInstance(mob)
				w.registerMobSpatial(mob)
				killer.show(mob.ID)
				victim.show(mob.ID)
			}
			for _, p := range []*Player{killer, victim, blocker} {
				w.unindexPlayerCharacter(p)
				p.Char.UID = ""
				if err := pg.CreateAccount(p.Account); err != nil {
					t.Fatal(err)
				}
			}
			claimCriticalTestPlayers(t, w, killer, victim, blocker)
			gate, release := criticalGate(t)
			backend := &criticalHeldPostgresStore{PostgresStore: pg, entered: make(chan criticalWrite, 1), release: gate}
			queue := newCriticalTestQueue(t, backend, 1, 1)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)

			assertUnsettled := func() {
				t.Helper()
				if killer.Char.CP != 20 || killer.Char.Gold != beforeGold || victim.Char.CP != -10 ||
					victim.Char.Hold != 7 || playerCurHP(victim.Char) != 1 || !victim.DeadAt.IsZero() {
					t.Fatal("live state changed before the lethal write settled")
				}
				for _, p := range []*Player{killer, victim} {
					for _, pkt := range readPvPTestPackets(t, p) {
						switch wire.ParseHeader(pkt).Type {
						case wire.OpMessageWhisper, wire.OpCNFMobKill:
							t.Fatal("published a death before the lethal write settled")
						}
					}
				}
			}
			swing := func() {
				t.Helper()
				clock.Advance(time.Second)
				if mob == nil {
					pvpTestSwing(t, w, killer, victim)
					return
				}
				pvpTestFrame(t, w, killer, physicalAttackTwoPacket(0, victim.ID, victim.X, victim.Y, mob.ID))
			}
			if _, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{blocker.Account}},
				[]*Player{blocker}, func(criticalPersistenceResult) error { return nil }); err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, backend.entered)
			swing()
			assertUnsettled()
			if len(queue.pending) != 1 || w.criticalPlayerReserved(victim) ||
				(mob != nil && (mob.Dead || mob.HP != 1)) {
				t.Fatal("queue pressure retained part of the rejected attack")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))

			ctx := context.Background()
			if _, err := conn.Exec(ctx, "ALTER TABLE accounts ADD CONSTRAINT reject_pvp_victim CHECK (name_key <> 'targetaccount') NOT VALID"); err != nil {
				t.Fatal(err)
			}
			swing()
			proposal := awaitCriticalWrite(t, backend.entered)
			if len(proposal.accounts) != 2 || !w.criticalPlayerReserved(victim) {
				t.Fatal("lethal attack did not reserve both accounts in one write")
			}
			assertUnsettled()
			rejected := awaitCriticalResult(t, queue)
			if !store.IsWriteRejected(rejected.err) {
				t.Fatalf("expected certified PostgreSQL rejection, got %v", rejected.err)
			}
			w.applyCriticalCompletion(rejected)
			assertUnsettled()
			assertRejectedKeptOnline(t, w, queue, killer, victim)
			savedKiller, err := pg.LoadAccount(killer.Account.Name)
			if err != nil || savedKiller.Chars[0].CP != 20 || savedKiller.Chars[0].Gold != beforeGold {
				t.Fatalf("the rejected transaction changed the killer account: %v", err)
			}
			savedVictim, err := pg.LoadAccount(victim.Account.Name)
			if err != nil || savedVictim.Chars[0].Hold != 7 || playerCurHP(&savedVictim.Chars[0]) != 1 {
				t.Fatalf("the rejected transaction changed the victim account: %v", err)
			}
			if _, err := conn.Exec(ctx, "ALTER TABLE accounts DROP CONSTRAINT reject_pvp_victim"); err != nil {
				t.Fatal(err)
			}

			swing()
			awaitCriticalWrite(t, backend.entered)
			committed := awaitCriticalResult(t, queue)
			if committed.err != nil {
				t.Fatal(committed.err)
			}
			assertUnsettled()
			savedKiller, err = pg.LoadAccount(killer.Account.Name)
			if err != nil || savedKiller.Chars[0].CP != 17 ||
				(savedKiller.Chars[0].Gold > beforeGold) != (mob != nil) {
				t.Fatalf("incorrect durable killer state: %v", err)
			}
			savedVictim, err = pg.LoadAccount(victim.Account.Name)
			if err != nil || savedVictim.Chars[0].Hold != wantHold.Hold || savedVictim.Chars[0].CP != -9 ||
				playerCurHP(&savedVictim.Chars[0]) != 0 {
				t.Fatalf("incorrect durable victim state: %v", err)
			}
			w.applyCriticalCompletion(committed)
			if killer.Char.CP != 17 || victim.Char.CP != -9 || victim.Char.Hold != wantHold.Hold ||
				playerCurHP(victim.Char) != 0 || victim.DeadAt != clock.Now() ||
				(mob != nil && w.mobByID(mob.ID) != nil) {
				t.Fatal("acknowledgement failed to install the committed deaths and penalties")
			}
			countVictimDeaths := func(p *Player) int {
				t.Helper()
				count := 0
				for _, pkt := range readPvPTestPackets(t, p) {
					if wire.ParseHeader(pkt).Type == wire.OpCNFMobKill && binary.LittleEndian.Uint16(pkt[16:18]) == victim.ID {
						count++
					}
				}
				return count
			}
			if countVictimDeaths(killer) != 1 || countVictimDeaths(victim) != 1 {
				t.Fatal("committed PvP death did not publish exactly once")
			}
			swing()
			if len(queue.pending) != 0 || countVictimDeaths(victim) != 0 || victim.Char.Hold != wantHold.Hold {
				t.Fatal("repeated attack charged or announced the same death")
			}
		})
	}
}
