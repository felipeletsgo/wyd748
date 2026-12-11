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
	st := &atomicCharStateMemoryStore{}
	w.store = st

	trainer := w.questsByNPC["treinador_ii"]
	if trainer == nil || trainer.ID != 15 || trainer.Rewards.Refine.Sanc != 6 {
		t.Fatal("Trainer II lost its installed quest or +6 limit")
	}
	for _, tc := range []struct {
		index uint16
		want  [6]byte
	}{
		{816, [6]byte{43, 6, 2, 54}},
		{891, [6]byte{43, 6, 60, 24}},
	} {
		p.Char.QuestsDone = []int32{9}
		p.Char.Inv[0] = model.Item{Index: 452}
		p.Char.Equip[6] = model.Item{Index: tc.index}
		w.executeQuest(p.Session, p, &Mob{}, trainer)
		if p.Char.Equip[6].Eff != tc.want || !questCompleted(p.Char, 15) {
			t.Fatalf("incorrect training bonus for item %d: %+v", tc.index, p.Char.Equip[6])
		}
	}

	emblem := w.questsByNPC["trainer_leader"]
	p.Char.Inv[0] = model.Item{Index: 524}
	w.executeQuest(p.Session, p, &Mob{}, emblem)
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
		if p.Char.Equip[6] != input || p.Char.Inv[0].Index != 0 {
			t.Fatal("rejected exchange changed the weapon")
		}
		st.atomicErr = nil
		w.onUseNPC(p.Session, request)
		input.Index = 943
		if p.Char.Equip[6].Index != 0 || p.Char.Inv[0] != input || st.accountSnapshot.Chars[0].Inv[0] != input {
			t.Fatal("the installed NPC did not persist the expected Skull Bow")
		}
	}
}

func TestTrainingCampRejectsInvalidWeaponChanges(t *testing.T) {
	rule := &model.QuestRefine{Slot: 6, Sanc: 6, DamageAdd: 54, MagicAdd: 24}
	def := model.ItemDef{Pos: 64, StaticEffects: []model.StaticEffect{{Name: "EF_WTYPE", Value: 101}}}
	for _, effects := range [][6]byte{{43, 7}, {43, 2, 3, 10, 60, 7}} {
		original := model.Item{Index: 816, Eff: effects}
		item := original
		if refineQuestWeapon(&item, def, rule) == "" || item != original {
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
	p := addZonePlayer(w, 1, 2110, 2084, 500)
	p.Account.Name, p.Account.PasswordHash = "training_pg", "test-only"
	p.Char.Name = "TrainingPG"
	weapon, err := materializeItem(model.Item{Index: 816, Eff: [6]byte{43, 6, 2, 54}})
	if err != nil {
		t.Fatal(err)
	}
	p.Char.Equip[6] = weapon
	p.Char.Inv[1] = model.Item{Index: 524}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	p.Account, err = st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	p.Char = &p.Account.Chars[0]
	w.store = st

	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range file.Quests {
		if quest := &file.Quests[i]; quest.ID == 17 || quest.ID == 24 {
			w.executeQuest(p.Session, p, &Mob{}, quest)
		}
	}
	persisted, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	ch := &persisted.Chars[0]
	weapon.Index = 943
	if !questCompleted(ch, 17) || questCompleted(ch, 24) || ch.Equip[6].Index != 0 ||
		ch.Inv[0].Index != 1738 || ch.Inv[1] != weapon {
		t.Fatalf("persisted rewards differ: quests=%v equip=%+v carry=%+v", ch.QuestsDone, ch.Equip[6], ch.Inv[:2])
	}
}
