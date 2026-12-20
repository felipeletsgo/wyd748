package game

import (
	"bytes"
	"testing"
	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL19PriestAndItemMessages(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	var priest *model.QuestDef
	for i := range quests.Quests {
		if quests.Quests[i].ID == 10 {
			priest = &quests.Quests[i]
		}
	}
	if priest == nil || priest.NPC != "Blessing_Priest" || len(priest.Dialogue) != 3 {
		t.Fatal("missing priest dialogue")
	}
	for _, tc := range []struct {
		locale       lang.Language
		lines        [3]string
		denial, item string
	}{
		{lang.English, [3]string{"Kneel, and the god will look east with you. The trolls wait there.", "The blessing is not given. It is survived.", "Step forward if you seek the blessing."}, "Bless of the God is for a Mortal between levels 70 and 74.", "Item use is unavailable. Please try again later."},
		{lang.Portuguese, [3]string{"Ajoelhe-se, e o deus olhará para o leste com você. Os trolls esperam lá.", "A bênção não é dada. É sobrevivida.", "Aproxime-se se quiser receber a bênção."}, "A Bênção do Deus é para um Mortal entre os níveis 70 e 74.", "O uso de itens está indisponível. Tente novamente mais tarde."},
	} {
		p, _ := networkedTestPlayer(1, "Hero", 1100, 1500)
		w := worldWithNetworkedPlayers(p)
		w.messages, w.language = catalog, tc.locale
		p.Char.Evolution = "mortal"
		for _, level := range []uint32{68, 69, 73, 74} {
			p.Char.Score.Level = level
			reason, ok := w.questRequirementsMet(p, priest)
			if ok != (level == 69 || level == 73) || !ok && w.trFor(p, questBlockedMessage(priest, reason)) != lang.Encode(tc.denial) {
				t.Errorf("level %d locale %v reason %q", level, tc.locale, reason)
			}
			for i, line := range priest.Dialogue {
				if got := w.trFor(p, line); got != lang.Encode(tc.lines[i]) {
					t.Errorf("line %d got %q", i, got)
				}
			}
		}
		p.Char.Inv[0] = model.Item{}
		for _, action := range []string{"refine", "refine_set", "tint", "untint", "repliction"} {
			w.admitEquipmentConsumable(p, 0, useItemRequest{}, model.VolatileRule{Action: action})
			packets := readPvPTestPackets(t, p)
			if len(packets) != 2 {
				t.Fatalf("%s packet count %d", action, len(packets))
			}
			for i, want := range [][]byte{wire.SendItem(p.ID, placeInv, 0, p.Char.Inv[0]), wire.MessagePanel(lang.Encode(tc.item))} {
				if !bytes.Equal(packets[i][4:8], want[4:8]) || !bytes.Equal(packets[i][12:], want[12:]) {
					t.Errorf("%s locale %v packet %d", action, tc.locale, i)
				}
			}
		}
	}
}

func TestL19PortuguesePriestAndStaleSlotWire(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := networkedTestPlayer(7, "Visitor", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.messages, w.language, w.rng = catalog, lang.Portuguese, fixedRNG{value: 2}
	p.Char.Evolution = "mortal"
	p.Char.Score.Level = 50
	for i := range quests.Quests {
		q := &quests.Quests[i]
		if q.ID == 10 {
			w.executeQuest(p.Session, p, &Mob{ID: 500, X: p.X, Y: p.Y}, q)
			break
		}
	}
	p.Char.Inv[3] = model.Item{Index: 413}
	delete(w.playersByID, p.ID)
	w.admitEquipmentConsumable(p, 3, useItemRequest{}, model.VolatileRule{Action: "refine_set"})
	packets := readPvPTestPackets(t, p)
	if len(packets) != 4 {
		t.Fatalf("got %d packets", len(packets))
	}
	for i, want := range [][]byte{
		wire.MessageChat(500, "Aproxime-se se quiser receber a b\xean\xe7\xe3o."),
		wire.MessagePanel("A B\xean\xe7\xe3o do Deus \xe9 para um Mortal entre os n\xedveis 70 e 74."),
		wire.SendItem(p.ID, placeInv, 3, model.Item{Index: 413}),
		wire.MessagePanel("O uso de itens est\xe1 indispon\xedvel. Tente novamente mais tarde."),
	} {
		if !bytes.Equal(packets[i][4:8], want[4:8]) || !bytes.Equal(packets[i][12:], want[12:]) {
			t.Errorf("packet %d got %q", i, packets[i][12:])
		}
	}
}
