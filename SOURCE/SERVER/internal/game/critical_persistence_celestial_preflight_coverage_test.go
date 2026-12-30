package game

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestArcanaPaymentAndOwnerSlotAfterRoll(t *testing.T) {
	for _, tc := range []struct {
		name            string
		queued, success bool
	}{
		{"direct_failure", false, false},
		{"queued_failure", true, false},
		{"direct_success", false, true},
		{"queued_success", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w *World
			var p *Player
			var settle func()
			if tc.queued {
				world, player, backend, queue, release := criticalCelestialQueueFixture(t, maxCelestialLevel)
				w, p = world, player
				settle = func() {
					awaitCriticalWrite(t, backend.entered)
					if p.Session.QueuedPacketsForTest() != 0 || p.Char.Inv[0].Index != furyStoneItem {
						t.Fatal("published or consumed before acknowledgement")
					}
					settleCriticalCelestialWrite(t, w, queue, release)
				}
			} else {
				w, p, _ = newCelestialWorld(t, maxCelestialLevel)
			}
			w.rng = fixedRNG{value: celestialArcanaChance}
			if tc.success {
				w.rng = fixedRNG{value: celestialArcanaChance - 1}
			}
			c := p.Char
			c.Evolution = "celestial"
			want := model.Item{Index: 3501, Eff: [6]byte{43, 9}}
			c.Equip[cytheraEquipSlot] = want
			c.Inv[0] = model.Item{Index: furyStoneItem}
			for k := range 4 {
				c.Inv[k+1] = model.Item{Index: uint16(5334 + k)}
			}
			p.SpecialCoins = map[string]uint32{fameCounter: celestialFuryFame}
			drainPlayerPackets(p)
			w.admitCelestialConsumable(p, 0, "celestial_fury")
			settleWrites(w)
			if settle != nil {
				settle()
			}
			wantUpdates := 0
			if tc.success {
				want.Index = arcanaCytheraItem
				wantUpdates = 1
			}
			if p.Char.Equip[cytheraEquipSlot] != want || p.Char.CelestialArcana != tc.success || counterBalance(p, fameCounter) != 0 {
				t.Fatal("incorrect equipment, Arcana flag or fame")
			}
			for _, item := range p.Char.Inv[:5] {
				if item.Index != 0 {
					t.Fatal("material not consumed")
				}
			}
			var carry, slots, appearance int
			for p.Session.QueuedPacketsForTest() > 0 {
				pkt := nextPacket(t, p)
				switch wire.ParseHeader(pkt).Type {
				case wire.OpUpdateCarry:
					carry++
					if !bytes.Equal(pkt[12:], wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold)[12:]) {
						t.Fatal("stale payment")
					}
				case wire.OpSendItem:
					if tc.success && bytes.Equal(pkt[12:], wire.SendItem(p.ID, placeEquip, 0, wire.CharacterFaceItem(*p.Char))[12:]) {
						continue
					}
					slots++
					if !bytes.Equal(pkt[12:], wire.SendItem(p.ID, placeEquip, cytheraEquipSlot, want)[12:]) {
						t.Fatal("incorrect owner slot")
					}
				case wire.OpUpdateEquip:
					appearance++
				}
			}
			if carry != 1 || slots != wantUpdates || appearance != wantUpdates {
				t.Fatalf("carry=%d slots=%d appearance=%d", carry, slots, appearance)
			}
		})
	}
}

