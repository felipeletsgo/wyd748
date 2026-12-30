package game

import (
	"context"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestLethalBossHitsSkipLiveReactions(t *testing.T) {
	for _, attack := range []string{"physical", "iron-spear", "skill-batch"} {
		for _, reject := range []bool{false, true} {
			outcome := "commit"
			if reject {
				outcome = "reject"
			}
			t.Run(attack+"/"+outcome, func(t *testing.T) {
				testLethalBossHit(t, attack, reject, nil)
			})
		}
	}
}

func TestLethalBossSkillBatchWithPostgres(t *testing.T) {
	for _, reject := range []bool{false, true} {
		outcome := "commit"
		if reject {
			outcome = "reject"
		}
		t.Run(outcome, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			testLethalBossHit(t, "skill-batch", reject, func(p *Player) *store.PostgresStore {
				p.Char.UID = ""
				if err := pg.CreateAccount(p.Account); err != nil {
					t.Fatal(err)
				}
				if reject {
					_, err := conn.Exec(context.Background(), `ALTER TABLE accounts
						ADD CONSTRAINT reject_lethal_reward CHECK (false) NOT VALID`)
					if err != nil {
						t.Fatal(err)
					}
				}
				return pg
			})
		})
	}
}

func TestBossGuardCastWaitsForKillSettlement(t *testing.T) {
	for _, outcome := range []string{"commit", "reject", "dead-without-kill"} {
		t.Run(outcome, func(t *testing.T) {
			w, player, mob, _ := killRewardTestWorld(t, nil)
			config := testBossConfig()
			config.Skills = nil
			config.Phases[0].ShieldPercent = 50
			profile, err := compileBossProfile(config)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.RegisterBoss(mob.ID, profile); err != nil {
				t.Fatal(err)
			}
			boss := w.bossFor(mob.ID)
			w.npcs = []model.NPCDef{*bossTestNPC("Skeleton", 100)}
			mob.HP = 100
			damageBoss(w, mob, 50, player.ID)
			cast := boss.Pending
			if cast == nil || boss.Phase != phaseIDFor(0) {
				t.Fatal("the nonlethal crossing did not schedule the guard cast")
			}
			if outcome == "dead-without-kill" {
				mob.Dead, mob.HP = true, 0
				w.tickBossActions(cast.ExecuteAt)
				if boss.Pending != nil || boss.addsAlive() != 0 {
					t.Fatal("an ordinary dead mob retained or executed its cast")
				}
				return
			}

			claimCriticalTestPlayers(t, w, player)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
			if outcome == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.onAttack(player.Session, physicalAttackPacket(1000, mob.ID, mob.X, mob.Y))
			if !mob.Dead || !w.criticalAccountReserved(player.Account.Name) {
				t.Fatal("the shielded boss did not enter kill settlement")
			}
			result := awaitCriticalResult(t, queue)
			w.tickBossActions(cast.ExecuteAt)
			if boss.Pending != cast || boss.addsAlive() != 0 {
				t.Fatal("the cast ran or disappeared before settlement")
			}
			w.applyCriticalCompletion(result)
			w.tickBossActions(cast.ExecuteAt)
			if outcome == "reject" {
				if !store.IsWriteRejected(result.err) || boss.pendingKill || mob.Dead || mob.HP != 50 ||
					boss.Pending != nil || boss.addsAlive() != 4 {
					t.Fatal("the rejected kill did not restore and resume the same guard cast")
				}
			} else if result.err != nil || w.bossFor(mob.ID) != nil || boss.addsAlive() != 0 {
				t.Fatal("the committed kill kept the encounter or summoned guards")
			}
		})
	}
}

