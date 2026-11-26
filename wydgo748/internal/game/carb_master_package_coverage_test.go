package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestApplyCarbMasterBuffsRejectsInvalidPackageAtomically(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*World, *Player)
	}{
		{name: "missing skill", modify: func(w *World, _ *Player) { delete(w.skills, 45) }},
		{name: "missing affect metadata", modify: func(w *World, _ *Player) {
			w.skills[45] = model.SkillDef{Index: 45, AffectTime: 150}
		}},
		{name: "nonpositive duration", modify: func(w *World, _ *Player) {
			w.skills[45] = model.SkillDef{Index: 45, AffectType: 15, AffectValue: 7}
		}},
		{name: "no free affect slot", modify: func(_ *World, p *Player) {
			now := time.Now()
			for i := range p.Char.Affects {
				p.Char.Affects[i] = model.Affect{Type: byte(100 + i), ExpiresAt: now.Add(time.Hour)}
			}
		}},
		{name: "weaker recast", modify: func(_ *World, p *Player) {
			p.Char.Affects[0] = model.Affect{Type: 15, Value: 7, Level: carbMasterPower + 1, ExpiresAt: time.Now().Add(time.Hour)}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _, _ := carbMasterTestWorld(t, "Carb_Mstr1")
			tc.modify(w, p)
			before := p.Char.Affects
			if w.applyCarbMasterBuffs(p.Char) {
				t.Fatal("invalid buff package was accepted")
			}
			if p.Char.Affects != before {
				t.Fatal("failed buff package left a partial affect mutation")
			}
		})
	}
}

func TestApplyCarbMasterBuffsAcceptsTickSkillMetadataAndNilCharacter(t *testing.T) {
	w, p, _, _ := carbMasterTestWorld(t, "Carb_Mstr1")
	if w.applyCarbMasterBuffs(nil) {
		t.Fatal("nil character accepted a buff package")
	}
	w.skills[41] = model.SkillDef{Index: 41, TickType: 2, TickValue: 3, AffectTime: 150}
	if !w.applyCarbMasterBuffs(p.Char) {
		t.Fatal("valid TickType skill metadata was rejected")
	}
	if affect := activePlayerAffect(p.Char, 2); affect == nil || affect.Value != 3 || affect.Level != carbMasterPower {
		t.Fatalf("tick skill metadata was not applied: %+v", affect)
	}
}