func TestCriticalCelestialRejectionsPreserveDetachedAccount(t *testing.T) {
	tests := []struct {
		name   string
		action string
		setup  func(*World, *Player)
	}{
		{name: "Mortal below 400", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.ArchMortalLevel = model.CelestialMinimumMortalLevel - 1
		}},
		{name: "helmet equipped", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Equip[cytheraEquipSlot] = model.Item{Index: 3501}
		}},
		{name: "SubCelestial already exists", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel
			p.Char.AlternateCelestial = &model.CelestialForm{Evolution: "subcelestial"}
		}},
		{name: "Celestial below level 120", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel - 1
		}},
		{name: "SubCelestial fame too low", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel
			p.SpecialCoins = map[string]uint32{fameCounter: subCelestialFameCost - 1}
		}},
		{name: "class Sefirot missing", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel
			p.SpecialCoins = map[string]uint32{fameCounter: subCelestialFameCost}
		}},
		{name: "Celestial face invalid", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel
			p.Char.Equip[sefirotSlot] = model.Item{Index: model.ArchFirstSefirotItem}
			p.Char.Equip[0] = model.Item{Index: 1}
			p.SpecialCoins = map[string]uint32{fameCounter: subCelestialFameCost}
		}},
		{name: "visible inventory full", action: "celestial_ideal", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = model.SubCelestialMinimumLevel
			p.Char.Equip[sefirotSlot] = model.Item{Index: model.ArchFirstSefirotItem}
			p.SpecialCoins = map[string]uint32{fameCounter: subCelestialFameCost}
			for slot := 0; slot < model.PlayerCarrySlots; slot++ {
				p.Char.Inv[slot] = model.Item{Index: 1}
			}
			p.Char.Inv[0] = model.Item{Index: idealStoneItem}
			setItemAmount(&p.Char.Inv[0], 2)
		}},
		{name: "Mysterious Stone outside city", action: "celestial_switch", setup: func(_ *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.AlternateCelestial = &model.CelestialForm{Evolution: "subcelestial"}
			p.Char.Inv[0] = model.Item{Index: mysteriousStoneItem}
			p.X, p.Y = 1000, 1000
		}},
		{name: "level 90 Cythera has no inventory space", action: "celestial_fury", setup: func(w *World, p *Player) {
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = 89
			p.Char.Inv[0] = model.Item{Index: furyStoneItem}
			setItemAmount(&p.Char.Inv[0], 2)
			p.SpecialCoins = map[string]uint32{fameCounter: 500}
			for slot := 1; slot < model.PlayerCarrySlots; slot++ {
				p.Char.Inv[slot] = model.Item{Index: 1}
			}
			w.rng = fixedRNG{value: celestialFuryUnlockChance - 1}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, p, backend, queue, _ := criticalCelestialQueueFixture(t, 399)
			if tc.setup != nil {
				tc.setup(w, p)
			}
			before := accountStateSnapshot(p.Account)
			err := w.queueCelestialConsumable(p, 0, tc.action)
			var rejection *nativeConsumableRejection
			if !errors.As(err, &rejection) {
				t.Fatalf("rejection=%v, want native consumable rejection", err)
			}
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || len(queue.pending) != 0 || len(backend.entered) != 0 {
				t.Fatal("rejected Celestial action changed account state or started persistence")
			}
		})
	}
}

func TestCriticalArcanaCompositionConsumesStonesOnlyAfterCommit(t *testing.T) {
	for _, test := range []struct {
		name       string
		roll       int
		arcanaMade bool
	}{
		{name: "success", roll: celestialArcanaChance - 1, arcanaMade: true},
		{name: "failed roll", roll: celestialArcanaChance, arcanaMade: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p, backend, queue, release := criticalCelestialQueueFixture(t, maxCelestialLevel)
			w.rng = fixedRNG{value: test.roll}
			p.Char.Evolution = "celestial"
			p.Char.Score.Level = maxCelestialLevel
			p.Char.Equip[cytheraEquipSlot] = model.Item{Index: 3501}
			p.Char.Inv[0] = model.Item{Index: furyStoneItem}
			p.SpecialCoins = map[string]uint32{fameCounter: 500}
			for index, stone := range []uint16{5334, 5335, 5336, 5337} {
				p.Char.Inv[index+1] = model.Item{Index: stone}
			}
			before := accountStateSnapshot(p.Account)
			if err := w.queueCelestialConsumable(p, 0, "celestial_fury"); err != nil {
				t.Fatalf("queue Arcana composition: %v", err)
			}
			proposal := awaitCriticalWrite(t, backend.entered)
			proposed := proposal.accounts[0].Chars[p.CharSlot]
			if proposed.CelestialArcana != test.arcanaMade ||
				(test.arcanaMade && proposed.Equip[cytheraEquipSlot].Index != arcanaCytheraItem) {
				t.Fatalf("proposed Arcana result=%t equipment=%d", proposed.CelestialArcana, proposed.Equip[cytheraEquipSlot].Index)
			}
			for stone := uint16(5334); stone <= 5337; stone++ {
				if countInventoryItem(&proposed, stone) != 0 {
					t.Fatalf("detached result retained Secret Stone %d", stone)
				}
			}
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Char.Inv[0].Index != furyStoneItem || counterBalance(p, fameCounter) != 500 {
				t.Fatal("pending Arcana write changed the live character")
			}
			settleCriticalCelestialWrite(t, w, queue, release)
			if p.Char.CelestialArcana != test.arcanaMade || p.Char.Inv[0].Index != 0 || counterBalance(p, fameCounter) != 0 {
				t.Fatal("committed Arcana result did not settle atomically")
			}
		})
	}
}

