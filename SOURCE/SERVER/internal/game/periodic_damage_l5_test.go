package game

import (
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestL5DueAllPhases(t *testing.T) {
	for phase := 0; phase < 6; phase++ {
		w, _, caster, m := bmSummonPvPWorld(t, 2000)
		start := time.Unix(1800000000, 0)
		clock := newFakeClock(start)
		w.clock = clock
		m.HP = 1000
		skill := model.SkillDef{Index: 40, AffectType: 20, AffectValue: 100}
		w.applySkillMobEffects(caster, m, skill, 20)
		for i := 1; i <= 64; i++ {
			clock.current = start.Add(time.Duration(i) * 500 * time.Millisecond)
			if i == 64 {
				if phase%2 == 1 {
					skill.Index = 1
					skill.AffectType = 6
					skill.AffectTime = 3
				}
				w.applySkillMobEffects(caster, m, skill, 20)
			}
			w.tickMobAffects(w.now(), (i+phase)%6, 6)
			if got := int(m.HP); got != 1000-110*(i/16) {
				t.Fatalf("phase %d tick %d hp %d", phase, i, got)
			}
		}
		if activeMobAffectAt(m, byte(skill.AffectType), w.now()) == nil {
			t.Fatal("missing replacement")
		}
		w.unregisterMobSpatial(m)
		if _, ok := w.poisonDeadlines[m]; ok {
			t.Fatal("retired target retained")
		}
	}
}

func TestL5DueRetryOwnership(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Original", 2100, 2100)
	other, _ := networkedTestPlayer(2, "NextOwner", 2100, 2100)
	w := worldWithNetworkedPlayers(owner, other)
	clock := newFakeClock(time.Unix(1800000000, 0))
	w.clock, w.rng, w.gameplay = clock, fixedRNG{value: 0}, model.DefaultGameplayConfig()
	claimCriticalTestPlayers(t, w, owner, other)
	m := addFinalPoisonTickMob(w, owner, 1400, w.now())
	m.Affects[15], m.Affects[0] = m.Affects[0], model.Affect{}
	backend := &criticalBatchTestStore{&criticalTestStore{entered: make(chan criticalWrite, 2), failure: criticalCertifiedRejection(t)}}
	queue := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.applySkillMobEffects(other, m, model.SkillDef{Index: 40, AffectType: 20, AffectValue: 1}, 1)
	w.tickMobAffects(w.now(), 0, 6)
	proposal := awaitCriticalWrite(t, backend.entered)
	if proposal.accounts[0].Name != owner.Account.Name {
		t.Fatal("wrong owner")
	}
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	backend.failure = nil
	clock.current = clock.current.Add(7500 * time.Millisecond)
	w.tickMobAffects(w.now(), 2, 6)
	if m.Dead || m.HP != 100 || owner.Char.Exp != 0 || len(queue.pending) != 0 {
		t.Fatal("premature retry")
	}
	clock.current = clock.current.Add(500 * time.Millisecond)
	w.tickMobAffects(w.now(), 1, 6)
	awaitCriticalWrite(t, backend.entered)
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !m.Dead || other.Char.Exp != 0 || owner.Char.Exp == 0 {
		t.Fatal("retry settlement")
	}
}

func TestL5DuePlayerRecast(t *testing.T) {
	w, _, caster, _ := bmSummonPvPWorld(t, 2000)
	target, _ := networkedTestPlayer(4, "Victim", caster.X, caster.Y)
	w.players[target.Session] = target
	claimPlayers(w)
	now := w.now()
	skill := model.SkillDef{Index: 40, AffectType: 20, AffectValue: 5}
	applyHostilePlayerSkillAffects(caster, target, skill, 1, now.Add(-32*time.Second))
	a := &target.Char.Affects[0]
	a.NextTick = now
	skill.AffectValue = 11
	applyHostilePlayerSkillAffects(caster, target, skill, 1, now)
	if target.pendingPoison == nil || a.Value != 5 {
		t.Fatal("lost outgoing pulse")
	}
	w.tickPlayerAffects(now)
	settleWrites(w)
	if target.pendingPoison != nil || a.Value != 11 || !a.NextTick.Equal(now.Add(8*time.Second)) {
		t.Fatal("replacement not released")
	}
}
