package game

import (
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func pvpCatalogAffect(skill model.SkillDef) (byte, int) {
	typ, value, ok := skillAffect(skill)
	if !ok {
		return 0, 0
	}
	if skill.Index == 15 {
		return 31, value
	}
	return typ, value
}

func pvpSkillMastery(ch *model.Char, skill model.SkillDef) int {
	if skill.Index >= 97 && skill.Index <= 102 {
		return int(playerLevel(ch))
	}
	local := skill.Index - int(ch.Class)*24
	return int(playerMastery(ch, local/8+1))
}

func addPvPMatrixTarget(t *testing.T, w *World, caster *Player, id uint16, class int, x, y uint16) *Player {
	t.Helper()
	player, _ := networkedTestPlayer(id, fmt.Sprintf("MatrixTarget%d", id), x, y)
	player.Char.Class = byte(class)
	player.Char.Evolution = "mortal"
	player.Char.LearnedSkill = (1 << 24) - 1 | 63<<25
	player.Char.Score.Level = maxMortalLevel
	player.Char.Score.Str, player.Char.Score.Int = 700, 800
	player.Char.Score.Dex, player.Char.Score.Con = 750, 800
	player.Char.Score.Mastery = [4]uint32{255, 255, 255, 255}
	player.Char.Score.MaxHP, player.Char.Score.CurHP = 1_000_000, 1_000_000
	player.Char.Score.MaxMP, player.Char.Score.CurMP = 50_000, 50_000
	player.PKMode = true
	w.recalcPlayer(player.Char)
	settleWrites(w)
	setPlayerCurHP(player.Char, playerMaxHP(player.Char))
	setPlayerCurMP(player.Char, playerMaxMP(player.Char))
	w.players[player.Session], w.playersByID[player.ID] = player, player
	claimPlayers(w)
	w.indexPlayerCharacter(player)
	settleWrites(w)
	w.updatePlayerSpatial(player)
	settleWrites(w)
	caster.show(player.ID)
	player.show(caster.ID)
	return player
}

func TestPvPHostileCatalogEffectsAndImmunity(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id <= 102; id++ {
		skill := fixture.catalog.Skills[id]
		if skill.Passive != 0 || skill.Aggressive == 0 {
			continue
		}
		affectType, affectValue, hasAffect := skillAffect(skill)
		if !hasAffect {
			continue
		}
		casterClass := 0
		if id < 96 {
			casterClass = id / 24
		}
		for targetClass, targetName := range pvpTestClasses {
			for _, immune := range []bool{false, true} {
				name := "unprotected"
				if immune {
					name = "immunity"
				}
				t.Run(fmt.Sprintf("%03d_%s/%s/%s", id, skill.Name, targetName, name), func(t *testing.T) {
					w, caster, target, clock := fixture.duel(casterClass, targetClass)
					if immune {
						setAffectAt(target.Char, 19, 15, 100, 10, w.now())
					}
					beforeHP := playerCurHP(target.Char)
					if !pvpTestCast(t, w, caster, target, id) {
						t.Fatal("catalogued hostile skill was rejected")
					}
					if skill.InstanceType >= 1 && skill.InstanceType <= 5 && playerCurHP(target.Char) >= beforeHP {
						t.Fatalf("direct damage was blocked by hostile status immunity for skill %d", id)
					}

					if id == 100 && immune {
						if hasActiveAffectAt(target.Char, 19, w.now()) || hasActiveAffectAt(target.Char, 32, w.now()) {
							t.Fatal("Cancellation did not remove Immunity without adding its potion block")
						}
						return
					}
					if immune {
						if !hasActiveAffectAt(target.Char, 19, w.now()) || hasActiveAffectAt(target.Char, affectType, w.now()) {
							t.Fatalf("Immunity failed to block affect %d", affectType)
						}
						return
					}

					affect := activePlayerAffectAt(target.Char, affectType, w.now())
					if affect == nil {
						t.Fatalf("skill %d did not apply catalogued affect %d", id, affectType)
					}
					units := skill.AffectTime
					if id == 40 { // Poison Mist has four eight-second PvP ticks.
						units = 4
					}
					wantExpiry := w.now().Add(time.Duration(max(1, units)*8) * time.Second)
					if affect.Value != affectValue || affect.OwnerID != caster.ID ||
						affect.OwnerCharacterUID != caster.Char.UID || !affect.ExpiresAt.Equal(wantExpiry) {
						t.Fatalf("affect=%+v, want type=%d value=%d owner=%d expiry=%s",
							*affect, affectType, affectValue, caster.ID, wantExpiry)
					}

					deadline := affect.ExpiresAt
					for clock.Now().Before(deadline) {
						step := 8 * time.Second
						if remaining := deadline.Sub(clock.Now()); remaining < step {
							step = remaining
						}
						clock.Advance(step)
						w.tickPlayerAffects(clock.Now())
						settleWrites(w)
					}
					if hasActiveAffectAt(target.Char, affectType, w.now()) {
						t.Fatalf("affect %d remained active at its deadline", affectType)
					}
				})
			}
		}
	}
}

func TestPvPHostileAffectLevelsFollowCasterMasteryAcrossVictims(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id < 96; id++ {
		skill := fixture.catalog.Skills[id]
		if skill.Passive != 0 || skill.Aggressive == 0 {
			continue
		}
		affectType, affectValue, hasAffect := skillAffect(skill)
		if !hasAffect {
			continue
		}
		casterClass, localSkill := id/24, id%24
		masterySlot := localSkill/8 + 1
		for targetClass, targetName := range pvpTestClasses {
			for _, mastery := range []uint32{0, 255} {
				t.Run(fmt.Sprintf("%03d_%s/%s/mastery-%d", id, skill.Name, targetName, mastery), func(t *testing.T) {
					w, caster, target, _ := fixture.duel(casterClass, targetClass)
					caster.Char.Score.Mastery[masterySlot] = mastery
					w.recalcPlayer(caster.Char)
					if got := pvpSkillMastery(caster.Char, skill); got != int(mastery) {
						t.Fatalf("caster mastery=%d, want %d", got, mastery)
					}
					if !pvpTestCast(t, w, caster, target, id) {
						t.Fatal("catalogued hostile skill was rejected")
					}
					affect := activePlayerAffectAt(target.Char, affectType, w.now())
					if affect == nil || affect.Level != int(mastery) || affect.Value != affectValue ||
						affect.OwnerID != caster.ID || affect.OwnerCharacterUID != caster.Char.UID {
						t.Fatalf("affect=%+v, want level=%d value=%d owner=%d",
							affect, mastery, affectValue, caster.ID)
					}
				})
			}
		}
	}
}

func TestPvPSupportCatalogEffectsApplyAndExpire(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id <= 102; id++ {
		skill := fixture.catalog.Skills[id]
		if skill.Passive != 0 || skill.Aggressive != 0 || id == 85 || id == 96 {
			continue
		}
		affectType, affectValue := pvpCatalogAffect(skill)
		if affectType == 0 {
			continue
		}
		casterClass := 0
		if id < 96 {
			casterClass = id / 24
		}
		t.Run(fmt.Sprintf("%03d_%s", id, skill.Name), func(t *testing.T) {
			w, caster, _, clock := fixture.duel(casterClass, (casterClass+1)%len(pvpTestClasses))
			mastery := pvpSkillMastery(caster.Char, skill)
			if !pvpTestCast(t, w, caster, caster, id) {
				t.Fatal("catalogued support skill was rejected")
			}
			affect := activePlayerAffectAt(caster.Char, affectType, w.now())
			if affect == nil {
				t.Fatalf("skill %d did not apply affect %d to its caster", id, affectType)
			}
			units := nativeSkillAffectUnits(skill, mastery)
			if id == 102 {
				units = soulLimitAffectTime(skill, caster.Char)
			}
			wantClientType := affectType
			if id == 15 {
				wantClientType = affectCriticalArmorClientType
			}
			wantExpiry := w.now().Add(time.Duration(units*8) * time.Second)
			if affect.Value != affectValue || affect.Level != mastery || affect.ClientType != wantClientType ||
				!affect.ExpiresAt.Equal(wantExpiry) {
				t.Fatalf("skill %d affect=%+v, want value=%d level=%d clientType=%d expiry=%s",
					id, *affect, affectValue, mastery, wantClientType, wantExpiry)
			}
			clock.Advance(wantExpiry.Sub(clock.Now()))
			w.tickPlayerAffects(clock.Now())
			settleWrites(w)
			if hasActiveAffectAt(caster.Char, affectType, w.now()) {
				t.Fatalf("support affect %d remained active at expiry", affectType)
			}
		})
	}
}

func TestPvPSupportAffectLevelsFollowCasterMastery(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id < 96; id++ {
		skill := fixture.catalog.Skills[id]
		if skill.Passive != 0 || skill.Aggressive != 0 {
			continue
		}
		// Backpack opens Cargo on the client and has no server cast or affect.
		if id == backpackSkill {
			continue
		}
		affectType, affectValue := pvpCatalogAffect(skill)
		if affectType == 0 {
			continue
		}
		casterClass, localSkill := id/24, id%24
		masterySlot := localSkill/8 + 1
		for _, mastery := range []uint32{0, 255} {
			t.Run(fmt.Sprintf("%03d_%s/mastery-%d", id, skill.Name, mastery), func(t *testing.T) {
				w, caster, _, _ := fixture.duel(casterClass, (casterClass+1)%len(pvpTestClasses))
				caster.Char.Score.Mastery[masterySlot] = mastery
				w.recalcPlayer(caster.Char)
				if !pvpTestCast(t, w, caster, caster, id) {
					t.Fatalf("support skill %d was rejected at mastery %d", id, mastery)
				}
				affect := activePlayerAffectAt(caster.Char, affectType, w.now())
				units := nativeSkillAffectUnits(skill, int(mastery))
				wantClientType := affectType
				if id == 15 {
					wantClientType = affectCriticalArmorClientType
				}
				wantExpiry := w.now().Add(time.Duration(units*8) * time.Second)
				if affect == nil || affect.Level != int(mastery) || affect.Value != affectValue ||
					affect.ClientType != wantClientType || !affect.ExpiresAt.Equal(wantExpiry) {
					t.Fatalf("affect=%+v, want level=%d value=%d clientType=%d expiry=%s",
						affect, mastery, affectValue, wantClientType, wantExpiry)
				}
			})
		}
	}
}

func TestPvPConcentrationPassiveChangesLiveSkillOutcome(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			for _, learned := range []bool{false, true} {
				name := "unlearned"
				if learned {
					name = "learned"
				}
				t.Run(name, func(t *testing.T) {
					w, caster, target, _ := fixture.duel(1, targetClass)
					if !learned {
						caster.Char.LearnedSkill &^= 1 << (47 - 24)
					}
					w.recalcPlayer(target.Char)
					target.Char.RuntimeScore.Dex = 1000
					before := playerCurHP(target.Char)
					// The roll fails without Concentration and passes with its 10%.
					roll := offensiveSkillPvPAccuracy(caster.Char, target.Char, 24)
					if learned {
						roll -= 10
					}
					w.rng = &pvpScriptedRolls{roll}
					if !pvpTestCast(t, w, caster, target, 24) {
						t.Fatal("Magic Arrow was rejected")
					}
					hit := playerCurHP(target.Char) < before
					if hit != learned {
						t.Fatalf("hit=%v with Concentration=%v, PvP chance=%d",
							hit, learned, offensiveSkillPvPAccuracy(caster.Char, target.Char, 24))
					}
				})
			}
		})
	}
}

