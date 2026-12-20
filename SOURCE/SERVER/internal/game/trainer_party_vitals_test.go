package game

import (
	"slices"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestTrainerRefinementPublishesChangedPartyVitalsAfterCommit(t *testing.T) {
	const root = "../../data/"
	quests, err := data.LoadQuests(root + "content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog(root+"catalog/itemlist.csv", root+"catalog/Itemname.csv", root+"catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	questIndex := slices.IndexFunc(quests.Quests, func(q model.QuestDef) bool { return q.ID == 16 })
	if questIndex < 0 {
		t.Fatal("Trainer III quest is absent")
	}
	trainer := quests.Quests[questIndex]
	for _, tc := range []struct {
		name      string
		equipment model.Item
		slot      int
		changed   bool
		rejected  bool
	}{
		{"max-health", model.Item{Index: 523}, 8, true, false},
		{"weapon-only", model.Item{Index: 816}, 6, false, false},
		{"already-refined", model.Item{Index: 523, Eff: [6]byte{43, 6}}, 8, false, false},
		{"rejected-save", model.Item{Index: 523}, 8, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			actor, _ := networkedTestPlayer(1, "Training", 2110, 2084)
			nearby, _ := networkedTestPlayer(2, "Near", 2111, 2084)
			far, _ := networkedTestPlayer(3, "Far", 2300, 2084)
			party := &Party{Members: []*Player{nearby, actor, far}}
			for _, p := range party.Members {
				p.Party = party
			}
			w := worldWithNetworkedPlayers(party.Members...)
			w.items = catalog.Items
			actor.Char.QuestsDone = []int32{15}
			actor.Char.Inv[0] = model.Item{Index: 453, UID: "trainer-key"}
			actor.Char.Equip[tc.slot] = tc.equipment
			w.recalcPlayer(actor.Char)
			before := currentPartyVitals(actor)
			claimCriticalTestPlayers(t, w, actor)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			if tc.rejected {
				backend.failure = criticalCertifiedRejection(t)
			}
			queue := newCriticalTestQueue(t, &criticalBatchOnlyStateTestStore{backend}, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.executeQuest(actor.Session, actor, &Mob{X: 2110, Y: 2083}, &trainer)
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 1 || write.character == nil || !questCompleted(&write.accounts[0].Chars[0], 16) ||
				itemSanc(write.accounts[0].Chars[0].Equip[tc.slot]) != 6 || questCompleted(actor.Char, 16) || currentPartyVitals(actor) != before {
				t.Fatal("refinement or quest state escaped its persistence fence")
			}
			for _, viewer := range party.Members {
				for _, packet := range readPvPTestPackets(t, viewer) {
					if wire.ParseHeader(packet).Type == wire.OpPartyAdd {
						t.Fatal("party received a refinement before acknowledgement")
					}
				}
			}
			release()
			result := awaitCriticalResult(t, queue)
			if tc.rejected && !store.IsWriteRejected(result.err) || !tc.rejected && result.err != nil {
				t.Fatalf("unexpected persistence result: %v", result.err)
			}
			w.applyCriticalCompletion(result)
			if questCompleted(actor.Char, 16) == tc.rejected || (currentPartyVitals(actor) != before) != tc.changed {
				t.Fatal("incorrect acknowledged quest state or public vitals")
			}
			for _, viewer := range party.Members {
				if tc.changed {
					checkL11Rows(t, viewer, party, 1)
					continue
				}
				for _, packet := range readPvPTestPackets(t, viewer) {
					if wire.ParseHeader(packet).Type == wire.OpPartyAdd {
						t.Fatalf("unchanged refinement sent a party row to %d", viewer.ID)
					}
				}
			}
		})
	}
}
