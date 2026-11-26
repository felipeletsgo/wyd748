package loadtest

import (
	"testing"

	"wydgo/internal/model"
)

func TestCloneForLoadtestKeepsBotsAliveAndLowDamage(t *testing.T) {
	source := &model.Char{
		Name: "Source",
		Score: &model.Score{
			Version: model.ScoreVersion, Level: 250, Attack: 90_000,
			MagicAttack: 80_000, Defense: 50, MaxHP: 500, CurHP: 500,
			MaxMP: 100, CurMP: 100,
			Mastery: [4]uint32{100, 100, 100, 100},
		},
		Equip:        [16]model.Item{{Index: 861}, {Index: 1116}},
		LearnedSkill: 1, SecondaryLearnedSkill: 1,
	}
	clone, err := cloneForLoadtest(source, "bot0001", "BotAAAAA", "hash")
	if err != nil {
		t.Fatal(err)
	}
	bot := &clone.Chars[0]
	if bot.Score.Level != 1 || bot.Score.MaxHP != loadtestBotMaxHP ||
		bot.Score.CurHP != loadtestBotMaxHP || bot.Score.Defense != loadtestBotDefense {
		t.Fatalf("survival stats: level=%d hp=%d/%d defense=%d", bot.Score.Level,
			bot.Score.CurHP, bot.Score.MaxHP, bot.Score.Defense)
	}
	if bot.Score.Attack != 0 || bot.Score.MagicAttack != 0 || bot.LearnedSkill != 0 ||
		bot.SecondaryLearnedSkill != 0 || bot.Score.Mastery != ([4]uint32{}) {
		t.Fatalf("load bot retained damage stats: score=%+v learned=%d secondary=%d",
			bot.Score, bot.LearnedSkill, bot.SecondaryLearnedSkill)
	}
	for slot, item := range bot.Equip {
		if item.Index != 0 || item.UID != "" {
			t.Fatalf("load bot retained equipment at slot %d: %+v", slot, item)
		}
	}
}