func TestPvPCombatAwarenessChangesTransKnightSkillDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			damage := func(learned bool) uint32 {
				t.Helper()
				w, caster, target, _ := fixture.duel(0, targetClass)
				if !learned {
					caster.Char.LearnedSkill &^= 1 << 14
					w.recalcPlayer(caster.Char)
				}
				before := playerCurHP(target.Char)
				if !pvpTestCast(t, w, caster, target, 0) {
					t.Fatal("Heaven's Dust was rejected")
				}
				return before - playerCurHP(target.Char)
			}
			without, with := damage(false), damage(true)
			if with <= without {
				t.Fatalf("PvP damage without/with Combat Awareness = %d/%d", without, with)
			}
		})
	}
}

func TestPvPBeastmasterMistOfHellImprovesForms(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, form := range []struct {
		skill       int
		name        string
		wantAttack  bool
		wantDefense bool
		wantHP      bool
	}{
		{64, "Werewolf", true, false, false},
		{66, "Werebear", false, false, true},
		{68, "Astaroth", true, true, true},
	} {
		t.Run(form.name, func(t *testing.T) {
			var score [2]model.Score
			for i, passive := range []bool{false, true} {
				w, caster, _, _ := fixture.duel(2, 3)
				if !passive {
					caster.Char.LearnedSkill &^= 1 << (69 - 48)
					w.recalcPlayer(caster.Char)
				}
				if !pvpTestCast(t, w, caster, caster, form.skill) {
					t.Fatal("Beastmaster transformation was rejected")
				}
				score[i] = *effectiveScore(caster.Char)
			}
			if (score[1].Attack > score[0].Attack) != form.wantAttack ||
				(score[1].Defense > score[0].Defense) != form.wantDefense ||
				(score[1].MaxHP > score[0].MaxHP) != form.wantHP ||
				score[1].ResistFire <= score[0].ResistFire {
				t.Fatalf("Mist of Hell form scores without/with passive: %+v / %+v", score[0], score[1])
			}
		})
	}
}

func TestPvPHuntressCombatPassivesAffectPlayerDuels(t *testing.T) {
	fixture := newPvPCatalogFixture(t)

	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			t.Run("two weapon fighting", func(t *testing.T) {
				damage := func(learned bool) uint32 {
					t.Helper()
					w, caster, target, _ := fixture.duel(3, targetClass)
					w.items[900] = model.ItemDef{Index: 900, Pos: 64, Unique: 42,
						StaticEffects: []model.StaticEffect{{Name: "EF_DAMAGE", Value: 100}}}
					caster.Char.Equip[6] = model.Item{Index: 900}
					if !learned {
						caster.Char.LearnedSkill &^= 1 << (82 - 72)
					}
					w.recalcPlayer(caster.Char)
					before := playerCurHP(target.Char)
					if !pvpTestSwing(t, w, caster, target) {
						t.Fatal("physical PvP attack was rejected")
					}
					return before - playerCurHP(target.Char)
				}
				without, with := damage(false), damage(true)
				if with <= without {
					t.Fatalf("PvP damage without/with Two Weapon Fighting = %d/%d", without, with)
				}
			})
		})
	}

	for primaryClass, primaryName := range pvpTestClasses {
		for secondaryClass, secondaryName := range pvpTestClasses {
			t.Run(fmt.Sprintf("Iron Spear secondary/%s_primary/%s_secondary", primaryName, secondaryName), func(t *testing.T) {
				for _, learned := range []bool{false, true} {
					name := "unlearned"
					if learned {
						name = "learned"
					}
					t.Run(name, func(t *testing.T) {
						attacker, _ := networkedTestPlayer(1, "Huntress", 2089, 2000)
						primary, _ := networkedTestPlayer(2, "Primary", 2090, 2000)
						secondary, _ := networkedTestPlayer(3, "Secondary", 2091, 2000)
						attacker.Char.Class, primary.Char.Class, secondary.Char.Class = 3, byte(primaryClass), byte(secondaryClass)
						attacker.Char.LearnedSkill = 1 << (78 - 72)
						if !learned {
							attacker.Char.LearnedSkill = 0
						}
						w := worldWithNetworkedPlayers(attacker, primary, secondary)
						w.clock, w.terrain, w.rng = newFakeClock(time.Unix(pvpTestStartUnix, 0)),
							pvpTestTerrain(), fixedRNG{}
						for _, player := range []*Player{attacker, primary, secondary} {
							player.PKMode = true
							w.recalcPlayer(player.Char)
							setPlayerCurHP(player.Char, playerMaxHP(player.Char))
						}
						attacker.show(primary.ID)
						attacker.show(secondary.ID)
						primary.show(attacker.ID)
						secondary.show(attacker.ID)
						before := playerCurHP(secondary.Char)
						pvpTestFrame(t, w, attacker, physicalAttackTwoPacket(0, primary.ID,
							primary.X, primary.Y, secondary.ID))
						damaged := playerCurHP(secondary.Char) < before
						if damaged != learned {
							t.Fatalf("secondary player damaged=%v with Iron Spear learned=%v", damaged, learned)
						}
					})
				}
			})
		}
	}

	for targetClass, targetName := range pvpTestClasses {
		t.Run(fmt.Sprintf("Flanking Chance proc/%s", targetName), func(t *testing.T) {
			damage := func(learned bool) uint32 {
				t.Helper()
				w, caster, target, _ := fixture.duel(3, targetClass)
				if !learned {
					caster.Char.LearnedSkill &^= 1 << (93 - 72)
				}
				before := playerCurHP(target.Char)
				pvpTestFrame(t, w, caster, physicalAttackTwoPacket(0, target.ID,
					target.X, target.Y, 0))
				return before - playerCurHP(target.Char)
			}
			without, with := damage(false), damage(true)
			if with <= without {
				t.Fatalf("PvP damage without/with Flanking Chance = %d/%d", without, with)
			}
		})
	}
}

