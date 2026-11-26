package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRestoreAccountStateHandlesNilAndDetachesCharacters(t *testing.T) {
	if accountStateSnapshot(nil) != nil {
		t.Fatal("nil account snapshot was not nil")
	}
	restoreAccountState(nil, &model.Account{Name: "snapshot"})
	restoreAccountState(&model.Account{Name: "current"}, nil)

	character := testChar()
	character.Name = "Original"
	character.Inv[0] = model.Item{Index: 400}
	capsuleCharacter := testChar()
	capsuleCharacter.Name = "Capsule"
	capsuleCharacter.Inv[0] = model.Item{Index: 500}
	snapshot := &model.Account{
		Name:  "restored",
		Chars: []model.Char{character},
		CelestialCapsules: []model.CelestialCapsule{{
			ID: 7, Character: capsuleCharacter,
		}},
	}
	current := &model.Account{Name: "discarded"}
	restoreAccountState(current, snapshot)
	if current.Name != "restored" || len(current.Chars) != 1 || len(current.CelestialCapsules) != 1 {
		t.Fatalf("account snapshot not restored: %+v", current)
	}
	current.Chars[0].Score.Str++
	current.Chars[0].Inv[0].Index++
	current.CelestialCapsules[0].Character.Score.Str++
	current.CelestialCapsules[0].Character.Inv[0].Index++
	if snapshot.Chars[0].Score.Str != character.Score.Str || snapshot.Chars[0].Inv[0].Index != character.Inv[0].Index ||
		snapshot.CelestialCapsules[0].Character.Score.Str != capsuleCharacter.Score.Str ||
		snapshot.CelestialCapsules[0].Character.Inv[0].Index != capsuleCharacter.Inv[0].Index {
		t.Fatal("restored character state aliases the source snapshot")
	}
}
