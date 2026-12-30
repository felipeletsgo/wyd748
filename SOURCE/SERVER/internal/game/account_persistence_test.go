package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestAccountStateSnapshotHandlesNilAndDetachesCharacters(t *testing.T) {
	if accountStateSnapshot(nil) != nil {
		t.Fatal("nil account snapshot was not nil")
	}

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
	current := accountStateSnapshot(snapshot)
	if current.Name != "restored" || len(current.Chars) != 1 || len(current.CelestialCapsules) != 1 {
		t.Fatalf("account snapshot lost state: %+v", current)
	}
	current.Chars[0].Score.Str++
	current.Chars[0].Inv[0].Index++
	current.CelestialCapsules[0].Character.Score.Str++
	current.CelestialCapsules[0].Character.Inv[0].Index++
	if snapshot.Chars[0].Score.Str != character.Score.Str || snapshot.Chars[0].Inv[0].Index != character.Inv[0].Index ||
		snapshot.CelestialCapsules[0].Character.Score.Str != capsuleCharacter.Score.Str ||
		snapshot.CelestialCapsules[0].Character.Inv[0].Index != capsuleCharacter.Inv[0].Index {
		t.Fatal("character state aliases the source account")
	}
}
