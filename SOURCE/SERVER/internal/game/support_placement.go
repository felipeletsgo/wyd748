package game

import (
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

type supportPlacement struct {
	slot     int
	effect   model.Affect
	accepted bool
}

// Select once on the world actor. A partial group costs one cast.
func (w *World) planTimedSupport(caster *Player, targets []*Player, skill model.SkillDef, mastery int, now time.Time) ([]supportPlacement, bool) {
	if caster == nil || caster.Char == nil || w.criticalPlayerReserved(caster) {
		return nil, false
	}
	switch skill.Index {
	case 25, 27, 29, 31, 42, 56, 57, 58, 59, 60, 61, 62, 63, 99, cancellationSkill:
		return nil, true
	}
	kind, value, timed := skillAffect(skill)
	if !timed {
		return nil, skill.Index != 102
	}
	duration := nativeSkillAffectUnits(skill, mastery)
	if skill.Index == 15 {
		kind = 31
	}
	if skill.Index == 102 {
		duration = soulLimitAffectTime(skill, caster.Char)
	}
	placements := make([]supportPlacement, len(targets))
	accepted := false
	for n, target := range targets {
		if target == nil || target.Char == nil || w.criticalPlayerReserved(target) {
			return nil, false
		}
		if playerCurHP(target.Char) == 0 {
			continue
		}
		var slot int
		var expires time.Time
		if skill.Index == 102 {
			slot = soulLimitAffectSlot(target.Char, kind, now)
			expires = now.Add(time.Duration(duration) * 8 * time.Second)
		} else {
			slot, expires = selectAffectSlot(target.Char, kind, value, mastery, duration, now)
		}
		if slot < 0 {
			continue
		}
		effect := model.Affect{Type: kind, ClientType: kind, Value: value, Level: mastery, ExpiresAt: expires, NextTick: now.Add(8 * time.Second)}
		if skill.Index == 15 {
			effect.ClientType = affectCriticalArmorClientType
		}
		old := &target.Char.Affects[slot]
		if (kind == 17 || kind == 22 || kind == 23) && old.Type == kind && old.ExpiresAt.After(now) && !old.NextTick.IsZero() {
			// Periodic support belongs to the recipient. A renewal cannot cancel a due pulse.
			if !old.NextTick.After(now) {
				if kind == 17 {
					if w.pulseLife(target, old, now) {
						w.syncPlayerVitals(target)
						w.updatePartyMember(target)
					}
				} else {
					old.NextTick = nextEffectPulse(old.NextTick, now)
					index := 37
					if kind == 23 {
						index = 54
					}
					w.tickAreaDamageAffect(target, old, index)
					if w.criticalPlayerReserved(target) || w.criticalPlayerReserved(caster) {
						return nil, false
					}
				}
			}
			effect.NextTick = old.NextTick
		}
		placements[n] = supportPlacement{slot: slot, effect: effect, accepted: true}
		accepted = true
	}
	for _, target := range targets {
		if w.criticalPlayerReserved(target) {
			return nil, false
		}
	}
	return placements, accepted
}

func (w *World) pulseLife(p *Player, a *model.Affect, now time.Time) bool {
	a.NextTick = nextEffectPulse(a.NextTick, now)
	oldHP := playerCurHP(p.Char)
	if oldHP == 0 {
		return false
	}
	heal := uint32(maxInt(0, a.Level/2+a.Value))
	restorePlayerHP(p.Char, heal)
	hp := playerCurHP(p.Char)
	w.sendToPlayerView(p, func() []byte { return wire.AuraOfLifeRecovery(p.ID, hp, heal) })
	return hp != oldHP
}