func TestPvPDodgeChangesIncomingHitAcrossClasses(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for attackerClass, attackerName := range pvpTestClasses {
		t.Run(attackerName, func(t *testing.T) {
			var damage [2]uint32
			var roll int
			for i, dodge := range []bool{false, true} {
				w, attacker, huntress, _ := fixture.duel(attackerClass, 3)
				if dodge && !pvpTestCast(t, w, huntress, huntress, 89) {
					t.Fatal("Huntress Dodge was rejected")
				}
				huntress.Char.RuntimeScore.Dex = 1500
				before := playerCurHP(huntress.Char)
				if !dodge {
					roll = playerVersusPlayerAccuracy(attacker.Char, huntress.Char) - 1
				}
				w.rng = &pvpScriptedRolls{0, roll}
				if !pvpTestSwing(t, w, attacker, huntress) {
					t.Fatal("physical PvP action was rejected")
				}
				damage[i] = before - playerCurHP(huntress.Char)
			}
			if damage[0] == 0 || damage[1] != 0 {
				t.Fatalf("incoming damage without/with Dodge = %d/%d", damage[0], damage[1])
			}
		})
	}
}

func TestPvPIronSpearRepeatsDoubleCriticalForSecondaryAcrossClassPairs(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for primaryClass, primaryName := range pvpTestClasses {
		for secondaryClass, secondaryName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_primary/%s_secondary", primaryName, secondaryName), func(t *testing.T) {
				w, huntress, primary, _ := fixture.duel(3, primaryClass)
				secondary := addPvPMatrixTarget(t, w, huntress, 3, secondaryClass, primary.X+1, primary.Y)
				huntress.Char.LearnedSkill = 1 << (78 - 72) // Iron Spear only.
				score := effectiveScore(huntress.Char)
				score.AttackRun = 0xF0 // Guarantee a double on the server-owned progression.
				score.Critical = 1000  // Guarantee a critical on both targets.

				preview := *huntress
				criticalDamage := w.weaponCriticalDamage(huntress)
				primaryHit := playerPhysicalHitPlayerWithRNG(&preview, primary, criticalDamage, fixedRNG{}.Intn)
				secondaryHit := playerPhysicalFollowupHitPlayerWithRNG(&preview, secondary,
					primaryHit.Double, primaryHit.Critical, criticalDamage, fixedRNG{}.Intn)
				if !primaryHit.Hit || !primaryHit.Double || !primaryHit.Critical ||
					!secondaryHit.Hit || !secondaryHit.Double || !secondaryHit.Critical {
					t.Fatalf("expected double critical on both players, got primary=%+v secondary=%+v",
						primaryHit, secondaryHit)
				}
				wantPrimary := w.resolvePlayerPvPDamage(huntress, primary,
					balancePvPDamage(huntress.Char, pvpBasicAttack, directPvPDamage(primaryHit.Damage, 0, -1)), w.now())
				wantSecondary := w.resolvePlayerPvPDamage(huntress, secondary,
					balancePvPDamage(huntress.Char, pvpBasicAttack, directPvPDamage(secondaryHit.Damage, 0, -1)), w.now())
				beforePrimary, beforeSecondary := playerCurHP(primary.Char), playerCurHP(secondary.Char)
				pvpTestFrame(t, w, huntress, physicalAttackTwoPacket(0, primary.ID,
					primary.X, primary.Y, secondary.ID))
				if got := beforePrimary - playerCurHP(primary.Char); got != wantPrimary {
					t.Fatalf("primary damage=%d, want double-critical damage %d", got, wantPrimary)
				}
				if got := beforeSecondary - playerCurHP(secondary.Char); got != wantSecondary {
					t.Fatalf("Iron Spear secondary damage=%d, want repeated double-critical damage %d", got, wantSecondary)
				}
				if primary.LastAttackerID != huntress.ID || secondary.LastAttackerID != huntress.ID {
					t.Fatalf("attack attribution primary=%d secondary=%d, want %d",
						primary.LastAttackerID, secondary.LastAttackerID, huntress.ID)
				}
				if huntress.AttackProgress != 1 {
					t.Fatalf("server attack progression=%d, want one primary action", huntress.AttackProgress)
				}
			})
		}
	}
}

func TestPvPIronSpearSecondaryCanMissAfterPrimaryHitAcrossClassPairs(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for primaryClass, primaryName := range pvpTestClasses {
		for secondaryClass, secondaryName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_primary/%s_secondary", primaryName, secondaryName), func(t *testing.T) {
				w, huntress, primary, _ := fixture.duel(3, primaryClass)
				secondary := addPvPMatrixTarget(t, w, huntress, 3, secondaryClass, primary.X+1, primary.Y)
				secondary.Char.Score.Dex = 4000
				w.recalcPlayer(secondary.Char)
				setPlayerCurHP(secondary.Char, playerMaxHP(secondary.Char))
				huntress.Char.LearnedSkill = 1 << (78 - 72) // Iron Spear only.
				score := effectiveScore(huntress.Char)
				score.AttackRun = 0xF0 // Guarantee a double on the server-owned progression.
				score.Critical = 1000
				if chance := playerVersusPlayerAccuracy(huntress.Char, secondary.Char); chance >= 99 {
					t.Fatalf("secondary accuracy chance=%d, want scripted roll 99 to miss", chance)
				}

				beforePrimary, beforeSecondary := playerCurHP(primary.Char), playerCurHP(secondary.Char)
				w.rng = &pvpScriptedRolls{0, 0, 0, 0, 99}
				pvpTestFrame(t, w, huntress, physicalAttackTwoPacket(0, primary.ID,
					primary.X, primary.Y, secondary.ID))
				if playerCurHP(primary.Char) >= beforePrimary {
					t.Fatal("primary hit failed before the secondary miss")
				}
				if playerCurHP(secondary.Char) != beforeSecondary || secondary.LastAttackerID != huntress.ID {
					t.Fatalf("secondary HP=%d/%d attacker=%d, want attempted miss without HP loss",
						playerCurHP(secondary.Char), beforeSecondary, secondary.LastAttackerID)
				}
				if huntress.AttackProgress != 1 {
					t.Fatalf("server attack progression=%d, want one primary action", huntress.AttackProgress)
				}
			})
		}
	}
}

func TestPvPBeastmasterBearRoarReducesIncomingDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for attackerClass, attackerName := range pvpTestClasses {
		t.Run(attackerName, func(t *testing.T) {
			damage := func(learned bool) uint32 {
				t.Helper()
				w, attacker, beastmaster, _ := fixture.duel(attackerClass, 2)
				w.items[901] = model.ItemDef{Index: 901, Pos: 128}
				beastmaster.Char.Equip[7] = model.Item{Index: 901}
				if !learned {
					beastmaster.Char.LearnedSkill &^= 1 << (67 - 48)
				}
				w.recalcPlayer(beastmaster.Char)
				before := playerCurHP(beastmaster.Char)
				if !pvpTestSwing(t, w, attacker, beastmaster) {
					t.Fatal("physical PvP attack was rejected")
				}
				return before - playerCurHP(beastmaster.Char)
			}
			without, with := damage(false), damage(true)
			if with == 0 || with >= without {
				t.Fatalf("PvP damage without/with Bear's Roar = %d/%d", without, with)
			}
		})
	}
}

func TestPvPWasteReducesEnemyPhysicalDamageAndExpiresAcrossClasses(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			physicalDamage := func(wasted bool) (uint32, int, int) {
				t.Helper()
				w, beastmaster, target, clock := fixture.duel(2, targetClass)
				baseAttack := playerAttack(target.Char)
				if wasted {
					if !pvpTestCast(t, w, beastmaster, target, 51) {
						t.Fatal("Waste was rejected")
					}
					affect := activePlayerAffectAt(target.Char, 10, w.now())
					if affect == nil || playerAttack(target.Char) >= baseAttack {
						t.Fatal("Waste did not reduce the target's physical attack")
					}
				}
				attackAfterCast := playerAttack(target.Char)

				before := playerCurHP(beastmaster.Char)
				if !pvpTestSwing(t, w, target, beastmaster) {
					t.Fatal("target's physical PvP attack was rejected")
				}
				dealt := before - playerCurHP(beastmaster.Char)
				if wasted {
					affect := activePlayerAffectAt(target.Char, 10, w.now())
					clock.Advance(affect.ExpiresAt.Sub(w.now()))
					w.tickPlayerAffects(w.now())
					settleWrites(w)
					if hasActiveAffectAt(target.Char, 10, w.now()) || playerAttack(target.Char) != baseAttack {
						t.Fatal("target's physical attack did not recover after Waste expired")
					}
				}
				return dealt, baseAttack, attackAfterCast
			}

			without, _, _ := physicalDamage(false)
			with, baseAttack, debuffedAttack := physicalDamage(true)
			if without == 0 || with >= without || debuffedAttack >= baseAttack {
				t.Fatalf("physical damage without/with Waste = %d/%d, attack=%d/%d",
					without, with, baseAttack, debuffedAttack)
			}
		})
	}
}

