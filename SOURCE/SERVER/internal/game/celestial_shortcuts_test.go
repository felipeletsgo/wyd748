package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func configureCelestialShortcutForms(p *Player, first, second byte) ([20]byte, [20]byte) {
	ch := p.Char
	ch.Class, ch.Evolution = first, "celestial"
	ch.Equip[0] = model.Item{Index: 41 + uint16(first)}
	ch.LearnedSkill = celestialSoulBit | 1<<0 | 1<<5 | 1<<12
	ch.ShortSkill = emptyShortSkills()
	ch.ShortSkill[0], ch.ShortSkill[9], ch.ShortSkill[10], ch.ShortSkill[19] = 0, 5, first*24+12, 102
	ch.Inv[0] = model.Item{Index: mysteriousStoneItem, Eff: [6]byte{effectAmount, 10}}
	other := emptyShortSkills()
	other[1], other[10], other[18], other[19] = 3, second*24+7, 19, 102
	score := *ch.Score
	ch.AlternateCelestial = &model.CelestialForm{
		Evolution: "subcelestial", Class: second, Face: model.Item{Index: 41 + uint16(second)},
		Score: &score, LearnedSkill: celestialSoulBit | 1<<3 | 1<<7 | 1<<19, ShortSkill: other,
	}
	p.X, p.Y = 2100, 2100
	return ch.ShortSkill, other
}

func assertCelestialShortcutPublication(t *testing.T, p *Player) {
	t.Helper()
	face, learned, shortcuts := false, false, false
	for {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok {
			break
		}
		if !wire.Decrypt(packet) {
			t.Fatal("invalid form publication")
		}
		switch wire.ParseHeader(packet).Type {
		case wire.OpSendItem:
			if binary.LittleEndian.Uint16(packet[12:14]) == placeEquip && binary.LittleEndian.Uint16(packet[14:16]) == 0 {
				want := wire.SendItem(p.ID, placeEquip, 0, wire.CharacterFaceItem(*p.Char))
				if !bytes.Equal(packet[12:], want[12:]) {
					t.Fatal("face differs from the committed class or cosmetic projection")
				}
				face = true
			}
		case wire.OpUpdateEtc:
			if !face || !shortcuts || binary.LittleEndian.Uint32(packet[20:24]) != p.Char.LearnedSkill {
				t.Fatal("learned skills arrived before class or differ from the active form")
			}
			learned = true
		case wire.OpFormBarV1:
			if !face || learned || len(packet) != wire.FormBarSize || binary.LittleEndian.Uint32(packet[32:]) != p.formRevision ||
				byte(p.formRevision>>30) != p.Char.Class || !bytes.Equal(packet[12:32], p.Char.ShortSkill[:]) {
				t.Fatal("invalid form class, publication order or shortcuts")
			}
			shortcuts = true
		}
	}
	if !face || !learned || !shortcuts {
		t.Fatal("incomplete class, learned-skill or shortcut publication")
	}
}

func TestMysteriousStoneRestoresBothShortcutPagesAcrossClasses(t *testing.T) {
	for first := byte(0); first < 4; first++ {
		for second := byte(0); second < 4; second++ {
			t.Run(fmt.Sprintf("%d-to-%d", first, second), func(t *testing.T) {
				w, p, _ := handlerTestWorld(t)
				initial, alternate := configureCelestialShortcutForms(p, first, second)
				for i := 0; i < 4; i++ {
					w.admitCelestialConsumable(p, 0, "celestial_switch")
					settleWrites(w)
					want, class := alternate, second
					evolution, faceType := "subcelestial", subCelestialFaceType
					if i%2 == 1 {
						want, class = initial, first
						evolution, faceType = "celestial", celestialFaceType
					}
					if p.Char.ShortSkill != want || p.Char.Class != class || p.Char.Evolution != evolution ||
						p.Char.Equip[0].Eff[3] != faceType || itemStackAmount(p.Char.Inv[0]) != uint32(9-i) {
						t.Fatalf("switch %d lost shortcuts or class: %+v", i, p.Char.ShortSkill)
					}
					assertCelestialShortcutPublication(t, p)
					// Rebuild the persisted account representation before switching back.
					loaded := accountStateSnapshot(p.Account)
					*p.Char = loaded.Chars[p.CharSlot]
				}
			})
		}
	}
}

