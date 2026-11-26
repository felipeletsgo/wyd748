package loadtest

import (
	"encoding/binary"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

const CombatProfileFoema = "foema"

// These skills are the load scenario, in rotation order. Keep the cooldowns
// at or above the catalog delays.
var foemaOffense = [...]struct {
	id, reach int
	cooldown  time.Duration
}{
	{24, 6, 2 * time.Second}, // Magic Arrow
	{32, 4, 2 * time.Second}, // Fire
	{33, 6, 3 * time.Second}, // Thunderbolt
	{34, 6, 3 * time.Second}, // Ice Spear
	{35, 5, 5 * time.Second}, // Meteor Storm
}

var foemaBuffs = [...]int{41, 43, 45, 37} // Haste, Magic Shield, Skill Amplify, Lightning Storm.

const foemaHealID = 27
const foemaManaBudget = 1_000_000

type foemaCombat struct {
	spell         int
	buff          int
	nextSpell     [len(foemaOffense)]time.Time
	nextBuffCycle time.Time
	nextHeal      time.Time
}

type CombatReport struct {
	Profile         string
	OffensiveSpells int64
	PhysicalAttacks int64
	BuffRequests    int64
	HealingRequests int64
}

func (c *loadCounters) combatReport(profile string) *CombatReport {
	if profile != CombatProfileFoema {
		return nil
	}
	return &CombatReport{
		Profile: profile, OffensiveSpells: c.offensiveSpells.Load(),
		PhysicalAttacks: c.physicalRequests.Load(), BuffRequests: c.buffRequests.Load(),
		HealingRequests: c.healRequests.Load(),
	}
}

func prepareFoema(ch *model.Char) {
	ch.Score.MaxMP, ch.Score.CurMP = foemaManaBudget, foemaManaBudget
	// Dedicate this synthetic character to the exercise. Keep its low level,
	// damage and mastery from the ordinary load-test provisioner.
	for _, spell := range foemaOffense {
		ch.LearnedSkill |= 1 << (spell.id - 24)
	}
	for _, id := range foemaBuffs {
		ch.LearnedSkill |= 1 << (id - 24)
	}
	ch.LearnedSkill |= 1 << (foemaHealID - 24)
}

func (b *bot) readScoreVitals(score []byte) {
	b.maxHP.Store(binary.LittleEndian.Uint32(score[20:24]))
	b.currentHP.Store(binary.LittleEndian.Uint32(score[28:32]))
	b.currentMP.Store(binary.LittleEndian.Uint32(score[32:36]))
}

func (b *bot) sendFoemaSpell(id int, target uint16, location targetPosition) error {
	return b.send(wire.SkillHit(uint16(b.id.Load()), target, uint16(b.predictedX.Load()),
		uint16(b.predictedY.Load()), location.x, location.y, 0, 0, 0, 0, int16(id), 5, 1))
}

// foemaAction sends at most one action per attempt. The server still validates
// visibility, line of sight, resources and execution.
func (b *bot) foemaAction(now time.Time) (offensive bool, err error) {
	action := &b.combat
	self := uint16(b.id.Load())
	pos := targetPosition{uint16(b.predictedX.Load()), uint16(b.predictedY.Load())}
	hp, mana := b.currentHP.Load(), b.currentMP.Load()
	if hp == 0 {
		return false, nil
	}
	if mana >= 120 && !now.Before(action.nextBuffCycle) {
		if err := b.sendFoemaSpell(foemaBuffs[action.buff], self, pos); err != nil {
			return false, err
		}
		b.counters.buffRequests.Add(1)
		action.buff++
		if action.buff == len(foemaBuffs) {
			action.buff = 0
			// Refresh the short aura just before it expires. The other buffs
			// use the same cycle so the exercise repeats through a soak test.
			action.nextBuffCycle = now.Add(90 * time.Second)
		}
		return false, nil
	}
	if mana >= 30 && hp < b.maxHP.Load() && !now.Before(action.nextHeal) {
		if err := b.sendFoemaSpell(foemaHealID, self, pos); err != nil {
			return false, err
		}
		action.nextHeal = now.Add(8 * time.Second)
		b.counters.healRequests.Add(1)
		return false, nil
	}
	target, location := b.nearestTarget()
	if target == 0 {
		return false, nil
	}
	distance := int(chebyshevDistance(pos.x, pos.y, location.x, location.y))
	if mana >= 40 {
		for offset := range foemaOffense {
			i := (action.spell + offset) % len(foemaOffense)
			spell := foemaOffense[i]
			if distance > spell.reach || now.Before(action.nextSpell[i]) {
				continue
			}
			if err := b.sendFoemaSpell(spell.id, target, location); err != nil {
				return false, err
			}
			action.nextSpell[i] = now.Add(spell.cooldown)
			action.spell = (i + 1) % len(foemaOffense)
			b.counters.offensiveSpells.Add(1)
			return true, nil
		}
	}
	if distance > 3 {
		return false, nil
	}
	if err := b.send(wire.AttackHit(self, target, pos.x, pos.y, location.x, location.y, 0, 0, 0, 0)); err != nil {
		return false, err
	}
	b.counters.physicalRequests.Add(1)
	return true, nil
}