func TestPvPMagicShieldReducesIncomingSkillsFromEveryClass(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	attackSkills := [...]int{0, 24, 48, 72}
	for attackerClass, attackerName := range pvpTestClasses {
		t.Run(attackerName, func(t *testing.T) {
			damage := func(shielded bool) uint32 {
				t.Helper()
				w, attacker, foema, clock := fixture.duel(attackerClass, 1)
				baseDefense := playerDefense(foema.Char)
				if shielded {
					if !pvpTestCast(t, w, foema, foema, 43) || playerDefense(foema.Char) <= baseDefense {
						t.Fatal("Magic Shield did not increase Foema defense")
					}
				}

				before := playerCurHP(foema.Char)
				if !pvpTestCast(t, w, attacker, foema, attackSkills[attackerClass]) {
					t.Fatal("opponent's class skill was rejected")
				}
				dealt := before - playerCurHP(foema.Char)
				if shielded {
					affect := activePlayerAffectAt(foema.Char, 11, w.now())
					if affect == nil {
						t.Fatal("Magic Shield affect was missing")
					}
					clock.Advance(affect.ExpiresAt.Sub(w.now()))
					w.tickPlayerAffects(w.now())
					settleWrites(w)
					if hasActiveAffectAt(foema.Char, 11, w.now()) || playerDefense(foema.Char) != baseDefense {
						t.Fatal("Foema defense did not recover after Magic Shield expired")
					}
				}
				return dealt
			}

			without := damage(false)
			with := damage(true)
			if without == 0 || with >= without {
				t.Fatalf("incoming skill damage without/with Magic Shield = %d/%d", without, with)
			}
		})
	}
}

func TestPvPSkillAmplifyIncreasesFoemaSkillDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	damage := func(amplified bool) uint32 {
		t.Helper()
		w, foema, target, _ := fixture.duel(1, 3)
		baseMastery := uint32(playerMastery(foema.Char, 2))
		if amplified {
			if !pvpTestCast(t, w, foema, foema, 45) {
				t.Fatal("Skill Amplify was rejected")
			}
			if uint32(playerMastery(foema.Char, 2)) <= baseMastery {
				t.Fatal("Skill Amplify did not increase effective mastery")
			}
		}
		before := playerCurHP(target.Char)
		if !pvpTestCast(t, w, foema, target, 34) {
			t.Fatal("Foema's elemental PvP skill was rejected")
		}
		return before - playerCurHP(target.Char)
	}

	_, foema, _, _ := fixture.duel(1, 3)
	baseMastery := uint32(playerMastery(foema.Char, 2))
	without, with := damage(false), damage(true)
	if without == 0 || with <= without {
		t.Fatalf("Ice Spear damage without/with Skill Amplify = %d/%d (base mastery %d)",
			without, with, baseMastery)
	}
}

func TestPvPResistanceReductionIncreasesIncomingElementalDamage(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			battle := func() (*World, *Player, *Player, *Player) {
				knight, _ := networkedTestPlayer(1, "Knight", 2089, 2000)
				foema, _ := networkedTestPlayer(2, "Foema", 2090, 2000)
				target, _ := networkedTestPlayer(3, "Target", 2091, 2000)
				knight.Char.Class, foema.Char.Class, target.Char.Class = 0, 1, byte(targetClass)
				w := worldWithNetworkedPlayers(knight, foema, target)
				w.clock, w.rng, w.terrain = newFakeClock(time.Unix(pvpTestStartUnix, 0)), fixedRNG{}, fixture.terrain
				w.items, w.skills, w.store = fixture.catalog.Items, fixture.catalog.Skills, &craftStore{}
				w.nextMobID = firstMobID
				for _, p := range []*Player{knight, foema, target} {
					p.Char.Evolution = "mortal"
					p.Char.LearnedSkill = (1 << 24) - 1 | 63<<25
					p.Char.Score.Level = maxMortalLevel
					p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = 700, 800, 750, 800
					p.Char.Score.Mastery = [4]uint32{255, 255, 255, 255}
					p.Char.Score.MaxHP, p.Char.Score.CurHP = 1_000_000, 1_000_000
					p.Char.Score.MaxMP, p.Char.Score.CurMP = 50_000, 50_000
					if p == target {
						p.Char.Score.ResistIce = 80
					}
					p.PKMode = true
					w.recalcPlayer(p.Char)
					setPlayerCurHP(p.Char, playerMaxHP(p.Char))
					setPlayerCurMP(p.Char, playerMaxMP(p.Char))
					p.Char.X, p.Char.Y = p.X, p.Y
					w.updatePlayerSpatial(p)
				}
				for _, observer := range []*Player{knight, foema, target} {
					for _, visible := range []*Player{knight, foema, target} {
						if observer != visible {
							observer.show(visible.ID)
						}
					}
				}
				return w, knight, foema, target
			}

			damage := func(reduced bool) uint32 {
				t.Helper()
				w, knight, foema, target := battle()
				if reduced {
					if !pvpTestCast(t, w, knight, target, 2) {
						t.Fatal("Slow Slash resistance reduction was rejected")
					}
					if got := playerElementalResists(target.Char).Ice; got != 30 {
						t.Fatalf("target Ice resistance=%d after Slow Slash, want 30", got)
					}
				}
				before := playerCurHP(target.Char)
				if !pvpTestCast(t, w, foema, target, 34) {
					t.Fatal("Foema Ice Spear was rejected")
				}
				return before - playerCurHP(target.Char)
			}

			without, with := damage(false), damage(true)
			if without == 0 || with <= without {
				t.Fatalf("Ice Spear damage without/with reduced resistance = %d/%d", without, with)
			}
		})
	}
}

func TestPvPDestinyReducesIncomingHolySkillsAndRespectsResistanceCap(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, attack := range []struct {
		class int
		skill int
		name  string
	}{{0, 0, "TransKnight Heaven's Dust"}, {1, 24, "Foema Magic Arrow"}} {
		for _, baseResist := range []uint32{0, 90} {
			t.Run(fmt.Sprintf("%s/base-resist-%d", attack.name, baseResist), func(t *testing.T) {
				damage := func(destiny bool) uint32 {
					t.Helper()
					w, caster, knight, _ := fixture.duel(attack.class, 0)
					knight.Char.Score.ResistHoly = baseResist
					if !destiny {
						knight.Char.LearnedSkill &^= 1 << 7
					}
					w.recalcPlayer(knight.Char)
					wantResist := baseResist
					if destiny {
						wantResist = minU32(100, baseResist+20)
					}
					if got := effectiveScore(knight.Char).ResistHoly; got != wantResist {
						t.Fatalf("effective Holy resistance=%d, want %d", got, wantResist)
					}
					before := playerCurHP(knight.Char)
					if !pvpTestCast(t, w, caster, knight, attack.skill) {
						t.Fatalf("%s was rejected", attack.name)
					}
					return before - playerCurHP(knight.Char)
				}

				without, with := damage(false), damage(true)
				if without == 0 || with == 0 || with >= without {
					t.Fatalf("holy skill damage without/with Destiny = %d/%d", without, with)
				}
			})
		}
	}
}

func TestPvPCureCleansAllPvPDebuffsAndKeepsUnrelatedBuffs(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	debuffs := [...]byte{1, 3, 5, 7, 10, 12, 20, 32, 33}
	buffs := [...]byte{2, 4, 11, 15}
	for targetClass, targetName := range pvpTestClasses {
		for _, cureSoul := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/CureSoul=%v", targetName, cureSoul), func(t *testing.T) {
				w, foema, target, _ := fixture.duel(1, targetClass)
				if !cureSoul {
					foema.Char.LearnedSkill &^= 1 << 7
				}
				party := &Party{Members: []*Player{foema, target}}
				foema.Party, target.Party = party, party
				for _, affectType := range debuffs {
					if !setAffectAt(target.Char, affectType, 10, 100, 30, w.now()) {
						t.Fatalf("could not install PvP debuff %d", affectType)
					}
				}
				for _, affectType := range buffs {
					if !setAffectAt(target.Char, affectType, 10, 100, 30, w.now()) {
						t.Fatalf("could not install unrelated buff %d", affectType)
					}
				}
				w.recalcPlayer(target.Char)
				if !pvpTestCast(t, w, foema, target, 25) {
					t.Fatal("Cure was rejected for a party member")
				}
				for _, affectType := range debuffs {
					wantActive := affectType == 32 && !cureSoul
					if got := hasActiveAffectAt(target.Char, affectType, w.now()); got != wantActive {
						t.Fatalf("debuff %d active=%v, want %v", affectType, got, wantActive)
					}
				}
				for _, affectType := range buffs {
					if !hasActiveAffectAt(target.Char, affectType, w.now()) {
						t.Fatalf("Cure removed unrelated buff %d", affectType)
					}
				}
			})
		}
	}
}

