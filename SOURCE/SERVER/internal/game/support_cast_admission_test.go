package game

import (
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestCatalogTimedSupportCastAdmission(t *testing.T) {
	catalog := reportTestCatalog(t)
	for _, tc := range []struct {
		index        int
		kind, visual byte
		party        bool
	}{
		{15, 31, 24, false}, // Critical Armor
		{41, 2, 2, true},    // Haste
		{44, 9, 9, true},    // Magic Weapon
		{53, 25, 25, false}, // Elemental Protector
		{89, 26, 26, false}, // Dodge
	} {
		skill, ok := catalog.Skills[tc.index]
		if !ok {
			t.Fatalf("missing catalog skill %d", tc.index)
		}
		t.Run(skill.Name, func(t *testing.T) {
			caster, _ := networkedTestPlayer(1, "Caster", 2200, 2200)
			member, _ := networkedTestPlayer(2, "Member", 2201, 2200)
			w := worldWithNetworkedPlayers(caster, member)
			w.skills, w.items = catalog.Skills, catalog.Items
			now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
			w.clock = newFakeClock(now)
			caster.Char.Class = byte(tc.index / 24)
			caster.Char.LearnedSkill = 1 << (tc.index % 24)
			if tc.party {
				party := &Party{Members: []*Player{caster, member}}
				caster.Party, member.Party = party, party
			}
			for _, player := range []*Player{caster, member} {
				for i := range player.Char.Affects {
					player.Char.Affects[i] = model.Affect{Type: 4, ExpiresAt: now.Add(time.Hour)}
				}
			}
			casterAffects, memberAffects := caster.Char.Affects, member.Char.Affects
			startMP := playerCurMP(caster.Char)
			mastery := int(playerMastery(caster.Char, (tc.index%24)/8+1))
			cost := uint32(skillManaCost(skill, mastery, int(effectiveScore(caster.Char).SaveMana)))
			if cost == 0 || startMP < cost {
				t.Fatalf("invalid mana fixture: %d MP, cost %d", startMP, cost)
			}
			cast := skillCastRequest{Skill: tc.index, TargetID: caster.ID}
			if w.onSkillAttack(caster, cast) || playerCurMP(caster.Char) != startMP || !caster.SkillReady[tc.index].IsZero() ||
				caster.Char.Affects != casterAffects || member.Char.Affects != memberAffects ||
				caster.Session.QueuedPacketsForTest() != 0 || member.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("cast with no available target slot changed state or published success")
			}

			recipient := caster
			untouched := member
			wantUntouched := memberAffects
			if tc.party {
				recipient, untouched = member, caster
				wantUntouched = casterAffects
			}
			const slot = 7
			recipient.Char.Affects[slot] = model.Affect{}
			wantAffects := recipient.Char.Affects
			if !w.onSkillAttack(caster, cast) || playerCurMP(caster.Char) != startMP-cost ||
				!caster.SkillReady[tc.index].Equal(now.Add(skillCooldownDuration(skill))) ||
				untouched.Char.Affects != wantUntouched {
				t.Fatal("accepted cast did not apply its mana and cooldown once")
			}
			effect := recipient.Char.Affects[slot]
			if effect.Type != tc.kind || effect.ClientType != tc.visual || !effect.ExpiresAt.After(now) {
				t.Fatalf("recipient effect = %+v", effect)
			}
			wantAffects[slot] = effect
			if recipient.Char.Affects != wantAffects {
				t.Fatal("an unrelated effect changed")
			}
			for _, viewer := range []*Player{caster, member} {
				affectFrames := 0
				for _, frame := range readPvPTestPackets(t, viewer) {
					if wire.ParseHeader(frame).Type == wire.OpUpdateAffect {
						affectFrames++
					}
				}
				if (viewer == recipient && affectFrames != 1) || (viewer != recipient && affectFrames != 0) {
					t.Fatalf("player %d received %d affect frames", viewer.ID, affectFrames)
				}
			}
		})
	}
}

func TestCatalogBlessRevivalRollBoundary(t *testing.T) {
	catalog := reportTestCatalog(t)
	const skillID, mastery = 31, 90
	for _, roll := range []int{41, 42} {
		t.Run(fmt.Sprint(roll), func(t *testing.T) {
			caster, _ := networkedTestPlayer(1, "Caster", 2200, 2200)
			member, _ := networkedTestPlayer(2, "Member", 2204, 2200)
			party := &Party{Members: []*Player{caster, member}}
			caster.Party, member.Party = party, party
			w := worldWithNetworkedPlayers(caster, member)
			w.skills, w.rng = catalog.Skills, fixedRNG{value: roll}
			w.clock = newFakeClock(time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC))
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<7
			caster.Char.Score.Mastery[1] = mastery
			applyScore(caster.Char)
			setPlayerCurHP(member.Char, 0)
			member.DeadAt = w.now()
			skill := w.skills[skillID]
			beforeMP := playerCurMP(caster.Char)
			cost := uint32(skillManaCost(skill, mastery, int(effectiveScore(caster.Char).SaveMana)))
			if !w.onSkillAttack(caster, skillCastRequest{Skill: skillID, TargetID: member.ID}) ||
				!caster.SkillReady[skillID].Equal(w.now().Add(skillCooldownDuration(skill))) {
				t.Fatal("valid resurrection attempt was not admitted")
			}
			if roll == 41 {
				if playerCurHP(member.Char) == 0 || !member.DeadAt.IsZero() ||
					playerCurMP(caster.Char) != beforeMP-cost-caster.Char.Score.MaxMP/10 {
					t.Fatal("roll below the chance threshold did not revive and charge the additional mana")
				}
			} else if playerCurHP(member.Char) != 0 || member.DeadAt.IsZero() || member.X != 2204 ||
				playerCurMP(caster.Char) != beforeMP-cost {
				t.Fatal("roll at the chance threshold revived, moved or charged the success cost")
			}
		})
	}
}
