package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestFilterShortSkillsKeepsOnlyLearned(t *testing.T) {
	ch := model.Char{Class: 0, LearnedSkill: 1 << 3}
	for i := range ch.ShortSkill {
		ch.ShortSkill[i] = 0xFF
	}
	ch.ShortSkill[0], ch.ShortSkill[1] = 3, 7
	filterShortSkills(&ch)
	if ch.ShortSkill[0] != 3 || ch.ShortSkill[1] != 0xFF {
		t.Fatalf("atalhos filtrados incorretamente: %v", ch.ShortSkill[:2])
	}
}

func TestFilterShortSkillsRejectsUnusedHighIDs(t *testing.T) {
	ch := model.Char{Class: 3, LearnedSkill: (1 << 20) | (1 << 25), ShortSkill: emptyShortSkills()}
	ch.ShortSkill[0], ch.ShortSkill[1] = 92, 97
	ch.ShortSkill[2], ch.ShortSkill[3], ch.ShortSkill[4] = 128, 133, 152
	filterShortSkills(&ch)
	want := emptyShortSkills()
	want[0], want[1] = 92, 97
	if ch.ShortSkill != want {
		t.Fatalf("filtered shortcuts = %v, want %v", ch.ShortSkill, want)
	}
}