func TestCriticalCelestialQueueRejectsInvalidIdentityAndActiveTransformation(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*World, *Player) (*Player, byte, string)
	}{
		{name: "nil player", setup: func(_ *World, _ *Player) (*Player, byte, string) {
			return nil, 0, "celestial_ideal"
		}},
		{name: "missing account", setup: func(_ *World, p *Player) (*Player, byte, string) {
			p.Account = nil
			return p, 0, "celestial_ideal"
		}},
		{name: "missing score", setup: func(_ *World, p *Player) (*Player, byte, string) {
			p.Char.Score = nil
			return p, 0, "celestial_ideal"
		}},
		{name: "slot outside carry inventory", setup: func(_ *World, p *Player) (*Player, byte, string) {
			return p, byte(model.PlayerCarrySlots), "celestial_ideal"
		}},
		{name: "unsupported action", setup: func(_ *World, p *Player) (*Player, byte, string) {
			return p, 0, "celestial_unknown"
		}},
		{name: "active transformation", setup: func(w *World, p *Player) (*Player, byte, string) {
			p.Char.Affects[0] = model.Affect{Type: affectFaceTransform, ExpiresAt: w.now().Add(time.Minute)}
			return p, 0, "celestial_ideal"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, p, backend, queue, _ := criticalCelestialQueueFixture(t, 399)
			player, slot, action := test.setup(w, p)
			err := w.queueCelestialConsumable(player, slot, action)
			if err == nil {
				t.Fatal("invalid Celestial request was accepted")
			}
			if len(queue.pending) != 0 || len(backend.entered) != 0 {
				t.Fatal("invalid Celestial request reserved or persisted account state")
			}
		})
	}
}

func TestCriticalCelestialQueueRejectsConcurrentMutation(t *testing.T) {
	w, p, backend, queue, release := criticalCelestialQueueFixture(t, 399)
	if err := w.queueCelestialConsumable(p, 0, "celestial_ideal"); err != nil {
		t.Fatalf("queue first Celestial mutation: %v", err)
	}
	_ = awaitCriticalWrite(t, backend.entered)
	if err := w.queueCelestialConsumable(p, 0, "celestial_ideal"); !errors.Is(err, errCriticalPersistenceBusy) {
		t.Fatalf("concurrent Celestial mutation error=%v, want busy", err)
	}
	settleCriticalCelestialWrite(t, w, queue, release)
}

func TestCriticalMysteriousStoneSwitchCommitsAlternateForm(t *testing.T) {
	w, p, backend, queue, release := criticalCelestialQueueFixture(t, 120)
	p.Char.Evolution = "celestial"
	p.Char.Score.Level = 120
	p.Char.Score.CurHP = 0
	p.Char.Inv[0] = model.Item{Index: mysteriousStoneItem}
	p.Char.AlternateCelestial = &model.CelestialForm{
		Evolution: "subcelestial", Class: 3, Face: model.Item{Index: 18},
		Score:        &model.Score{Version: model.ScoreVersion, Level: 130, MaxHP: 7000, CurHP: 0, MaxMP: 3000, CurMP: 1000},
		LearnedSkill: celestialSoulBit, ShortSkill: emptyShortSkills(),
	}
	if err := w.queueCelestialConsumable(p, 0, "celestial_switch"); err != nil {
		t.Fatalf("queue Mysterious Stone switch: %v", err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	proposed := proposal.accounts[0].Chars[p.CharSlot]
	if proposed.Evolution != "subcelestial" || proposed.Score.Level != 130 || proposed.Inv[0].Index != 0 ||
		proposed.AlternateCelestial == nil || proposed.AlternateCelestial.Evolution != "celestial" {
		t.Fatalf("detached alternate-form result=%+v", proposed)
	}
	if p.Char.Evolution != "celestial" || p.Char.Inv[0].Index != mysteriousStoneItem {
		t.Fatal("pending form switch changed the live character")
	}
	settleCriticalCelestialWrite(t, w, queue, release)
	if p.Char.Evolution != "subcelestial" || p.Char.Score.Level != 130 || p.Char.Inv[0].Index != 0 ||
		p.Char.AlternateCelestial == nil || p.Char.AlternateCelestial.Evolution != "celestial" ||
		p.Char.Score.CurHP != p.Char.Score.MaxHP {
		t.Fatalf("committed alternate-form result=%+v", p.Char)
	}
}