func TestCriticalMysteriousStonePublishesShortcutsOnlyAfterCommit(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure-%t", fail), func(t *testing.T) {
			w, p, _, backend, queue, _, _, release := criticalTinyFixture(t, true, true)
			_, alternate := configureCelestialShortcutForms(p, 0, 3)
			before := accountStateSnapshot(p.Account)
			if fail {
				backend.failure = errors.New("injected form save failure")
			}
			if err := w.queueCelestialConsumable(p, 0, "celestial_switch"); err != nil {
				t.Fatal(err)
			}
			proposal := awaitCriticalWrite(t, backend.entered)
			if proposal.accounts[0].Chars[p.CharSlot].ShortSkill != alternate ||
				!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("uncommitted form changed live state or published shortcuts")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if fail {
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
					t.Fatal("failed commit changed form or shortcuts")
				}
				for {
					packet, ok := p.Session.DequeuePacketForTest()
					if !ok {
						break
					}
					if !wire.Decrypt(packet) {
						t.Fatal("invalid rejection frame")
					}
					if wire.ParseHeader(packet).Type == wire.OpFormBarV1 {
						t.Fatal("failed commit published new shortcuts")
					}
				}
				return
			}
			if p.Char.ShortSkill != alternate || p.Char.Class != 3 {
				t.Fatal("committed form lost shortcuts or class")
			}
			assertCelestialShortcutPublication(t, p)
		})
	}
}

func TestFormClassIndependentOfBody(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.nextFormRevision = formSequenceMask
	for body := byte(0); body < 4; body++ {
		for main := byte(0); main < 4; main++ {
			for alt := byte(0); alt < 4; alt++ {
				configureCelestialShortcutForms(p, main, alt)
				p.Char.Equip[0].Index = 41 + uint16(body)
				p.Char.AlternateCelestial.Face.Index = 41 + uint16(body)
				for _, class := range []byte{alt, main} {
					old := p.formRevision
					w.admitCelestialConsumable(p, 0, "celestial_switch")
					settleWrites(w)
					if p.Char.Class != class || p.formRevision == old || p.formRevision&formSequenceMask == 0 {
						t.Fatalf("body %d class %d token %x", body, class, p.formRevision)
					}
					assertCelestialShortcutPublication(t, p)
					bar := p.Char.ShortSkill
					w.onSetShortSkill(p.Session, wire.FormBar(p.ID, emptyShortSkills(), p.formRevision^(1<<30)))
					if p.Char.ShortSkill != bar {
						t.Fatal("wrong class token changed the bar")
					}
					bar[6] = 102
					w.onSetShortSkill(p.Session, wire.FormBar(p.ID, bar, p.formRevision))
					if p.Char.ShortSkill != bar {
						t.Fatal("editing a special skill changed another slot")
					}
					drainPackets(p)
				}
			}
		}
	}
}

