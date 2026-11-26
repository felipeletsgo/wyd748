package game

import "testing"

func TestRecalcPlayerIgnoresMissingCharacter(t *testing.T) {
	(&World{}).recalcPlayer(nil)
}