func testLethalBossHit(t *testing.T, attack string, reject bool, prepare func(*Player) *store.PostgresStore) {
	t.Helper()
	w, player, mob, _ := killRewardTestWorld(t, nil)
	mob.HP = mob.Def.Score.MaxHP
	mob.Def.Score.MagicAttack = 100
	config := testBossConfig()
	config.Skills[0].ID = 24
	profile, err := compileBossProfile(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterBoss(mob.ID, profile); err != nil {
		t.Fatal(err)
	}
	boss := w.bossFor(mob.ID)
	settleWrites(w)
	w.skills = map[int]model.SkillDef{24: {
		Index: 24, InstanceType: 2, InstanceValue: 100, Range: 6, MaxTarget: 2, Aggressive: 1,
	}}

	var other *Mob
	if attack != "physical" {
		otherHP := uint32(100)
		if attack == "iron-spear" {
			otherHP = 10_000
			player.Char.Class, player.Char.LearnedSkill = 3, 0x40
		} else {
			player.Char.Class, player.Char.LearnedSkill = 1, 1
		}
		other = &Mob{ID: mob.ID + 1, HP: otherHP, GenerIndex: -1,
			X: mob.X, Y: mob.Y + 1, Def: bossTestNPC("other", otherHP)}
		w.appendMobInstance(other)
		settleWrites(w)
		w.registerMobSpatial(other)
		settleWrites(w)
		player.show(other.ID)
	}

	var backend store.Store
	var pg *store.PostgresStore
	if prepare != nil {
		pg = prepare(player)
		backend, w.store = pg, pg
	} else {
		stub := &criticalTestStore{entered: make(chan criticalWrite, 1)}
		if reject {
			stub.failure = criticalCertifiedRejection(t)
		}
		backend = &criticalBatchTestStore{stub}
	}
	claimCriticalTestPlayers(t, w, player)
	settleWrites(w)
	queue := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	beforePlayerHP, beforeGold := playerCurHP(player.Char), player.Char.Gold
	switch attack {
	case "physical":
		w.onAttack(player.Session, physicalAttackPacket(1000, mob.ID, mob.X, mob.Y))
		settleWrites(w)
	case "iron-spear":
		w.onAttack(player.Session, physicalAttackTwoPacket(1000, other.ID, other.X, other.Y, mob.ID))
		settleWrites(w)
	case "skill-batch":
		w.onSkillAttack(player, skillCastRequest{Skill: 24, TargetID: mob.ID, SecondaryTargetID: other.ID})
		settleWrites(w)
	}
	if !mob.Dead || mob.HP != 0 || !w.criticalAccountReserved(player.Account.Name) ||
		(attack == "skill-batch" && !other.Dead) {
		t.Fatal("the lethal hit did not enter critical settlement")
	}
	assertNoReaction := func() {
		t.Helper()
		if boss.Phase != profile.InitialPhase || boss.InCombat || boss.Pending != nil ||
			len(boss.ConsumedRules) != 0 || len(boss.Cooldowns) != 0 ||
			activeMobAffectAt(mob, bossShieldAffect, w.now()) != nil ||
			playerCurHP(player.Char) != beforePlayerHP {
			t.Fatal("the lethal hit ran a live boss reaction or health threshold")
		}
	}
	assertNoReaction()
	result := awaitCriticalResult(t, queue)
	if (result.err != nil) != reject || (reject && !store.IsWriteRejected(result.err)) {
		t.Fatalf("unexpected settlement: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	settleWrites(w)
	assertNoReaction()
	if reject {
		if mob.Dead || mob.HP != mob.Def.Score.MaxHP || w.bossFor(mob.ID) != boss ||
			player.Char.Gold != beforeGold || (attack == "skill-batch" && (other.Dead || other.HP != other.Def.Score.MaxHP)) {
			t.Fatal("rejected kill did not restore the encounter and the reward")
		}
	} else if w.bossFor(mob.ID) != nil || w.mobsByID[mob.ID] != nil ||
		player.Char.Gold <= beforeGold || (attack == "skill-batch" && w.mobsByID[other.ID] != nil) {
		t.Fatal("committed kill did not publish the defeat and the reward")
	}
	if pg != nil {
		saved, err := pg.LoadAccount(player.Account.Name)
		if err != nil || saved == nil || saved.Chars[0].Gold != player.Char.Gold {
			t.Fatalf("PostgreSQL reward differs from live state: %v", err)
		}
	}
	if reject {
		damageBoss(w, mob, 50, player.ID)
		settleWrites(w)
		if boss.Phase != phaseIDFor(0) || activeMobAffectAt(mob, bossShieldAffect, w.now()) == nil ||
			playerCurHP(player.Char) >= beforePlayerHP {
			t.Fatal("the next nonlethal hit did not trigger the shield and caster response")
		}
	}
}
