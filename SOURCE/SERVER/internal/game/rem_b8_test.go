package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRemB8Transition(t *testing.T) {
	var evolution string
	var fromLevel, toLevel, fromLimit, toLimit, fromNextExp, toNextExp, baseExp uint32
	found := false

	for _, evo := range []string{"mortal", "arch"} {
		probe := &model.Char{Evolution: evo, Score: &model.Score{Version: model.ScoreVersion, Level: uint32(0)}}
		table := progressionTable(probe)
		maxLevel := int(progressionMaxLevel(probe))
		for lvl := 0; lvl+1 < maxLevel && lvl+2 < len(table); lvl++ {
			if table[lvl+1] <= table[lvl] || table[lvl+2] <= table[lvl+1] {
				continue
			}
			lowLimit := (table[lvl+1] - table[lvl]) / 10
			highLimit := (table[lvl+2] - table[lvl+1]) / 10
			if lowLimit > highLimit && highLimit > 1 {
				evolution = evo
				fromLevel, toLevel = uint32(lvl), uint32(lvl+1)
				fromLimit, toLimit = lowLimit, highLimit
				fromNextExp, toNextExp, baseExp = table[lvl+1], table[lvl+2], table[lvl]
				found = true
				break
			}
			if highLimit > lowLimit && lowLimit > 1 {
				evolution = evo
				fromLevel, toLevel = uint32(lvl+1), uint32(lvl)
				fromLimit, toLimit = highLimit, lowLimit
				fromNextExp, toNextExp, baseExp = table[lvl+2], table[lvl+1], table[lvl+1]
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no positive shrinking adjacent nonfinal intervals found")
	}

	excess := &model.Char{Evolution: evolution, Exp: baseExp, Hold: fromLimit, Score: &model.Score{Version: model.ScoreVersion, Level: fromLevel}}
	syncProgression(excess)
	if excess.Hold != fromLimit || excess.NextExp != fromNextExp || excess.Exp != baseExp {
		t.Fatalf("before clamp: Hold=%d NextExp=%d Exp=%d, want %d %d %d", excess.Hold, excess.NextExp, excess.Exp, fromLimit, fromNextExp, baseExp)
	}
	excess.Score.Level = toLevel
	syncProgression(excess)
	if excess.Hold != toLimit || excess.NextExp != toNextExp || excess.Exp != baseExp {
		t.Fatalf("after clamp: Hold=%d NextExp=%d Exp=%d, want %d %d %d", excess.Hold, excess.NextExp, excess.Exp, toLimit, toNextExp, baseExp)
	}

	inRange := toLimit - 1
	preserved := &model.Char{Evolution: evolution, Exp: baseExp, Hold: inRange, Score: &model.Score{Version: model.ScoreVersion, Level: fromLevel}}
	syncProgression(preserved)
	if preserved.Hold != inRange {
		t.Fatalf("before transition: Hold=%d, want %d", preserved.Hold, inRange)
	}
	preserved.Score.Level = toLevel
	syncProgression(preserved)
	if preserved.Hold != inRange || preserved.NextExp != toNextExp || preserved.Exp != baseExp {
		t.Fatalf("in-range hold: Hold=%d NextExp=%d Exp=%d, want %d %d %d", preserved.Hold, preserved.NextExp, preserved.Exp, inRange, toNextExp, baseExp)
	}
}
