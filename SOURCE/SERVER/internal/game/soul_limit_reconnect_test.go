package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestSoulLimitReconnectRestoresOneEffectWithoutEviction(t *testing.T) {
	for _, evolution := range []string{"mortal", "celestial"} {
		t.Run(evolution, func(t *testing.T) {
			for _, scenario := range []struct {
				name       string
				otherCount int
				hasSoul    bool
				duplicate  bool
			}{
				{name: "sparse", otherCount: 1, hasSoul: true},
				{name: "full with soul", otherCount: 15, hasSoul: true},
				{name: "legacy duplicate", otherCount: 14, hasSoul: true, duplicate: true},
				{name: "full without soul", otherCount: 16},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					pg := newIsolatedAccountStore(t)
					w, p, _ := handlerTestWorld(t)
					w.store = pg
					w.clock = newFakeClock(time.Unix(1_800_000_000, 0))
					now := w.now()
					p.Char.Evolution, p.Char.SoulInfo = evolution, 1
					p.Char.LearnedSkill |= celestialSoulBit
					p.Char.Score.Level, p.Char.Score.Str = 100, 100
					w.recalcPlayer(p.Char)
					p.Char.UID = ""
					if err := pg.CreateAccount(p.Account); err != nil {
						t.Fatal(err)
					}
					skill := model.SkillDef{Index: 102, Name: "Soul_Of_Limits", ManaSpent: 75, MaxTarget: 1, AffectType: 29}
					w.skills = map[int]model.SkillDef{skill.Index: skill}
					state := &model.CharState{Version: model.CharStateVersion}
					expiry := now.Add(2 * time.Minute)
					if scenario.hasSoul {
						state.Affects = append(state.Affects, model.PersistedAffect{Type: 29, ExpiresUnix: expiry.Unix()})
					}
					for i := 0; i < scenario.otherCount; i++ {
						state.Affects = append(state.Affects, model.PersistedAffect{
							Type: byte(150 + i), ExpiresUnix: now.Add(time.Hour).Unix(),
						})
					}
					if scenario.duplicate {
						expiry = now.Add(3 * time.Minute)
						state.Affects = append(state.Affects, model.PersistedAffect{Type: 29, ExpiresUnix: expiry.Unix()})
					}
					if err := pg.SavePlayerState(nil, p.Account, p.Char.UID, state); err != nil {
						t.Fatal(err)
					}
					wantScore := cloneCharacterState(p.Char)
					if scenario.hasSoul {
						wantScore.Affects[0] = model.Affect{Type: 29, ExpiresAt: expiry}
					}
					w.recalcPlayer(&wantScore)
					if err := loadSidecar(w, p); err != nil {
						t.Fatal(err)
					}
					w.recalcPlayer(p.Char)
					beforeMP := playerCurMP(p.Char)
					assertRestoredSoulLimit(t, p, scenario.hasSoul, expiry, playerStr(&wantScore))

					w.onSkillAttack(p, skillCastRequest{Skill: skill.Index, TargetID: p.ID})
					settleWrites(w)

					if scenario.hasSoul {
						expiry = now.Add(time.Duration(soulLimitAffectTime(skill, p.Char)*8) * time.Second)
					}
					assertRestoredSoulLimit(t, p, scenario.hasSoul, expiry, playerStr(&wantScore))
					if !scenario.hasSoul && (playerCurMP(p.Char) != beforeMP || !p.SkillReady[skill.Index].IsZero()) {
						t.Fatal("rejected Soul Limit spent MP or started cooldown")
					}
					for i := 0; i < scenario.otherCount; i++ {
						if !hasActiveAffectAt(p.Char, byte(150+i), now) {
							t.Fatal("Soul Limit displaced an unrelated affect")
						}
					}
				})
			}
		})
	}
}

func assertRestoredSoulLimit(t *testing.T, p *Player, expected bool, expires time.Time, strength int) {
	t.Helper()
	count := 0
	for _, affect := range p.Char.Affects {
		if affect.Type == 29 {
			count++
			if !affect.ExpiresAt.Equal(expires) {
				t.Fatalf("Soul Limit expires at %v, want %v", affect.ExpiresAt, expires)
			}
		}
	}
	if count > 1 || (count == 1) != expected || playerStr(p.Char) != strength {
		t.Fatalf("Soul Limit count=%d strength=%d, want active=%v strength=%d",
			count, playerStr(p.Char), expected, strength)
	}
}

func TestSoulLimitFromStoredCelestialFormAppliesScoreOnce(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.clock = newFakeClock(time.Unix(1_800_000_000, 0))
	p.Char.SoulInfo = 1
	form := activeCelestialForm(p.Char)
	form.Evolution, form.Score.Str = "celestial", 100
	form.Affects[0] = model.Affect{Type: 29, ExpiresAt: w.now().Add(time.Minute)}
	loadCelestialForm(p.Char, form)
	w.recalcPlayer(p.Char)
	want := playerStr(p.Char)
	if want <= 100 {
		t.Fatalf("Soul Limit did not increase strength: %d", want)
	}
	form.Affects[15] = model.Affect{Type: 29, ExpiresAt: w.now().Add(2 * time.Minute)}
	loadCelestialForm(p.Char, form)
	w.recalcPlayer(p.Char)
	if got := playerStr(p.Char); got != want {
		t.Fatalf("duplicate Soul Limit changed strength from %d to %d", want, got)
	}
}
