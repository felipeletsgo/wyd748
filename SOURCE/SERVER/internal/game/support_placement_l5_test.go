package game

import (
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL5PlanNoCapacity(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.Class = 0
	p.Char.LearnedSkill = 1 << 5
	p.Char.Score.MaxMP, p.Char.Score.CurMP = 500, 500
	applyScore(p.Char)
	w.skills = map[int]model.SkillDef{5: {Index: 5, ManaSpent: 15, AffectType: 17, AffectValue: 30, Delay: 3}}
	for i := range p.Char.Affects {
		p.Char.Affects[i] = model.Affect{Type: 4, ExpiresAt: w.now().Add(time.Hour)}
	}
	mp, n := playerCurMP(p.Char), p.Session.QueuedPacketsForTest()
	if mp < 15 {
		t.Fatal("fixture mana")
	}
	w.onSkillAttack(p, skillCastRequest{Skill: 5, TargetID: p.ID})
	if !p.SkillReady[5].IsZero() || playerCurMP(p.Char) != mp || p.Session.QueuedPacketsForTest() != n {
		t.Fatal("rejected cast changed state")
	}
	p.Char.Affects[7] = model.Affect{}
	w.onSkillAttack(p, skillCastRequest{Skill: 5, TargetID: p.ID})
	if p.Char.Affects[7].Type != 17 || p.SkillReady[5].IsZero() || playerCurMP(p.Char) >= mp {
		t.Fatal("accepted cast did not use slot")
	}
}

func TestL5PlanPartialRenewal(t *testing.T) {
	for _, kind := range []byte{17, 22, 23} {
		w := newZoneTestWorld()
		now := time.Unix(1900000000, 0)
		w.clock = newFakeClock(now)
		p := addZonePlayer(w, 1, 2200, 2200, 500)
		other := addZonePlayer(w, 2, 2201, 2200, 500)
		other.Char.Affects[0] = model.Affect{Type: kind, Value: 4, Level: 10, NextTick: now, ExpiresAt: now.Add(9 * time.Second)}
		p.Char.Affects[3] = model.Affect{Type: kind, Value: 999, Level: 300, ExpiresAt: now.Add(time.Hour)}
		skill := model.SkillDef{Index: map[byte]int{17: 5, 22: 37, 23: 54}[kind], AffectType: int(kind), AffectValue: 40}
		targets := []*Player{p, other}
		plan, ok := w.planTimedSupport(p, targets, skill, 20, now)
		if !ok || plan[0].accepted || !plan[1].accepted || !plan[1].effect.NextTick.Equal(now.Add(8*time.Second)) {
			t.Fatalf("bad plan %d", kind)
		}
		if kind == 17 && playerCurHP(other.Char) != 509 {
			t.Fatal("renewal used wrong healing amount")
		}
		if got := w.applyPlannedSupport(p, targets, skill, 20, plan); len(got) != 1 || got[0].player != other {
			t.Fatal("partial group")
		}
		pending := other.Char.Affects[0].NextTick
		plan, ok = w.planTimedSupport(p, targets, skill, 20, now.Add(time.Second))
		if !ok || !plan[1].effect.NextTick.Equal(pending) {
			t.Fatal("renewal lost phase")
		}
	}
}
func TestL5PlanExpireInviteBeforeRegen(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 500)
	now := time.Unix(1900000000, 0)
	p.InviteFrom, p.InviteUntil, p.NextRegen = 2, now, now.Add(time.Hour)
	w.tickPlayerRegen(now)
	w.tickPlayerRegen(now.Add(time.Second))
	b, ok := p.Session.DequeuePacketForTest()
	if !ok || len(b) != 16 || !wire.Decrypt(b) || p.InviteFrom != 0 || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("missing or repeated invite reset")
	}
}