func TestFormShortcutEditsAcrossIdentityWritesPostgres(t *testing.T) {
	for _, step := range []struct {
		name        string
		slot        int
		citizenship byte
		change      func(*World, *Player)
		check       func(*model.Char) bool
	}{
		{"citizenship", 6, 0, func(w *World, p *Player) {
			quest := model.QuestDef{ID: 89, NPC: "Kibita", Repeatable: true,
				Requires: model.QuestRequirements{Gold: 100}, Messages: model.QuestMessages{Success: "Citizenship granted."}}
			quest.Rewards.Citizenship = true
			w.executeQuest(p.Session, p, &Mob{}, &quest)
		}, func(ch *model.Char) bool { return ch.Citizenship == 2 && ch.Gold == 900 }},
		{"kingdom", 14, 2, func(w *World, p *Player) { w.joinKingdom(p.Session, p, model.KingdomHekalotia); settleWrites(w) }, func(ch *model.Char) bool {
			return characterKingdom(ch) == model.KingdomHekalotia
		}},
		{"guild", 15, 2, func(w *World, p *Player) { w.guildCommandCreate(p.Session, p, "FormKeepers"); settleWrites(w) }, func(ch *model.Char) bool {
			return ch.GuildID != 0 && ch.GuildRank == model.GuildRankLeader
		}},
	} {
		t.Run(step.name, func(t *testing.T) {
			st := newIsolatedAccountStore(t)
			w, p, _ := handlerTestWorld(t)
			w.store, w.channel = st, 2
			w.clock = newFakeClock(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
			w.skills = reportTestCatalog(t).Skills
			bar, alternate := configureCelestialShortcutForms(p, 0, 3)
			p.Char.UID = ""
			p.Char.Equip[0].Index = 43
			p.Char.LearnedSkill |= 1 << 3
			p.Char.Citizenship, p.Char.Gold = step.citizenship, 1000
			p.Char.Inv[1] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 30}}
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			claimCriticalTestPlayers(t, w, p)
			if err := st.SaveCriticalGameState(w.criticalGuildSnapshot(), nil, "", nil, accountStateSnapshot(p.Account)); err != nil {
				t.Fatal(err)
			}
			queue := newCriticalTestQueue(t, st, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.formBar(p)
			token := p.formRevision
			settle := func() {
				t.Helper()
				result := awaitCriticalResult(t, queue)
				if result.err != nil {
					t.Fatal(result.err)
				}
				w.applyCriticalCompletion(result)
			}

			step.change(w, p)
			if len(queue.pending) != 1 || step.check(p.Char) {
				t.Fatal("identity change was not staged before acknowledgement")
			}
			edited := bar
			edited[step.slot] = 102
			edit := wire.FormBar(p.ID, edited, token)
			binary.LittleEndian.PutUint16(edit[:2], uint16(len(edit)))
			w.handle(command{s: p.Session, pkt: edit})
			if w.security[p.Session] != nil || w.criticalDeferredCount != 1 || p.Char.ShortSkill != bar {
				t.Fatal("shortcut edit did not wait behind the identity write")
			}
			settle()
			if !step.check(p.Char) || p.formRevision != token || byte(token>>30) != p.Char.Class || p.Char.ShortSkill != edited {
				t.Fatal("identity acknowledgement changed the skill class or dropped the deferred shortcut")
			}
			updates := 0
			for _, packet := range readPvPTestPackets(t, p) {
				if wire.ParseHeader(packet).Type != wire.OpFormBarV1 {
					continue
				}
				if len(packet) != wire.FormBarSize || binary.LittleEndian.Uint32(packet[32:]) != token ||
					!bytes.Equal(packet[12:32], edited[:]) {
					t.Fatal("shortcut acknowledgement differs from the active bar")
				}
				updates++
			}
			if updates != 1 {
				t.Fatalf("got %d shortcut acknowledgements, want 1", updates)
			}
			if err := w.queueAccountAutoSave(p, w.now()); err != nil {
				t.Fatal(err)
			}
			settle()
			account, err := st.LoadAccount(p.Account.Name)
			if err != nil || account == nil || len(account.Chars) != 1 {
				t.Fatalf("reopen account: %v", err)
			}
			saved := &account.Chars[0]
			if !step.check(saved) || saved.Class != 0 || saved.ShortSkill != edited || saved.AlternateCelestial == nil ||
				saved.AlternateCelestial.Class != 3 || saved.AlternateCelestial.ShortSkill != alternate {
				t.Fatal("reopened account lost a shortcut page, form class or identity change")
			}
			if pvpTestCast(t, w, p, p, 27) || !pvpTestCast(t, w, p, p, 3) {
				t.Fatal("updated identity changed which class can cast")
			}
		})
	}
}
