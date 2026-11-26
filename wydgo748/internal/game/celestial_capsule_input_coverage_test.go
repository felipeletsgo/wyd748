package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
)

func TestUseCelestialCapsuleResynchronizesMalformedInputs(t *testing.T) {
	tests := []struct {
		name       string
		prepare    func(*Player, *model.Item) (*Player, *model.Item)
		wantPacket bool
	}{
		{
			name: "nil player",
			prepare: func(_ *Player, item *model.Item) (*Player, *model.Item) {
				return nil, item
			},
		},
		{
			name: "nil account",
			prepare: func(player *Player, item *model.Item) (*Player, *model.Item) {
				copy := *player
				copy.Account = nil
				return &copy, item
			},
			wantPacket: true,
		},
		{
			name: "nil character",
			prepare: func(player *Player, item *model.Item) (*Player, *model.Item) {
				copy := *player
				copy.Char = nil
				return &copy, item
			},
			wantPacket: true,
		},
		{
			name: "nil item",
			prepare: func(player *Player, _ *model.Item) (*Player, *model.Item) {
				return player, nil
			},
		},
		{
			name: "wrong item index",
			prepare: func(player *Player, item *model.Item) (*Player, *model.Item) {
				item.Index = 1
				return player, item
			},
			wantPacket: true,
		},
		{
			name: "filled seal",
			prepare: func(player *Player, item *model.Item) (*Player, *model.Item) {
				item.Eff[0] = 1
				return player, item
			},
			wantPacket: true,
		},
		{
			name: "zero player id",
			prepare: func(player *Player, item *model.Item) (*Player, *model.Item) {
				copy := *player
				copy.ID = 0
				item.Index = 1
				return &copy, item
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, original, _ := celestialExtractionFixture(t)
			original.Char.Evolution = "celestial"
			session := original.Session
			before := accountStateSnapshot(original.Account)
			item := model.Item{Index: model.CelestialSealItem}
			player, itemPointer := tc.prepare(original, &item)

			w.useCelestialCapsule(session, player, itemPointer, 0)

			if !reflect.DeepEqual(accountStateSnapshot(original.Account), before) {
				t.Fatal("malformed seal input mutated the account")
			}
			wantPackets := 0
			if tc.wantPacket {
				wantPackets = 1
			}
			if got := session.QueuedPacketsForTest(); got != wantPackets {
				t.Fatalf("resynchronization packets=%d, want %d", got, wantPackets)
			}
		})
	}
}
