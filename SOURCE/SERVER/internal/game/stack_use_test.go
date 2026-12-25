package game

import (
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

const stackUseAmount = 5

// Each use of a stacked item spends exactly one unit, on both save paths.
func TestEachUseSpendsOneUnitOfAStack(t *testing.T) {
	catalog, volatiles := fairyDustCatalog(t)
	var err error
	if volatiles.Repliction, err = data.LoadRepliction("../../data/content/repliction.json", catalog.Items); err != nil {
		t.Fatal(err)
	}
	probe := &World{items: catalog.Items}
	var ids []uint16
	for id := range catalog.Items {
		// Entry tickets have their own test below.
		if rule, _, ok := volatiles.Rule(id); ok && probe.isStackableItem(id) &&
			rule.Action != "no_direct_use" && rule.Action != "instance_ticket" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	used, unused := map[string]int{}, map[uint16]bool{}
	for _, id := range ids {
		rule, _, _ := volatiles.Rule(id)
		for _, coordinated := range []bool{false, true} {
			w, p, _, _, base, q, release := criticalTreasuryFixture(t, 0)
			release()
			if !coordinated {
				w.criticalWrites = nil
			}
			w.items, w.skills, w.volatiles = catalog.Items, catalog.Skills, volatiles
			w.gameplay = model.DefaultGameplayConfig()
			p.Char.Score.Level = 200
			if rule.Action == "quest_reward" {
				p.Char.Evolution, p.Char.Score.Level = "mortal", rule.MinLevel
			}
			p.Char.Exp = progressionTable(p.Char)[p.Char.Score.Level]
			packet := prepareStackUse(w, p, id, rule)
			p.Char.Inv[0] = model.Item{Index: id, UID: "stack-source", Eff: [6]byte{effectAmount, stackUseAmount}}
			w.recalcPlayer(p.Char)
			setPlayerCurHP(p.Char, 1)
			setPlayerCurMP(p.Char, 1)
			if rule.CustomPattern {
				w.onUsePremiumFirework(p.Session, premiumFireworkPacket(0, p.X, p.Y, [16]byte{1}))
			} else {
				w.onUseItem(p.Session, packet)
			}
			if coordinated {
				deadline := time.Now().Add(2 * time.Second)
				for len(q.pending) != 0 && time.Now().Before(deadline) {
					w.processCriticalCompletions(1)
					time.Sleep(100 * time.Microsecond)
				}
				if len(q.pending) != 0 {
					t.Fatalf("item %d has no save result", id)
				}
				for len(base.entered) > 0 {
					<-base.entered
				}
			}
			left := itemStackAmount(p.Char.Inv[0])
			switch {
			case p.Char.Inv[0].Index == id && left == stackUseAmount-1:
				used[rule.Action]++
			case p.Char.Inv[0].Index == id && left == stackUseAmount:
				unused[id] = true
			default:
				t.Errorf("one use of %d %s (%s, coordinated %t) leaves item %d x%d", id, catalog.Items[id].Name,
					rule.Action, coordinated, p.Char.Inv[0].Index, left)
			}
		}
	}
	t.Logf("%d items, uses %v", len(ids), used)
	// The catalog gives these IDs no recovery value or no matching mount.
	refused := []uint16{499, 500, 2431, 2432, 2433, 2434, 2435, 3379, 3380}
	for _, id := range ids {
		if unused[id] != slices.Contains(refused, id) {
			t.Errorf("item %d %s: refused %t", id, catalog.Items[id].Name, unused[id])
		}
	}
}

// prepareStackUse meets the conditions of one item and returns its request.
func prepareStackUse(w *World, p *Player, id uint16, rule model.VolatileRule) []byte {
	packet := useItemPacket(0, 0)
	switch rule.Action {
	case "warp_saved":
		p.Char.SavedX, p.Char.SavedY = 1500, 1500
	case "hunting_teleport":
		binary.LittleEndian.PutUint32(packet[32:36], 1)
	case "mount", "mount_revive":
		mount := model.Item{Index: 2366}
		for index := uint16(model.MountBabyBase); index < 3000; index++ {
			if model.IsMount(index) && (rule.MountAction == "essence" && essenceMatchesMount(id, index) ||
				rule.MountAction == "feed" && feedMatchesMount(id, index)) {
				mount.Index = index
				break
			}
		}
		mount.SetMountLongev(20)
		mount.SetMountFood(10)
		if rule.Action == "mount" {
			mount.SetMountHP(1000)
		}
		p.Char.Equip[mountSlot], p.Char.Gold = mount, maxCharacterGold
	case "refine", "repliction":
		binary.LittleEndian.PutUint32(packet[20:24], placeEquip)
		for index := uint16(1); index < 6500; index++ {
			target := model.Item{Index: index}
			def, ok := w.items[index]
			if !ok || !isArmorSetPiece(def) || refinementLocked(def) || itemAbility(target, def, "EF_VOLATILE") != 0 ||
				itemAbility(target, def, "EF_NOSANC") != 0 {
				continue
			}
			if rule.Action == "repliction" {
				trial := target
				if _, err := w.applyRepliction(&trial, def, id); err != nil {
					continue
				}
			}
			for slot := 1; slot <= 5; slot++ {
				if def.Pos == 1<<slot {
					p.Char.Equip[slot] = target
					binary.LittleEndian.PutUint32(packet[24:28], uint32(slot))
					return packet
				}
			}
		}
	}
	return packet
}

func TestEntryTicketSpendsOneUnitOfAStack(t *testing.T) {
	stack := model.Item{Index: 100, UID: "entry-ticket", Eff: [6]byte{effectAmount, stackUseAmount}}
	for _, kind := range []string{"water", "shared"} {
		w, leader, _, _, _, backend, queue, _, release := criticalInstanceEntryFixture(t, kind, "commit")
		leader.Char.Inv[0] = stack
		w.onUseItem(leader.Session, useItemPacket(0, 0))
		awaitCriticalWrite(t, backend.entered)
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		if got := leader.Char.Inv[0]; got.Index != 100 || itemStackAmount(got) != stackUseAmount-1 {
			t.Errorf("%s ticket leaves item %d x%d", kind, got.Index, itemStackAmount(got))
		}
	}
	for _, tier := range []string{"normal", "mystic", "arcane"} {
		w, leader, _, _, clock := instanceTestWorld()
		clock.current = time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
		w.volatiles.Items[100] = scheduledNightmareTestRule(tier, 0)
		leader.Char.Inv[0] = stack
		w.onUseItem(leader.Session, useItemPacket(0, 0))
		if got := leader.Char.Inv[0]; got.Index != 100 || itemStackAmount(got) != stackUseAmount-1 {
			t.Errorf("%s ticket leaves item %d x%d", tier, got.Index, itemStackAmount(got))
		}
	}
}
