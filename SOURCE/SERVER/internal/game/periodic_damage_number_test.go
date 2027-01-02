package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The attack packet of a pulse shows its number only when the victim sees the
// caster. Without the caster, the signed HP packet must carry the loss.
func TestPlayerPoisonAlwaysShowsItsNumberToTheVictim(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sees    bool
		numbers int
	}{{"caster in view", true, 0}, {"caster out of view", false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			w, owner, target := pvpZoneWorld(t, 2000, 2090)
			if tc.sees {
				target.show(owner.ID)
			} else {
				target.hide(owner.ID)
			}
			target.Char.Affects[1] = model.Affect{Type: 20, Level: 20, Value: 10, OwnerID: owner.ID,
				OwnerCharacterUID: owner.Char.UID, ExpiresAt: w.now().Add(time.Minute), NextTick: w.now().Add(-time.Second)}
			before := playerCurHP(target.Char)
			w.tickPlayerAffects(w.now())
			hp := playerCurHP(target.Char)
			if hp >= before {
				t.Fatal("the pulse did not hurt the victim")
			}
			numbers, attacks := 0, 0
			for _, b := range readPvPTestPackets(t, target) {
				switch wire.ParseHeader(b).Type {
				case wire.OpAttackOne:
					attacks++
				case wire.OpSetHpDam:
					numbers++
					if !bytes.Equal(b[6:8], binary.LittleEndian.AppendUint16(nil, target.ID)) ||
						binary.LittleEndian.Uint32(b[12:]) != hp ||
						int16(binary.LittleEndian.Uint16(b[16:])) != -int16(before-hp) {
						t.Fatalf("number packet=%x, HP %d to %d", b, before, hp)
					}
				}
			}
			if numbers != tc.numbers || attacks != 1 {
				t.Fatalf("numbers=%d attacks=%d, want %d and 1", numbers, attacks, tc.numbers)
			}
		})
	}
}