func TestPvPRapidHitAppliesAllSixHitsAgainstEveryClass(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		t.Run(targetName, func(t *testing.T) {
			w, huntress, target, _ := fixture.duel(3, targetClass)
			skill := w.skills[95]
			if skillHitCount(skill) != 6 || offensiveSkillTargetLimit(huntress.Char, skill) != 1 {
				t.Fatalf("Rapid Hit has %d hits and target limit %d, want 6 and 1",
					skillHitCount(skill), offensiveSkillTargetLimit(huntress.Char, skill))
			}
			huntress.Char.RuntimeScore.Attack = 1000
			target.Char.RuntimeScore.Defense = 100
			target.Char.RuntimeScore.ResistFire = 40
			// Subtract half of the 100 defense, apply the 90% roll and remove
			// 25% for a physical skill at level 400. The division by 4 leaves 160
			// for each hit before the class balance.
			want := 6 * balancePvPSkillDamage(huntress.Char, skill, 160)
			before := playerCurHP(target.Char)
			if !pvpTestCast(t, w, huntress, target, 95) {
				t.Fatal("Rapid Hit was rejected")
			}
			got := before - playerCurHP(target.Char)
			if got != want {
				t.Fatalf("Rapid Hit dealt %d damage, want six hits totaling %d", got, want)
			}
			for _, recipient := range []*Player{huntress, target} {
				var casts int
				for _, packet := range readPvPTestPackets(t, recipient) {
					if len(packet) < 26 || binary.LittleEndian.Uint16(packet[24:26]) != 95 ||
						(wire.ParseHeader(packet).Type != wire.OpAttackMulti &&
							wire.ParseHeader(packet).Type != wire.OpAttackOne) {
						continue
					}
					if len(packet) != 128 || wire.ParseHeader(packet).Type != wire.OpAttackMulti ||
						binary.LittleEndian.Uint32(packet[100:104]) != 6 {
						t.Fatalf("unexpected Rapid Hit result packet for player %d: %x", recipient.ID, packet)
					}
					for i := range 6 {
						if binary.LittleEndian.Uint16(packet[44+i*4:]) != target.ID ||
							binary.LittleEndian.Uint32(packet[104+i*4:]) != want/6 {
							t.Fatalf("Rapid Hit result %d differs for player %d", i, recipient.ID)
						}
					}
					casts++
				}
				if casts != 1 {
					t.Fatalf("Rapid Hit published %d casts to player %d, want 1", casts, recipient.ID)
				}
			}
		})
	}
}

func TestPvPCriticalAndDoublePhysicalDamageAcrossClassPairs(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for attackerClass, attackerName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(attackerName+"_vs_"+targetName, func(t *testing.T) {
				w, attacker, target, _ := fixture.duel(attackerClass, targetClass)
				attacker.Char.LearnedSkill = 0
				score := effectiveScore(attacker.Char)
				score.Attack = 1000
				score.AttackRun = score.AttackRun&0x0F | 0xF0
				score.Critical = 1000
				target.Char.RuntimeScore.Defense = 200
				// The critical roll gives 1300 attack. Subtract the full 200
				// defense, apply the 99% roll, double 1089, then divide by 4.
				// The class balance is last.
				wantDamage := balancePvPDamage(attacker.Char, pvpBasicAttack, 544)
				before := playerCurHP(target.Char)
				if !pvpTestSwing(t, w, attacker, target) {
					t.Fatal("PvP physical packet was rejected")
				}
				if got := before - playerCurHP(target.Char); got != wantDamage {
					t.Fatalf("physical PvP damage=%d, want double critical damage=%d", got, wantDamage)
				}
				if attacker.AttackProgress != 1 {
					t.Fatalf("server hit progression=%d, want 1", attacker.AttackProgress)
				}
			})
		}
	}
}

func TestPvPClassMasteryRaisesSignatureSkillDamageAcrossVictims(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	signatureSkills := [...]int{8, 24, 48, 72} // Charge, Magic Arrow, Kiss of Salamander, Fatal Attack.
	for casterClass, casterName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(casterName+"_vs_"+targetName, func(t *testing.T) {
				skillID := signatureSkills[casterClass]
				localSkill := skillID - casterClass*24
				masterySlot := localSkill/8 + 1
				damage := func(mastery uint32) uint32 {
					t.Helper()
					w, caster, target, _ := fixture.duel(casterClass, targetClass)
					caster.Char.Score.Mastery[masterySlot] = mastery
					w.recalcPlayer(caster.Char)
					before := playerCurHP(target.Char)
					if !pvpTestCast(t, w, caster, target, skillID) {
						t.Fatalf("class skill %d was rejected at mastery %d", skillID, mastery)
					}
					return before - playerCurHP(target.Char)
				}
				low, high := damage(0), damage(255)
				if low == 0 || high <= low {
					t.Fatalf("skill %d damage at mastery 0/255 = %d/%d", skillID, low, high)
				}
			})
		}
	}
}

func TestPvPDirectSkillDamageUsesBranchMasteryAcrossVictims(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for id := 0; id < 96; id++ {
		skill := fixture.catalog.Skills[id]
		if skill.Passive != 0 || skill.Aggressive == 0 || skill.InstanceType < 1 || skill.InstanceType > 5 {
			continue
		}
		if id == 95 { // Rapid Hit uses the Huntress attack score, not skill damage.
			continue
		}
		casterClass := id / 24
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%03d_%s/vs_%s", id, skill.Name, targetName), func(t *testing.T) {
				damage := func(mastery uint32) uint32 {
					t.Helper()
					w, caster, target, _ := fixture.duel(casterClass, targetClass)
					serverSkill := serverSkillIndex(caster.Char, id)
					if caster.Char.Class == 3 { // Huntress damage uses the active 7.48 tree order.
						serverSkill = id
					}
					masterySlot := (serverSkill%24)/8 + 1
					caster.Char.Score.Mastery = [4]uint32{}
					caster.Char.Score.Mastery[masterySlot] = mastery
					w.recalcPlayer(caster.Char)
					// Keep lethal catalog attacks from hiding mastery differences as overkill.
					target.Char.Score.MaxHP, target.Char.Score.CurHP = model.MaxScoreValue, model.MaxScoreValue
					target.Char.RuntimeScore.MaxHP, target.Char.RuntimeScore.CurHP = model.MaxScoreValue, model.MaxScoreValue
					before := playerCurHP(target.Char)
					if !pvpTestCast(t, w, caster, target, id) {
						t.Fatalf("skill %d was rejected at mastery %d", id, mastery)
					}
					return before - playerCurHP(target.Char)
				}
				low, high := damage(0), damage(255)
				if low == 0 || high <= low {
					t.Fatalf("skill %d damage at mastery 0/255 = %d/%d", id, low, high)
				}
			})
		}
	}
}

func TestPvPLevel400FoemaAndHuntressBuildsLandTheirClassAttacks(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, foema, huntress, _ := fixture.duel(1, 3)
	w.recalcPlayer(foema.Char)
	w.recalcPlayer(huntress.Char)
	// Mortal status points cannot allocate 4,000 INT or 5,000 DEX by themselves.
	// Add those final effective values as equipment bonuses while keeping the
	// persisted base stats within the level-400 budget.
	foemaItem, huntressItem := uint16(65000), uint16(65001)
	w.items[foemaItem] = model.ItemDef{Index: foemaItem, Pos: 1, StaticEffects: []model.StaticEffect{
		{Name: "EF_INT", Value: 4000 - playerInt(foema.Char)},
		{Name: "EF_DEX", Value: 1000 - playerDex(foema.Char)},
	}}
	w.items[huntressItem] = model.ItemDef{Index: huntressItem, Pos: 1, StaticEffects: []model.StaticEffect{
		{Name: "EF_INT", Value: 1000 - playerInt(huntress.Char)},
		{Name: "EF_DEX", Value: 5000 - playerDex(huntress.Char)},
	}}
	foema.Char.Equip[0], huntress.Char.Equip[0] = model.Item{Index: foemaItem}, model.Item{Index: huntressItem}
	w.recalcPlayer(foema.Char)
	w.recalcPlayer(huntress.Char)
	setPlayerCurHP(foema.Char, playerMaxHP(foema.Char))
	setPlayerCurHP(huntress.Char, playerMaxHP(huntress.Char))
	if playerLevel(foema.Char) != maxMortalLevel || playerLevel(huntress.Char) != maxMortalLevel ||
		playerInt(foema.Char) != 4000 || playerDex(foema.Char) != 1000 || playerInt(huntress.Char) != 1000 ||
		playerDex(huntress.Char) != 5000 {
		t.Fatalf("level-400 builds: Foema level/INT/DEX=%d/%d/%d, Huntress=%d/%d/%d",
			playerLevel(foema.Char), playerInt(foema.Char), playerDex(foema.Char),
			playerLevel(huntress.Char), playerInt(huntress.Char), playerDex(huntress.Char))
	}

	foemaHP := playerCurHP(huntress.Char)
	if !pvpTestCast(t, w, foema, huntress, 24) || playerCurHP(huntress.Char) >= foemaHP {
		t.Fatal("4,000 INT Foema Magic Arrow did not damage the 5,000 DEX Huntress")
	}
	huntressHP := playerCurHP(foema.Char)
	if !pvpTestSwing(t, w, huntress, foema) || playerCurHP(foema.Char) >= huntressHP {
		t.Fatal("5,000 DEX Huntress physical attack did not damage the Foema")
	}
	if playerCurHP(foema.Char) == 0 || playerCurHP(huntress.Char) == 0 {
		t.Fatal("level-400 PvP combat killed a test participant")
	}
}

