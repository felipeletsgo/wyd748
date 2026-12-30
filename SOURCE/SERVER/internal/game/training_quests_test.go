package game

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestTrainingCampInstalledQuests(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	quests, err := data.LoadQuests(filepath.Join(root, "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	w := newZoneTestWorld()
	w.items, w.questFile, w.npcs = catalog.Items, quests, npcs
	if err := w.validateWorldNPCReferences(); err != nil {
		t.Fatal(err)
	}
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	p.Char.UID = "training-quest-character"
	claimPlayers(w)
	st := &atomicCharStateMemoryStore{}
	w.store = st

	trainer := w.questsByNPC["treinador_ii"]
	if trainer == nil || trainer.ID != 15 || trainer.Rewards.Refine.Sanc != 6 {
		t.Fatal("Trainer II lost its installed quest or +6 limit")
	}
	p.Char.Score.Level = mortalBeginnerLevelLimit - 2
	for _, tc := range []struct {
		index uint16
		want  [6]byte
	}{
		{816, [6]byte{43, 6, 2, 54}},
		{847, [6]byte{43, 6, 60, 24}},
		{891, [6]byte{43, 6, 60, 24}},
	} {
		p.Char.QuestsDone = []int32{9}
		p.Char.Inv[0] = model.Item{Index: 452}
		p.Char.Equip[6] = model.Item{Index: tc.index}
		w.executeQuest(p.Session, p, &Mob{}, trainer)
		settleWrites(w)
		if p.Char.Equip[6].Eff != tc.want || !questCompleted(p.Char, 15) ||
			st.accountSnapshot.Chars[0].Equip[6].Eff != tc.want {
			t.Fatalf("incorrect training bonus for item %d: %+v", tc.index, p.Char.Equip[6])
		}
	}
	p.Char.Score.Level = 0
	for _, tc := range []struct {
		before, want [6]byte
	}{
		{[6]byte{43, 4, 60, 12}, [6]byte{43, 6, 60, 24}},
		{[6]byte{43, 4, 60, 32}, [6]byte{43, 6, 60, 32}},
		{[6]byte{43, 4, 2, 18}, [6]byte{43, 6, 2, 18, 60, 24}},
	} {
		item := model.Item{Index: 847, Eff: tc.before}
		if failure := w.refineQuestWeapon(&item, trainer.Rewards.Refine); failure != "" || item.Eff != tc.want {
			t.Fatalf("Glaive effects %v became %v, want %v (%s)", tc.before, item.Eff, tc.want, failure)
		}
	}

	emblem := w.questsByNPC["trainer_leader"]
	p.Char.Inv[0] = model.Item{Index: 524}
	w.executeQuest(p.Session, p, &Mob{}, emblem)
	settleWrites(w)
	if p.Char.Inv[0].Index != 1738 || !questCompleted(p.Char, 17) {
		t.Fatal("the Orc Emblem was not exchanged for the Lovers' Amulet")
	}
	for p.Session.QueuedPacketsForTest() != 0 {
		p.Session.DequeuePacketForTest()
	}
	p.Char.Inv[1] = model.Item{Index: 524}
	saves := st.atomicSaves
	w.executeQuest(p.Session, p, &Mob{}, emblem)
	last, _ := p.Session.DequeuePacketForTest()
	if st.atomicSaves != saves || p.Char.Inv[1].Index != 524 || !wire.Decrypt(last) ||
		!strings.Contains(string(last), w.msgFor(p, "_WG_Have_Already_Completed_Quest")) {
		t.Fatal("a repeated exchange must preserve the emblem and explain completion")
	}

	t.Run("Trainer III skips fairies and premium horses", func(t *testing.T) {
		trainer := w.questsByNPC["treinador_iii"]
		p.Char.Inv[0] = model.Item{Index: 453}
		p.Char.Equip[6] = model.Item{Index: 816}
		fairy := model.Item{Index: 3915, Eff: [6]byte{model.EffectNoTrade, 1}}
		horse := model.Item{Index: 3980}
		p.Char.Equip[fairySlot], p.Char.Equip[mountSlot] = fairy, horse
		w.executeQuest(p.Session, p, &Mob{}, trainer)
		settleWrites(w)
		if itemSanc(p.Char.Equip[6]) != 6 || !questCompleted(p.Char, 16) {
			t.Fatal("Trainer III did not refine the weapon and complete the quest")
		}
		if p.Char.Equip[fairySlot] != fairy || p.Char.Equip[mountSlot] != horse {
			t.Fatal("Trainer III modified the fairy or premium horse")
		}
	})

	groups, err := data.LoadChannelNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}
	terrain, err := data.LoadTerrain(filepath.Join(root, "world", "maps", "HeightMap.dat"),
		filepath.Join(root, "world", "maps", "AttributeMap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	w.terrain = terrain
	var unicorn *model.NPCDef
	for i := range npcs {
		if npcs[i].Name == "Unicornio" {
			unicorn = &npcs[i]
			break
		}
	}
	for _, group := range groups {
		if group.Enabled && group.Leader == "Unicornio" {
			w.spawnGroup(&generState{def: group, leader: unicorn, follower: unicorn})
			break
		}
	}
	if len(w.mobs) != 1 || w.mobs[0].X != 2110 || w.mobs[0].Y != 2083 {
		t.Fatalf("Unicornio did not spawn at the installed coordinates: %v", w.mobs)
	}
	request := useNPCPacket(w.mobs[0].ID)
	checked := make(map[uint16]bool)
	for _, target := range w.questsByNPC["unicornio"].Rewards.WeaponExchange {
		if checked[target] {
			continue
		}
		checked[target] = true
		def := w.items[target]
		if def.ReqLevel != 0 || def.ReqStr != 0 || def.ReqInt != 0 || def.ReqDex != 0 || def.ReqCon != 0 {
			t.Errorf("Sephira exchange output %d still has stat requirements", target)
		}
	}
	for _, index := range []uint16{816, 923} {
		p.Char.Inv = [64]model.Item{}
		input := model.Item{Index: index, UID: "training-weapon", Eff: [6]byte{43, 6, 2, 54}}
		p.Char.Equip[6] = input
		st.atomicErr = errors.New("write rejected")
		w.onUseNPC(p.Session, request)
		settleWrites(w)
		if p.Char.Equip[6] != input || p.Char.Inv[0].Index != 0 {
			t.Fatal("rejected exchange changed the weapon")
		}
		st.atomicErr = nil
		w.onUseNPC(p.Session, request)
		settleWrites(w)
		input.Index = 943
		if p.Char.Equip[6].Index != 0 || p.Char.Inv[0] != input || st.accountSnapshot.Chars[0].Inv[0] != input {
			t.Fatal("the installed NPC did not persist the expected Skull Bow")
		}
	}
}

func TestSephiraWeaponEquipRequirements(t *testing.T) {
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w := inlineWorld(&World{items: catalog.Items})
	for offset, mask := range [...]int{255, 255, 2, 5, 5, 10, 1, 1} {
		id := uint16(938 + offset)
		def := w.items[id]
		if staticAbility(def, "EF_CLASS") != mask || def.ReqLevel != 0 || def.ReqStr != 0 ||
			def.ReqInt != 0 || def.ReqDex != 0 || def.ReqCon != 0 {
			t.Errorf("item %d must require only class mask %d", id, mask)
		}
		for class := byte(0); class < 4; class++ {
			ch := &model.Char{Class: class, Score: testScore(model.Score{})}
			weapon := model.Item{Index: id, Eff: [6]byte{43, 6}}
			for _, slot := range []byte{6, 7} {
				want := mask&(1<<class) != 0 && (slot == 6 || id == 938 || id == 939)
				if w.canEquip(ch, weapon, slot) != want {
					t.Errorf("item %d class %d slot %d: want equippable=%t with zero stats", id, class, slot, want)
				}
			}
		}
	}
}

func TestTrainingCampStarterWeapons(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := data.LoadCharacterTemplates(filepath.Join(root, "content", "character_templates.json"), catalog.Items)
	if err != nil {
		t.Fatal(err)
	}
	w := newZoneTestWorld()
	w.items = catalog.Items
	for _, template := range templates.Classes {
		w.charTemplates[template.Class] = template
		if !w.isTrainingWeapon(template.Equip.Arma.Index) {
			t.Fatalf("class %d cannot use its starting weapon without Galford", template.Class)
		}
	}
	w.npcs, err = data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	w.questFile, err = data.LoadQuests(filepath.Join(root, "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.validateWorldNPCReferences(); err != nil {
		t.Fatal(err)
	}
	trainer := w.questsByNPC["treinador_ii"]
	expected := map[uint16][2]byte{
		801: {2, 54}, 802: {2, 54}, 816: {2, 54}, 817: {2, 54}, 831: {2, 54}, 832: {2, 54},
		846: {60, 24}, 847: {60, 24}, 861: {2, 54}, 862: {2, 54}, 876: {2, 54}, 877: {2, 54},
		891: {60, 24}, 892: {60, 24},
	}
	for index := range w.items {
		_, eligible := expected[index]
		if w.isTrainingWeapon(index) != eligible {
			t.Fatalf("unexpected training eligibility for item %d", index)
		}
	}
	for index, bonus := range expected {
		item := model.Item{Index: index}
		if failure := w.refineQuestWeapon(&item, trainer.Rewards.Refine); failure != "" ||
			item.Eff != [6]byte{43, 6, bonus[0], bonus[1]} {
			t.Fatalf("unexpected training reward for %d: %v (%s)", index, item.Eff, failure)
		}
	}
	// Neither a shop edit nor a template change can admit a higher grade.
	galford := w.npcDefByName("Galford")
	galford.Vende = append(galford.Vende, model.Item{Index: 923})
	w.charTemplates[0].Equip.Arma.Index = 941
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	st := &atomicCharStateMemoryStore{}
	w.store = st
	p.Char.QuestsDone = []int32{9}
	key := model.Item{Index: 452, UID: "second-gate-key"}
	p.Char.Inv[0] = key
	for _, index := range []uint16{0, 701, 803, 923, 941, 1701, 2635, 847} {
		if index == 847 {
			p.Char.Score.Level = mortalBeginnerLevelLimit - 1
		}
		original := model.Item{Index: index}
		p.Char.Equip[6] = original
		w.executeQuest(p.Session, p, &Mob{}, trainer)
		if p.Char.Equip[6] != original || p.Char.Inv[0] != key || questCompleted(p.Char, 15) || st.atomicSaves != 0 {
			t.Fatalf("rejected training changed state for %d at level %d", index, p.Char.Score.Level+1)
		}
	}
}

func TestTrainingCampRejectsInvalidWeaponChanges(t *testing.T) {
	rule := &model.QuestRefine{Slot: 6, Sanc: 6, DamageAdd: 54, MagicAdd: 24}
	w := newZoneTestWorld()
	w.charTemplates[0].Equip.Arma.Index = 816
	w.items = map[uint16]model.ItemDef{816: {Pos: 64, StaticEffects: []model.StaticEffect{
		{Name: "EF_WTYPE", Value: 101}, {Name: "EF_ITEMLEVEL", Value: 1},
	}}}
	for _, effects := range [][6]byte{{43, 7}, {43, 2, 3, 10, 60, 7}} {
		original := model.Item{Index: 816, Eff: effects}
		item := original
		if w.refineQuestWeapon(&item, rule) == "" || item != original {
			t.Fatal("unsupported refinement modified the weapon")
		}
	}

	var ch model.Char
	mappings := map[uint16]uint16{816: 943}
	for _, input := range []model.Item{
		{Index: 816, Eff: [6]byte{43, 5}},
		{Index: 816, Eff: [6]byte{43, 7}},
		{Index: 943, Eff: [6]byte{43, 6}},
	} {
		ch.Equip[6] = input
		if exchangeQuestWeapon(&ch, mappings) == "" || ch.Equip[6] != input || ch.Inv[0].Index != 0 {
			t.Fatal("unsupported exchange modified the weapon")
		}
	}
	input := model.Item{Index: 816, Eff: [6]byte{43, 6}}
	ch.Equip[6] = input
	for i := range ch.Inv {
		ch.Inv[i] = model.Item{Index: 400}
	}
	if exchangeQuestWeapon(&ch, mappings) != "_WG_Inventory_Full_3" || ch.Equip[6] != input {
		t.Fatal("a full inventory must preserve the equipped weapon")
	}
}

func TestTrainingCampPostgresExchange(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w := newZoneTestWorld()
	catalog, _ := fairyDustCatalog(t)
	w.items = catalog.Items
	w.npcs = []model.NPCDef{{Name: "Galford", Vende: []model.Item{{Index: 847}}}}
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	p.Account.Name, p.Account.PasswordHash = "training_pg", "test-only"
	p.Char.Name = "TrainingPG"
	weapon, err := materializeItem(model.Item{Index: 847})
	if err != nil {
		t.Fatal(err)
	}
	p.Char.Equip[6] = weapon
	p.Char.QuestsDone = []int32{9}
	p.Char.Inv[1] = model.Item{Index: 524}
	p.Char.Inv[2] = model.Item{Index: 452} // Trainer II checks the key without consuming it.
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	p.Account, err = st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	p.Char = &p.Account.Chars[0]
	w.store = st
	claimPlayers(w)

	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range file.Quests {
		if quest := &file.Quests[i]; quest.ID == 15 || quest.ID == 17 || quest.ID == 24 {
			w.executeQuest(p.Session, p, &Mob{}, quest)
			settleWrites(w)
		}
	}
	persisted, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	ch := &persisted.Chars[0]
	weapon.Index = 920
	weapon.Eff = [6]byte{43, 6, 60, 24}
	if !questCompleted(ch, 15) || !questCompleted(ch, 17) || questCompleted(ch, 24) || ch.Equip[6].Index != 0 ||
		ch.Inv[0].Index != 1738 || ch.Inv[1] != weapon || ch.Inv[2].Index != 452 {
		t.Fatalf("persisted rewards differ: quests=%v equip=%+v carry=%+v", ch.QuestsDone, ch.Equip[6], ch.Inv[:3])
	}
}

func TestL6FinalEligibleTrainingReward(t *testing.T) {
	quests, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	var trainer *model.QuestDef
	for i := range quests.Quests {
		if quests.Quests[i].ID == 16 {
			trainer = &quests.Quests[i]
		}
	}
	if trainer == nil {
		t.Fatal("missing quest 16")
	}
	catalog, _ := fairyDustCatalog(t)
	for _, mode := range []string{"confirm", "reject", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			claimCriticalTestPlayers(t, w, p)
			gate, release := criticalGate(t)
			defer release()
			backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 2))
			w.items = catalog.Items
			p.Char.Score.Level = 33
			p.Char.Evolution = "mortal"
			p.Char.QuestsDone = []int32{15}
			p.Char.Inv[0] = model.Item{Index: 453}
			p.Char.Equip[6] = model.Item{Index: 847, Eff: [6]byte{43, 9, 60, 24}}
			p.Char.Equip[7] = model.Item{Index: 816, Eff: [6]byte{43, 4}}
			p.Char.Equip[2] = model.Item{Index: 816, Eff: [6]byte{43, 76, 2, 30}}
			before := cloneCharacterState(p.Char)
			if mode == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			if mode == "unknown" {
				backend.failure = errors.New("quest uncertain")
			}
			q := w.criticalWrites.queue
			request := func() { w.executeQuest(p.Session, p, &Mob{}, trainer); settleWrites(w) }
			request()
			if len(q.pending) != 1 {
				t.Fatal("no quest write")
			}
			write := awaitCriticalWrite(t, backend.entered)
			next := write.accounts[0].Chars[p.CharSlot]
			if write.character == nil || !questCompleted(&next, 16) || questCompleted(p.Char, 16) || p.Char.Inv != before.Inv || next.Equip[6] != before.Equip[6] || next.Equip[2] != before.Equip[2] || itemSanc(next.Equip[7]) != 6 || countInventoryItem(&next, 4016) != 100 || countInventoryItem(&next, 453) != 1 {
				t.Fatalf("items %d key %d grade %d completed %t sidecar %t", countInventoryItem(&next, 4016), countInventoryItem(&next, 453), itemSanc(next.Equip[7]), questCompleted(&next, 16), write.character != nil)
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			if mode == "confirm" {
				request()
				if !questCompleted(p.Char, 16) || p.Char.Inv != next.Inv || p.Char.Equip != next.Equip || len(q.pending) != 0 {
					t.Fatal("reward repeated or lost")
				}
			} else if p.Char.Inv != before.Inv || p.Char.Equip != before.Equip || questCompleted(p.Char, 16) || p.PersistencePoisoned != (mode == "unknown") {
				t.Fatal("unconfirmed reward published")
			}
		})
	}
}

func TestL6TrainingFieldAdmission(t *testing.T) {
	quests, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, _ := fairyDustCatalog(t)
	checked := 0
	for _, quest := range quests.Quests {
		switch quest.ID {
		case 9, 15, 16, 17:
		default:
			continue
		}
		checked++
		t.Run(quest.NPC, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			w.items = catalog.Items
			p.Char.Evolution = "mortal"
			if quest.Requires.AfterQuest != 0 {
				p.Char.QuestsDone = []int32{int32(quest.Requires.AfterQuest)}
			}
			p.Char.Inv[0] = model.Item{Index: quest.Requires.Items[0].Index}
			p.Char.Equip[6] = model.Item{Index: 816}
			p.Char.Score.Level = 33
			if reason, ok := w.questRequirementsMet(p, &quest); !ok {
				t.Fatalf("34: %s", reason)
			}
			p.Char.Score.Level = 34
			if quest.ID == 17 {
				if reason, ok := w.questRequirementsMet(p, &quest); !ok {
					t.Fatalf("exterior: %s", reason)
				}
				return
			}
			if quest.Requires.MaxLevel != 33 {
				t.Fatal("wrong field limit")
			}
			quest.Requires.MaxLevel = 39
			if reason, ok := w.questRequirementsMet(p, &quest); ok || reason != newbieZoneMessage {
				t.Fatal("level 35 admitted by relaxed data")
			}
			p.Char.Score.Level = 33
			p.Char.Evolution = "arch"
			if !quest.Requires.MortalOnly {
				t.Fatal("training quest lacks the Mortal requirement")
			}
			quest.Requires.MortalOnly = false
			if reason, ok := w.questRequirementsMet(p, &quest); ok || reason != newbieZoneMessage {
				t.Fatalf("relaxed quest data: admitted=%t, reason=%q", ok, reason)
			}
		})
	}
	if checked != 4 {
		t.Fatal("missing trainer")
	}
}
