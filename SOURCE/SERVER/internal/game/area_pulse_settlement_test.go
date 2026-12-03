package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestAreaPulseSettlesMobRewardsAndPvPDamageTogether(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, aura := range []struct {
		name  string
		class int
		kind  byte
	}{
		{name: "lightning storm", class: 1, kind: 22},
		{name: "elemental stream", class: 2, kind: 23},
	} {
		t.Run(aura.name, func(t *testing.T) {
			for _, scenario := range []struct {
				name       string
				mobDies    bool
				playerDies bool
			}{
				{name: "both survive"},
				{name: "mob dies", mobDies: true},
				{name: "both die", mobDies: true, playerDies: true},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					w, caster, target, clock := fixture.duel(aura.class, 0)
					w.gameplay = model.DefaultGameplayConfig()
					caster.Char.Affects[0] = model.Affect{Type: aura.kind, Value: 500, Level: 255,
						ExpiresAt: clock.Now().Add(time.Minute), NextTick: clock.Now()}
					if scenario.playerDies {
						target.Char.CP = -1
						setPlayerCurHP(target.Char, 1)
					}
					mob := &Mob{ID: 1000, X: caster.X, Y: caster.Y + 1, HP: 1_000_000, GenerIndex: -1,
						Def: testNPCDef(model.Score{MaxHP: 1_000_000})}
					mob.Def.Gold = 11
					if scenario.mobDies {
						mob.HP = 1
					}
					w.appendMobInstance(mob)
					w.registerMobSpatial(mob)
					caster.show(mob.ID)
					claimCriticalTestPlayers(t, w, caster, target)
					gate, release := criticalGate(t)
					backend := &criticalTestStore{entered: make(chan criticalWrite, 3), release: gate}
					q := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 4)
					t.Cleanup(release)
					w.criticalWrites = newCriticalPersistenceOwner(q)
					oldGold, beforeHP := caster.Char.Gold, playerCurHP(target.Char)
					beforeCasterCP, beforeTargetCP := caster.Char.CP, target.Char.CP

					w.tickPlayerAffects(clock.Now())

					if target.LastAttackerID != caster.ID ||
						(playerCurHP(target.Char) == beforeHP) != scenario.playerDies {
						t.Fatal("pulse skipped its eligible PvP target")
					}
					if playerCurHP(target.Char) == 0 || !target.DeadAt.IsZero() {
						t.Fatal("pulse installed an unacknowledged PvP death")
					}
					if caster.Char.Gold != oldGold || caster.Char.CP != beforeCasterCP || target.Char.CP != beforeTargetCP {
						t.Fatal("pulse published an unacknowledged reward or penalty")
					}
					if !scenario.mobDies {
						if mob.Dead || mob.HP >= 1_000_000 || w.criticalPlayerWriteReserved(caster) {
							t.Fatal("nonlethal pulse did not resolve locally")
						}
						return
					}
					proposal := awaitCriticalWrite(t, backend.entered)
					wantAccounts := 1
					if scenario.playerDies {
						wantAccounts = 2
					}
					if len(proposal.accounts) != wantAccounts || !mob.Dead || !w.criticalPlayerWriteReserved(caster) {
						t.Fatal("pending settlement did not hold all pulse rewards and penalties")
					}
					release()
					w.applyCriticalCompletion(awaitCriticalResult(t, q))
					if caster.Char.Gold <= oldGold || w.mobByID(mob.ID) != nil || w.shuttingDown {
						t.Fatal("settlement did not grant the mob reward exactly once")
					}
					if scenario.playerDies && (caster.Char.CP != model.ClampCP(int(beforeCasterCP)+nativeCPKillDelta(beforeTargetCP)) ||
						target.Char.CP != beforeTargetCP+1 || playerCurHP(target.Char) != 0 || target.DeadAt.IsZero()) {
						t.Fatal("settlement lost the accepted PvP penalty")
					}
					afterGold, afterHP := caster.Char.Gold, playerCurHP(target.Char)
					w.tickPlayerAffects(clock.Now())
					if caster.Char.Gold != afterGold || playerCurHP(target.Char) != afterHP ||
						w.criticalPlayerWriteReserved(caster) {
						t.Fatal("pulse resolved more than once")
					}
				})
			}
		})
	}
}