func TestPvPHolyJudgementSacrificeDamageAcrossVictimClasses(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for targetClass, targetName := range pvpTestClasses {
		for _, blessRevival := range []bool{false, true} {
			name := "without Bless Revival"
			// Base damage is (10 + 100 + 199 + 200) * 5/4 = 636.
			// Bless Revival raises the base to 699 (branch finisher) and
			// the HP contribution from 3000 to 3300. Subtract half of the 200
			// defense, apply the 90% roll and remove 10% for 40 resistance.
			// The division by 4 and the class balance between players are last.
			wantDamage := uint32(715)
			if blessRevival {
				name = "with Bless Revival"
				wantDamage = 789
			}
			t.Run(fmt.Sprintf("%s/%s", targetName, name), func(t *testing.T) {
				w, caster, target, _ := fixture.duel(1, targetClass)
				caster.Char.LearnedSkill = 1 << (30 - 24)
				if blessRevival {
					caster.Char.LearnedSkill |= 1 << (31 - 24)
				}
				caster.Char.Score.MaxHP, caster.Char.Score.CurHP = 3000, 3000
				caster.Char.RuntimeScore.MaxHP, caster.Char.RuntimeScore.CurHP = 3000, 3000
				caster.Char.Score.MagicAttack = 0
				caster.Char.RuntimeScore.Int = 300
				caster.Char.RuntimeScore.MagicAmp = 0
				caster.Char.RuntimeScore.Mastery = [4]uint32{}
				target.Char.RuntimeScore.Defense = 200
				target.Char.RuntimeScore.ResistHoly = 40
				beforeTargetHP := playerCurHP(target.Char)
				if !pvpTestCast(t, w, caster, target, 30) {
					t.Fatal("Holy Judgement was rejected")
				}
				if got := playerCurHP(caster.Char); got != 2000 {
					t.Fatalf("caster HP after sacrifice=%d, want 2000", got)
				}
				wantDamage := balancePvPSkillDamage(caster.Char, w.skills[30], wantDamage)
				if got := beforeTargetHP - playerCurHP(target.Char); got != wantDamage {
					t.Fatalf("target HP loss=%d, want calculated PvP damage %d", got, wantDamage)
				}
				if target.LastAttackerID != caster.ID {
					t.Fatalf("last attacker=%d, want Foema %d", target.LastAttackerID, caster.ID)
				}
			})
		}
	}
}

func TestPvPHolyJudgementPreflightsEveryTargetBeforeSacrifice(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, caster, target, _ := fixture.duel(1, 0)
	reserved := addPvPMatrixTarget(t, w, caster, 3, 2, caster.X, caster.Y+1)
	caster.Char.LearnedSkill = 1 << (30 - 24)
	caster.Char.Score.MaxHP, caster.Char.Score.CurHP = 3000, 3000
	caster.Char.RuntimeScore.MaxHP, caster.Char.RuntimeScore.CurHP = 3000, 3000
	release, _ := holdCriticalCombatParticipant(t, w, reserved)
	defer release()
	if !w.criticalPlayerReserved(reserved) {
		t.Fatal("second target did not retain its critical persistence reservation")
	}
	for _, player := range []*Player{caster, target, reserved} {
		drainPackets(player)
	}
	casterHP, casterMP, targetHP := playerCurHP(caster.Char), playerCurMP(caster.Char), playerCurHP(target.Char)
	skill := w.skills[30]
	w.executePlayerSkill(caster, []*Player{target, reserved}, skill, pvpSkillMastery(caster.Char, skill), 254)
	if playerCurHP(caster.Char) != casterHP || playerCurMP(caster.Char) != casterMP ||
		playerCurHP(target.Char) != targetHP || target.LastAttackerID != 0 {
		t.Fatalf("partial multi-target cast: caster HP/MP=%d/%d target HP=%d attacker=%d",
			playerCurHP(caster.Char), playerCurMP(caster.Char), playerCurHP(target.Char), target.LastAttackerID)
	}
	for _, player := range []*Player{caster, target, reserved} {
		if queued := player.Session.QueuedPacketsForTest(); queued != 0 {
			t.Fatalf("preflight emitted %d packets to %s", queued, player.Char.Name)
		}
	}
}

func TestPvPExecuteSkillDoesNothingForInvalidOrReservedCaster(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, scenario := range []string{"nil-caster", "missing-character", "no-targets", "reserved-caster"} {
		t.Run(scenario, func(t *testing.T) {
			w, caster, target, _ := fixture.duel(1, 0)
			skill := w.skills[30]
			var invocation func()
			switch scenario {
			case "nil-caster":
				invocation = func() { w.executePlayerSkill(nil, []*Player{target}, skill, 0, 254); settleWrites(w) }
			case "missing-character":
				invalid := *caster
				invalid.Char = nil
				invocation = func() { w.executePlayerSkill(&invalid, []*Player{target}, skill, 0, 254); settleWrites(w) }
			case "no-targets":
				invocation = func() { w.executePlayerSkill(caster, nil, skill, 0, 254); settleWrites(w) }
			case "reserved-caster":
				if _, queue := holdCriticalCombatParticipant(t, w, caster); queue == nil {
					t.Fatal("caster did not retain its critical persistence reservation")
				}
				invocation = func() { w.executePlayerSkill(caster, []*Player{target}, skill, 0, 254); settleWrites(w) }
			}
			drainPackets(caster)
			drainPackets(target)
			casterHP, casterMP, targetHP := playerCurHP(caster.Char), playerCurMP(caster.Char), playerCurHP(target.Char)
			invocation()
			if playerCurHP(caster.Char) != casterHP || playerCurMP(caster.Char) != casterMP ||
				playerCurHP(target.Char) != targetHP || target.LastAttackerID != 0 {
				t.Fatalf("%s invocation mutated combat state", scenario)
			}
			if caster.Session.QueuedPacketsForTest() != 0 || target.Session.QueuedPacketsForTest() != 0 {
				t.Fatalf("%s invocation emitted combat packets", scenario)
			}
		})
	}
}

func TestPvPTransKnightMovementSkillsMoveTheCorrectCharacter(t *testing.T) {
	fixture := newPvPCatalogFixture(t)

	t.Run("Divine Fury pulls the enemy", func(t *testing.T) {
		w, knight, target, _ := fixture.duel(0, 3)
		target.X, target.Char.X = knight.X+4, knight.X+4
		w.updatePlayerSpatial(target)
		oldX, oldY := target.X, target.Y
		if !pvpTestCast(t, w, knight, target, 6) {
			t.Fatal("Divine Fury was rejected")
		}
		if (target.X == oldX && target.Y == oldY) || chebyshev(knight.X, knight.Y, target.X, target.Y) > 2 ||
			target.Char.X != target.X || target.Char.Y != target.Y {
			t.Fatalf("Divine Fury left target at (%d,%d), caster=(%d,%d)",
				target.X, target.Y, knight.X, knight.Y)
		}
	})

	for targetClass, targetName := range pvpTestClasses {
		t.Run("Explosion Bash jumps caster and retains 20 percent mana/"+targetName, func(t *testing.T) {
			w, knight, target, _ := fixture.duel(0, targetClass)
			target.X, target.Char.X = knight.X+3, knight.X+3
			w.updatePlayerSpatial(target)
			oldX, oldY := knight.X, knight.Y
			skill := fixture.catalog.Skills[22]
			mana := uint32(skillManaCost(skill, int(playerMastery(knight.Char, 3)), int(effectiveScore(knight.Char).SaveMana)))
			wantMP := explosionBashRetainedMP(knight.Char, playerCurMP(knight.Char)-mana)
			if !pvpTestCast(t, w, knight, target, 22) {
				t.Fatal("Explosion Bash was rejected")
			}
			if (knight.X == oldX && knight.Y == oldY) || chebyshev(knight.X, knight.Y, target.X, target.Y) > 2 ||
				knight.Char.X != knight.X || knight.Char.Y != knight.Y || playerCurMP(knight.Char) != wantMP {
				t.Fatalf("Explosion Bash caster=(%d,%d) target=(%d,%d) MP=%d wantMP=%d",
					knight.X, knight.Y, target.X, target.Y, playerCurMP(knight.Char), wantMP)
			}
		})
	}
}

