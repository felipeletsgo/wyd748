package game

import "testing"

func TestRecalcPlayerIgnoresMissingCharacter(t *testing.T) {
	(inlineWorld(&World{})).recalcPlayer(nil)
}
