package game

import (
	"errors"
	"testing"
	"wydgo/internal/model"
)

func TestRemA1Mixed(t *testing.T) {
	ch, w := charComEquip(0, 1, 2, 3, 4, 6), &World{}
	ch.Equip[1] = model.Item{Index: 500, Eff: [6]byte{43, 76}}
	ch.Equip[2].Eff = [6]byte{43, 241}
	ch.Equip[3], ch.Equip[4] = model.Item{Index: 2360}, model.Item{Index: 3992}
	want := [4]model.Item{ch.Equip[1], ch.Equip[2], ch.Equip[3], ch.Equip[4]}
	w.refineQuestReward(ch, &model.QuestRefine{Slot: -1, Sanc: 6})
	if [4]model.Item{ch.Equip[1], ch.Equip[2], ch.Equip[3], ch.Equip[4]} != want {
		t.Fatalf("preserved slots changed: got %+v want %+v", ch.Equip[1:5], want)
	}
	if itemSanc(ch.Equip[0]) != 6 || itemSanc(ch.Equip[6]) != 6 {
		t.Fatalf("sanc got (%d,%d), want (6,6)", itemSanc(ch.Equip[0]), itemSanc(ch.Equip[6]))
	}
}

func TestRemA1Stack(t *testing.T) {
	cases := []model.Item{{Index: 2361, Eff: [6]byte{61, 5}}, {Index: 412, Eff: [6]byte{61, 5, 61, 5}}}
	for _, item := range cases {
		w, p, st := handlerTestWorld(t)
		p.Char.Inv[5] = item
		wantInv := p.Char.Inv
		w.onSplitItem(p.Session, splitItemPacket(5, uint32(item.Index), 2))
		if st.saves != 0 || p.Char.Inv != wantInv {
			t.Fatalf("index %d: saves=%d inv changed=%v", item.Index, st.saves, p.Char.Inv != wantInv)
		}
	}
}

func TestRemA1Milestone(t *testing.T) {
	w, p, _, _, backend, q, release := criticalTreasuryFixture(t, 0)
	cat, vol := fairyDustCatalog(t)
	w.items, w.skills, w.volatiles = cat.Items, cat.Skills, vol
	w.gameplay = model.DefaultGameplayConfig()
	ch := p.Char
	ch.Evolution, ch.Score.Level = "celestial", 149
	ch.CelestialLevel40Unlocked, ch.CelestialLevel90Unlocked = true, true
	ch.Exp, ch.CelestialCytheraTier = celestialNextLevel[150]-17, 1
	ch.Equip[1] = model.Item{Index: 3505, UID: "ceil5", Eff: [6]byte{43, 7}}
	ch.Inv[0] = model.Item{Index: 414, UID: "gain5"}
	w.recalcPlayer(ch)
	w.onUseItem(p.Session, useItemPacket(0, 0))
	if !w.criticalPlayerReserved(p) {
		t.Fatal("expected critical reservation")
	}
	proposal := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
	if proposal.CelestialCytheraTier != 2 || ch.CelestialCytheraTier != 1 {
		release()
		t.Fatalf("before commit: proposal=%d actual=%d", proposal.CelestialCytheraTier, ch.CelestialCytheraTier)
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if p.Char.CelestialCytheraTier != proposal.CelestialCytheraTier || p.Char.Equip[1] != proposal.Equip[1] {
		t.Fatalf("after commit: tier=%d equip=%+v want %d %+v", p.Char.CelestialCytheraTier, p.Char.Equip[1], proposal.CelestialCytheraTier, proposal.Equip[1])
	}
}

func TestL6CytheraSecondItemAndRollback(t *testing.T) {
	cat, vol := fairyDustCatalog(t)
	for _, mode := range []string{"second", "reject", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			w, p, _, _, backend, q, release := criticalTreasuryFixture(t, 0)
			w.criticalAccountContainment = true
			w.items, w.skills, w.volatiles = cat.Items, cat.Skills, vol
			w.gameplay = model.DefaultGameplayConfig()
			ch := p.Char
			ch.Evolution, ch.Score.Level = "celestial", 119
			ch.CelestialLevel40Unlocked, ch.CelestialLevel90Unlocked = true, true
			ch.Exp, ch.CelestialCytheraTier = celestialNextLevel[120]-17, 0
			ch.Equip[1] = model.Item{Index: 3505, UID: "first", Eff: [6]byte{43, 8}}
			ch.Inv[0] = model.Item{Index: 414, UID: "level-a"}
			ch.Inv[1] = model.Item{Index: 414, UID: "level-b"}
			w.recalcPlayer(ch)
			before := cloneCharacterState(ch)
			if mode == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			if mode == "unknown" {
				backend.failure = errors.New("milestone uncertain")
			}
			w.onUseItem(p.Session, useItemPacket(0, 0))
			proposal := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
			if proposal.CelestialCytheraTier != 1 || ch.CelestialCytheraTier != 0 {
				t.Fatal("tier not staged")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			if mode != "second" {
				if ch.CelestialCytheraTier != 0 || ch.Inv != before.Inv || ch.Equip != before.Equip || ch.Exp != before.Exp || p.PersistencePoisoned != (mode == "unknown") {
					t.Fatal("milestone escaped")
				}
				return
			}
			if ch.CelestialCytheraTier != 1 || ch.Equip[1] != proposal.Equip[1] {
				t.Fatal("tier not installed")
			}
			replacement := model.Item{Index: 3504, UID: "replacement", Eff: [6]byte{43, 7, 3, 4}}
			ch.Equip[1] = replacement
			w.onUseItem(p.Session, useItemPacket(1, 0))
			next := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			if next.CelestialCytheraTier != 1 || ch.CelestialCytheraTier != 1 || next.Equip[1] != replacement || ch.Equip[1] != replacement || ch.Inv[1].Index != 0 {
				t.Fatal("reapplied milestone")
			}
		})
	}
}