func TestPvPExplicitSecondTargetSkillsHitBothNamedEnemies(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, skillID := range []int{10, 12, 16, 18, 28} {
		skill := fixture.catalog.Skills[skillID]
		casterClass := skillID / 24
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%03d_%s/%s", skillID, skill.Name, targetName), func(t *testing.T) {
				w, caster, primary, _ := fixture.duel(casterClass, targetClass)
				secondary, _ := networkedTestPlayer(3, "Secondary", caster.X, caster.Y+1)
				secondary.Char.Class = byte((targetClass + 1) % len(pvpTestClasses))
				secondary.Char.Evolution = "mortal"
				secondary.Char.LearnedSkill = (1 << 24) - 1 | 63<<25
				secondary.Char.Score.Level = maxMortalLevel
				secondary.Char.Score.Str, secondary.Char.Score.Int = 700, 800
				secondary.Char.Score.Dex, secondary.Char.Score.Con = 750, 800
				secondary.Char.Score.Mastery = [4]uint32{255, 255, 255, 255}
				secondary.Char.Score.MaxHP, secondary.Char.Score.CurHP = 1_000_000, 1_000_000
				secondary.Char.Score.MaxMP, secondary.Char.Score.CurMP = 50_000, 50_000
				secondary.PKMode = true
				w.recalcPlayer(secondary.Char)
				setPlayerCurHP(secondary.Char, playerMaxHP(secondary.Char))
				setPlayerCurMP(secondary.Char, playerMaxMP(secondary.Char))
				secondary.X, secondary.Y = caster.X, caster.Y+1
				secondary.Char.X, secondary.Char.Y = secondary.X, secondary.Y
				w.players[secondary.Session] = secondary
				claimPlayers(w)
				w.playersByID[secondary.ID] = secondary
				w.indexPlayerCharacter(secondary)
				w.updatePlayerSpatial(secondary)
				primary.X, primary.Char.X = caster.X+1, caster.X+1
				w.updatePlayerSpatial(primary)
				for _, observer := range []*Player{caster, primary, secondary} {
					for _, visible := range []*Player{caster, primary, secondary} {
						if observer != visible {
							observer.show(visible.ID)
						}
					}
				}

				primaryHP, secondaryHP := playerCurHP(primary.Char), playerCurHP(secondary.Char)
				packet := physicalAttackTwoPacket(0, primary.ID, primary.X, primary.Y, secondary.ID)
				binary.LittleEndian.PutUint16(packet[24:26], uint16(skillID))
				packet[28], packet[29] = 5, byte(pvpSkillMastery(caster.Char, skill))
				pvpTestFrame(t, w, caster, packet)
				if playerCurHP(primary.Char) >= primaryHP || playerCurHP(secondary.Char) >= secondaryHP ||
					primary.LastAttackerID != caster.ID || secondary.LastAttackerID != caster.ID {
					t.Fatalf("skill %d did not hit both nominated players: primary=%d/%d secondary=%d/%d",
						skillID, playerCurHP(primary.Char), primaryHP, playerCurHP(secondary.Char), secondaryHP)
				}
			})
		}
	}
}

func TestPvPCityWarExplicitSecondTargetWithPKOff(t *testing.T) {
	w, caster, primary, _ := newPvPCatalogFixture(t).duel(0, 3)
	zone := cityWarZones[0]
	caster.X, caster.Y = zone.defendX, zone.defendY
	primary.X, primary.Y = caster.X+1, caster.Y
	secondary := addPvPMatrixTarget(t, w, caster, 3, 2, caster.X+2, caster.Y)
	caster.PKMode = false
	w.warConfig.Enabled = true
	w.guilds = &model.GuildRegistry{
		Guilds: []model.Guild{
			{ID: 1, Members: []model.GuildMember{{Character: caster.Char.Name}}},
			{ID: 2, Members: []model.GuildMember{{Character: primary.Char.Name}, {Character: secondary.Char.Name}}},
		},
	}
	war := &w.guilds.Wars.Cities
	war.StartsAt = w.now().Add(-6 * time.Minute)
	war.Day = war.StartsAt.Format("2006-01-02")
	war.Phase = "battle"
	war.Territories[0] = model.CityTerritory{Owner: 1, Challenger: 2}
	w.cityWarRunning = true
	if !w.ackCityOpening(w.now()) {
		t.Fatal("fixture did not open the scheduled battle")
	}
	w.cityFighters = map[*Player]cityFighter{
		caster: {city: 0, guild: 1}, primary: {city: 0, guild: 2}, secondary: {city: 0, guild: 2},
	}

	skill := w.skills[16]
	request := skillCastRequest{Skill: 16, TargetID: primary.ID, SecondaryTargetID: secondary.ID}
	targets := w.skillPlayerTargets(caster, request, skill)
	if len(targets) != 2 || targets[0] != primary || targets[1] != secondary {
		t.Fatal("registered enemy fighters must be eligible with PK off during battle")
	}
	delete(w.cityFighters, secondary)
	if targets := w.skillPlayerTargets(caster, request, skill); len(targets) != 1 || targets[0] != primary {
		t.Fatal("an enemy guild member outside the fighter registry cannot take the second hit")
	}
	war.Phase = "preparing"
	if len(w.skillPlayerTargets(caster, request, skill)) != 0 {
		t.Fatal("the battle announcement does not bypass the authoritative phase")
	}
}

func TestPvPExplicitSecondTargetCannotBypassEnemyValidation(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, scenario := range []string{"party", "dead", "out-of-range", "other-runtime"} {
		t.Run(scenario, func(t *testing.T) {
			w, caster, primary, _ := fixture.duel(0, 3)
			secondary, _ := networkedTestPlayer(3, "Secondary", caster.X, caster.Y+1)
			secondary.PKMode = true
			w.players[secondary.Session] = secondary
			claimPlayers(w)
			w.playersByID[secondary.ID] = secondary
			w.indexPlayerCharacter(secondary)
			w.updatePlayerSpatial(secondary)
			switch scenario {
			case "party":
				party := &Party{Members: []*Player{caster, secondary}}
				caster.Party, secondary.Party = party, party
			case "dead":
				setPlayerCurHP(secondary.Char, 0)
			case "out-of-range":
				secondary.X, secondary.Char.X = caster.X+4, caster.X+4
				secondary.Y, secondary.Char.Y = caster.Y, caster.Y
				w.updatePlayerSpatial(secondary)
			case "other-runtime":
				instance := privateTestInstance("secondary-runtime", secondary.ID)
				w.itemInstances = map[string]*ItemInstance{instance.RuntimeID: instance}
			}
			primaryHP, secondaryHP := playerCurHP(primary.Char), playerCurHP(secondary.Char)

			packet := physicalAttackTwoPacket(0, primary.ID, primary.X, primary.Y, secondary.ID)
			binary.LittleEndian.PutUint16(packet[24:26], 10) // Deadly Stroke, a two-target TransKnight skill.
			packet[28], packet[29] = 5, byte(pvpSkillMastery(caster.Char, w.skills[10]))
			pvpTestFrame(t, w, caster, packet)
			if playerCurHP(primary.Char) >= primaryHP || playerCurHP(secondary.Char) != secondaryHP ||
				secondary.LastAttackerID != 0 {
				t.Fatalf("secondary validation %q: primary HP=%d/%d secondary HP=%d/%d attacker=%d",
					scenario, playerCurHP(primary.Char), primaryHP, playerCurHP(secondary.Char), secondaryHP,
					secondary.LastAttackerID)
			}
		})
	}
}

