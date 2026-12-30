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

func TestAreaRenewalPreservesDuePulseAndCriticalSettlement(t *testing.T) {
	w, caster, _, clock := newPvPCatalogFixture(t).duel(2, 0)
	w.gameplay = model.DefaultGameplayConfig()
	caster.PKMode = false
	now := clock.Now()
	old := model.Affect{Type: 23, ClientType: 23, Value: 23, Level: 17,
		ExpiresAt: now.Add(8 * time.Second), NextTick: now.Add(-2 * time.Second)}
	caster.Char.Affects[0] = old
	for _, mob := range []*Mob{
		{ID: 1000, X: caster.X, Y: caster.Y + 1, HP: 1, GenerIndex: -1, Def: testNPCDef(model.Score{MaxHP: 1})},
		{ID: 1001, X: caster.X, Y: caster.Y + 2, HP: 1000, GenerIndex: -1, Def: testNPCDef(model.Score{MaxHP: 1000})},
	} {
		mob.Def.Gold = 11
		w.appendMobInstance(mob)
		w.registerMobSpatial(mob)
		caster.show(mob.ID)
	}
	survivor := w.mobByID(1001)
	claimCriticalTestPlayers(t, w, caster)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
	q := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	const skillID = 54
	skill := w.skills[skillID]
	mastery := pvpSkillMastery(caster.Char, skill)
	_, value, _ := skillAffect(skill)
	initialMP, initialGold := playerCurMP(caster.Char), caster.Char.Gold

	if pvpTestCast(t, w, caster, caster, skillID) {
		t.Fatal("renewal started cooldown while the due pulse held a critical write")
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	old.NextTick = now.Add(6 * time.Second)
	wantHP := uint32(1000 - old.Level - old.Value)
	if caster.Char.Affects[0] != old || survivor.HP != wantHP || len(proposal.accounts) != 1 ||
		playerCurMP(caster.Char) != initialMP || caster.Char.Gold != initialGold {
		t.Fatalf("due pulse before acknowledgement: effect=%+v HP=%d writes=%d MP=%d gold=%d",
			caster.Char.Affects[0], survivor.HP, len(proposal.accounts), playerCurMP(caster.Char), caster.Char.Gold)
	}
	clock.Advance(minimumSkillInterval)
	if pvpTestCast(t, w, caster, caster, skillID) || playerCurMP(caster.Char) != initialMP ||
		len(w.criticalDeferred[caster.Session]) != 1 {
		t.Fatal("renewal did not wait for settlement with its mana intact")
	}
	mana := uint32(skillManaCost(skill, mastery, int(effectiveScore(caster.Char).SaveMana)))
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	grantedGold := caster.Char.Gold
	if grantedGold <= initialGold || w.mobByID(1000) != nil || w.criticalPlayerWriteReserved(caster) {
		t.Fatal("acknowledgement did not settle the lethal pulse")
	}
	if caster.SkillReady[skillID] != clock.Now().Add(skillCooldownDuration(skill)) ||
		playerCurMP(caster.Char) != initialMP-mana || len(w.criticalDeferred[caster.Session]) != 0 {
		t.Fatalf("deferred renewal after acknowledgement: cooldown=%v MP=%d (want %d) queued=%d",
			caster.SkillReady[skillID], playerCurMP(caster.Char), initialMP-mana, len(w.criticalDeferred[caster.Session]))
	}
	if renewed := caster.Char.Affects[0]; renewed.NextTick != old.NextTick ||
		renewed.Type != old.Type || renewed.Level != mastery || renewed.Value != value {
		t.Fatalf("renewed effect changed phase or lost the new potency: %+v", renewed)
	}
	w.tickPlayerAffects(clock.Now())
	if survivor.HP != wantHP || caster.Char.Gold != grantedGold {
		t.Fatal("renewal replayed the previous pulse")
	}
	clock.Advance(old.NextTick.Sub(clock.Now()))
	w.tickPlayerAffects(clock.Now())
	if survivor.HP != wantHP-uint32(mastery+value) || caster.Char.Gold != grantedGold {
		t.Fatal("next pulse did not apply the new potency at the original phase")
	}
}

func TestPeriodicRenewalMatchesTickOrder(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, aura := range []struct {
		name  string
		skill int
		kind  byte
	}{
		{name: "aura of life", skill: 5, kind: 17},
		{name: "lightning storm", skill: 37, kind: 22},
		{name: "elemental stream", skill: 54, kind: 23},
	} {
		t.Run(aura.name, func(t *testing.T) {
			type pulseState struct {
				playerHP, mobHP uint32
				nextTick        time.Time
			}
			var tickFirst pulseState
			for _, castFirst := range []bool{false, true} {
				w, caster, _, clock := fixture.duel(aura.skill/24, 0)
				caster.PKMode = false
				now := clock.Now()
				caster.Char.Affects[0] = model.Affect{Type: aura.kind, ClientType: aura.kind, Value: 4, Level: 10,
					ExpiresAt: now.Add(8 * time.Second), NextTick: now}
				initialHP := playerMaxHP(caster.Char) / 2
				setPlayerCurHP(caster.Char, initialHP)
				const maxMobHP = 1_000_000
				mob := &Mob{ID: 1000, X: caster.X, Y: caster.Y + 1, HP: maxMobHP, GenerIndex: -1,
					Def: testNPCDef(model.Score{MaxHP: maxMobHP})}
				w.appendMobInstance(mob)
				w.registerMobSpatial(mob)
				caster.show(mob.ID)

				if !castFirst {
					w.tickPlayerAffects(now)
				}
				if !pvpTestCast(t, w, caster, caster, aura.skill) {
					t.Fatalf("renewal was rejected with cast-first=%v", castFirst)
				}
				w.tickPlayerAffects(now)
				state := pulseState{playerCurHP(caster.Char), mob.HP, caster.Char.Affects[0].NextTick}
				if state.nextTick != now.Add(8*time.Second) {
					t.Fatalf("renewal changed the next deadline: %v", state.nextTick)
				}
				if castFirst {
					if state != tickFirst {
						t.Fatalf("cast before tick produced %+v, tick before cast produced %+v", state, tickFirst)
					}
					continue
				}
				if aura.kind == 17 && (state.playerHP != initialHP+9 || state.mobHP != maxMobHP) ||
					aura.kind == 22 && (state.playerHP != initialHP || state.mobHP >= maxMobHP) ||
					aura.kind == 23 && (state.playerHP != initialHP || state.mobHP != maxMobHP-14) {
					t.Fatalf("tick before cast applied the wrong old pulse: %+v", state)
				}
				tickFirst = state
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