func TestAreaPulsePostgresCommitsRewardsAndPenaltiesTogether(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, outcome := range []string{"commit", "reject victim write"} {
		t.Run(outcome, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			w, caster, target, clock := fixture.duel(1, 0)
			w.store, w.gameplay = pg, model.DefaultGameplayConfig()
			caster.Char.Affects[0] = model.Affect{Type: 22, Value: 500, Level: 255,
				ExpiresAt: clock.Now().Add(time.Minute), NextTick: clock.Now()}
			target.Char.CP = -1
			setPlayerCurHP(target.Char, 1)
			for _, player := range []*Player{caster, target} {
				w.unindexPlayerCharacter(player)
				player.Char.UID = ""
				if err := pg.CreateAccount(player.Account); err != nil {
					t.Fatal(err)
				}
			}
			reject := outcome == "reject victim write"
			if reject {
				if _, err := conn.Exec(context.Background(), `ALTER TABLE accounts
					ADD CONSTRAINT reject_pulse_victim CHECK (name_key <> 'targetaccount') NOT VALID`); err != nil {
					t.Fatal(err)
				}
			}
			mob := &Mob{ID: 1000, X: caster.X, Y: caster.Y + 1, HP: 1, GenerIndex: -1,
				Def: testNPCDef(model.Score{MaxHP: 1000})}
			mob.Def.Gold = 11
			w.appendMobInstance(mob)
			w.registerMobSpatial(mob)
			claimCriticalTestPlayers(t, w, caster, target)
			gate, release := criticalGate(t)
			backend := &criticalHeldPostgresStore{PostgresStore: pg, release: gate, entered: make(chan criticalWrite, 1)}
			q := newCriticalTestQueue(t, backend, 1, 4)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			oldGold, oldCasterCP, oldVictimCP := caster.Char.Gold, caster.Char.CP, target.Char.CP

			w.tickPlayerAffects(clock.Now())
			proposal := awaitCriticalWrite(t, backend.entered)
			if len(proposal.accounts) != 2 || !w.criticalPlayerWriteReserved(target) ||
				playerCurHP(target.Char) != 1 || !target.DeadAt.IsZero() {
				t.Fatal("mixed lethal results did not share one write")
			}
			release()
			result := awaitCriticalResult(t, q)
			if (result.err != nil) != reject || reject && !store.IsWriteRejected(result.err) {
				t.Fatalf("unexpected PostgreSQL outcome: %v", result.err)
			}
			savedCaster, err := pg.LoadAccount(caster.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			savedVictim, err := pg.LoadAccount(target.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			durableCaster, durableVictim := &savedCaster.Chars[0], &savedVictim.Chars[0]
			wantCasterCP, wantVictimCP := oldCasterCP, oldVictimCP
			if !reject {
				wantCasterCP = model.ClampCP(int(oldCasterCP) + nativeCPKillDelta(oldVictimCP))
				wantVictimCP++
			}
			if (durableCaster.Gold > oldGold) == reject ||
				durableCaster.CP != wantCasterCP || durableVictim.CP != wantVictimCP ||
				(playerCurHP(durableVictim) == 0) == reject {
				t.Fatal("PostgreSQL split the mob reward, player death, and PvP penalties")
			}
			if caster.Char.Gold != oldGold || caster.Char.CP != oldCasterCP || target.Char.CP != oldVictimCP {
				t.Fatal("actor installed state before receiving the acknowledgement")
			}

			w.applyCriticalCompletion(result)

			if caster.Char.Gold != durableCaster.Gold || caster.Char.CP != wantCasterCP ||
				target.Char.CP != wantVictimCP || mob.Dead == reject ||
				playerCurHP(target.Char) != playerCurHP(durableVictim) || target.DeadAt.IsZero() != reject ||
				w.criticalPlayerWriteReserved(caster) || w.criticalPlayerWriteReserved(target) || w.shuttingDown {
				t.Fatal("actor did not settle the certified PostgreSQL outcome")
			}
		})
	}
}