func TestPvPAreaCatalogSkillsHitEnemyPlayersAndSkipPartyMembers(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for casterClass := range pvpTestClasses {
		for id := 0; id <= 102; id++ {
			skill := fixture.catalog.Skills[id]
			if skill.Aggressive == 0 || offensiveSkillAreaRadius(nil, skill) == 0 || id == 95 || id == 98 {
				continue
			}
			if id < 96 && casterClass != id/24 {
				continue
			}
			t.Run(fmt.Sprintf("%03d_%s/%s", id, skill.Name, pvpTestClasses[casterClass]), func(t *testing.T) {
				caster, _ := networkedTestPlayer(1, "Caster", 2089, 2000)
				primary, _ := networkedTestPlayer(2, "Primary", 2092, 2000)
				secondary, _ := networkedTestPlayer(3, "Secondary", 2093, 2000)
				ally, _ := networkedTestPlayer(4, "Ally", 2093, 2001)
				if id == 97 { // Cannon requires a target at least four tiles away.
					primary.X, primary.Char.X = 2093, 2093
					secondary.X, secondary.Char.X = 2094, 2094
					ally.X, ally.Char.X = 2094, 2094
				}
				primary.Char.Class = byte((casterClass + 1) % len(pvpTestClasses))
				secondary.Char.Class = byte((casterClass + 2) % len(pvpTestClasses))
				ally.Char.Class = byte((casterClass + 3) % len(pvpTestClasses))
				caster.Char.Class = byte(casterClass)
				w := worldWithNetworkedPlayers(caster, primary, secondary, ally)
				w.clock, w.rng, w.terrain = newFakeClock(time.Unix(pvpTestStartUnix, 0)), fixedRNG{}, fixture.terrain
				w.items, w.skills, w.store = fixture.catalog.Items, fixture.catalog.Skills, &guildFlowStore{}
				w.nextMobID = firstMobID
				for _, p := range []*Player{caster, primary, secondary, ally} {
					p.Char.Evolution = "mortal"
					p.Char.LearnedSkill = (1 << 24) - 1 | 63<<25
					p.Char.Score.Level = maxMortalLevel
					p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = 700, 800, 750, 800
					p.Char.Score.Mastery = [4]uint32{255, 255, 255, 255}
					p.Char.Score.MaxHP, p.Char.Score.CurHP = 100_000_000, 100_000_000
					p.Char.Score.MaxMP, p.Char.Score.CurMP = 50_000, 50_000
					p.PKMode = true
					w.recalcPlayer(p.Char)
					setPlayerCurHP(p.Char, playerMaxHP(p.Char))
					setPlayerCurMP(p.Char, playerMaxMP(p.Char))
					p.Char.X, p.Char.Y = p.X, p.Y
					w.updatePlayerSpatial(p)
				}
				party := &Party{Members: []*Player{caster, ally}}
				caster.Party, ally.Party = party, party
				for _, observer := range []*Player{caster, primary, secondary, ally} {
					for _, visible := range []*Player{caster, primary, secondary, ally} {
						if observer != visible {
							observer.show(visible.ID)
						}
					}
				}
				if id == 97 {
					w.setGroundItemsForTest(
						&GroundItem{ID: 15001, Item: model.Item{Index: 746}, X: caster.X, Y: caster.Y},
					)
				}

				primaryHP, secondaryHP, allyHP := playerCurHP(primary.Char), playerCurHP(secondary.Char), playerCurHP(ally.Char)
				if !pvpTestCastAt(t, w, caster, primary, id, primary.X, primary.Y) {
					t.Fatal("area skill was rejected")
				}
				if primary.LastAttackerID != caster.ID || secondary.LastAttackerID != caster.ID {
					t.Fatalf("area hit attribution primary=%d secondary=%d caster=%d",
						primary.LastAttackerID, secondary.LastAttackerID, caster.ID)
				}
				if ally.LastAttackerID != 0 || playerCurHP(ally.Char) != allyHP {
					t.Fatalf("area skill hit party member: attacker=%d HP=%d/%d",
						ally.LastAttackerID, playerCurHP(ally.Char), allyHP)
				}
				if skill.InstanceType >= 1 && skill.InstanceType <= 5 &&
					(playerCurHP(primary.Char) >= primaryHP || playerCurHP(secondary.Char) >= secondaryHP) {
					t.Fatalf("area skill failed to damage both enemies: primary=%d/%d secondary=%d/%d",
						playerCurHP(primary.Char), primaryHP, playerCurHP(secondary.Char), secondaryHP)
				}
			})
		}
	}
}

func TestPvPAreaSkillCapsTargetsByDistanceThenPlayerID(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, caster, primary, _ := fixture.duel(1, 0)
	skill := w.skills[39] // Meteor Strike: radius three, thirteen total targets.
	if got := offensiveSkillTargetLimit(caster.Char, skill); got != 13 {
		t.Fatalf("Meteor Strike target limit=%d, want 13", got)
	}

	nearOffsets := [][2]int{{-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}}
	farOffsets := [][2]int{{-2, -2}, {-1, -2}, {0, -2}, {1, -2}, {2, -2}, {2, -1}, {2, 0}}
	var candidates []*Player
	addCandidate := func(id uint16, offset [2]int) {
		t.Helper()
		x, y := uint16(int(primary.X)+offset[0]), uint16(int(primary.Y)+offset[1])
		candidates = append(candidates, addPvPMatrixTarget(t, w, caster, id,
			int(id%uint16(len(pvpTestClasses))), x, y))
	}
	for i, offset := range nearOffsets {
		addCandidate(uint16(100+i), offset)
	}
	for i, offset := range farOffsets {
		addCandidate(uint16(3+i), offset)
	}

	if !pvpTestCast(t, w, caster, primary, skill.Index) {
		t.Fatal("Meteor Strike was rejected with valid nearby enemies")
	}
	for i, candidate := range candidates {
		wantHit := i < len(nearOffsets) || candidate.ID <= 7
		if hit := candidate.LastAttackerID == caster.ID; hit != wantHit {
			t.Fatalf("target id=%d hit=%v, want %v (distance and ID ordering)", candidate.ID, hit, wantHit)
		}
	}
}

func TestPvPHuntressConeSkillOnlyHitsPlayersInsideItsDirection(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, huntress, primary, _ := fixture.duel(3, 0)
	primary.X, primary.Char.X = huntress.X+3, huntress.X+3
	primary.Y, primary.Char.Y = huntress.Y, huntress.Y
	w.updatePlayerSpatial(primary)
	insideAxis := addPvPMatrixTarget(t, w, huntress, 3, 0, huntress.X+4, huntress.Y)
	insideEdge := addPvPMatrixTarget(t, w, huntress, 4, 1, huntress.X+5, huntress.Y+4)
	behind := addPvPMatrixTarget(t, w, huntress, 5, 2, huntress.X-1, huntress.Y)
	perpendicular := addPvPMatrixTarget(t, w, huntress, 6, 0, huntress.X, huntress.Y+2)
	outsideAngle := addPvPMatrixTarget(t, w, huntress, 7, 1, huntress.X+4, huntress.Y+5)
	outsideRadius := addPvPMatrixTarget(t, w, huntress, 8, 2, huntress.X+7, huntress.Y)

	if !pvpTestCast(t, w, huntress, primary, 94) { // Throwing Knife uses the 7.48 forward cone.
		t.Fatal("Throwing Knife was rejected against a valid primary target")
	}
	for _, target := range []*Player{primary, insideAxis, insideEdge} {
		if target.LastAttackerID != huntress.ID {
			t.Fatalf("cone did not hit in-direction target %d", target.ID)
		}
	}
	for _, target := range []*Player{behind, perpendicular, outsideAngle, outsideRadius} {
		if target.LastAttackerID != 0 {
			t.Fatalf("cone hit out-of-direction target %d", target.ID)
		}
	}
}

func TestPvPSpectralForceAddsOnePhysicalAttackTile(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for attackerClass, attackerName := range pvpTestClasses {
		for targetClass, targetName := range pvpTestClasses {
			t.Run(fmt.Sprintf("%s_vs_%s", attackerName, targetName), func(t *testing.T) {
				for _, learned := range []bool{false, true} {
					name := "unlearned"
					if learned {
						name = "learned"
					}
					t.Run(name, func(t *testing.T) {
						w, caster, target, _ := fixture.duel(attackerClass, targetClass)
						caster.Char.LearnedSkill &^= 1 << (101 - 72)
						if learned {
							caster.Char.LearnedSkill |= 1 << (101 - 72)
						}
						target.X, target.Char.X = caster.X+4, caster.X+4
						w.updatePlayerSpatial(target)
						before := playerCurHP(target.Char)
						accepted := pvpTestSwing(t, w, caster, target)
						if accepted != learned || (playerCurHP(target.Char) < before) != learned {
							t.Fatalf("attack accepted=%v, damage=%d, Spectral Force learned=%v",
								accepted, before-playerCurHP(target.Char), learned)
						}
					})
				}
			})
		}
	}
}
