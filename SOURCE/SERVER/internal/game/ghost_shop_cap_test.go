package game

import (
	"bytes"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestHonorSchedulerCrossesCapOncePerLanguage(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		language     lang.Language
		sender, body string
	}{
		{lang.English, "Honor", "!You received 1 honor."},
		{lang.Portuguese, "Honra", "!Voc\xea recebeu 1 de honra."},
	} {
		t.Run(tc.language.Code(), func(t *testing.T) {
			w, p, fallback := handlerTestWorld(t)
			w.messages, w.language = catalog, tc.language
			claimCriticalTestPlayers(t, w, p)
			base := &criticalTestStore{entered: make(chan criticalWrite, 4)}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			start := time.Unix(1900000000, 0)
			w.clock = newFakeClock(start)
			p.SpecialCoins = map[string]uint32{honorCounter: model.MaxQuestCounter - 1}
			shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
			p.GhostShop = shop
			w.registerGhostShop(shop)
			defer w.clearGhostShopHonorState(shop)
			due := start.Add(ghostShopHonorInterval)
			w.tickGhostShopHonor(due)
			if len(q.pending) != 1 || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("missing or premature grant")
			}
			write := awaitCriticalWrite(t, base.entered)
			if write.character == nil || write.character.state.SpecialCoins[honorCounter] != model.MaxQuestCounter {
				t.Fatal("wrong durable honor")
			}
			res := awaitCriticalResult(t, q)
			if res.err != nil {
				t.Fatal(res.err)
			}
			w.applyCriticalCompletion(res)
			got, ok := p.Session.DequeuePacketForTest()
			want := wire.MessageWhisper(0, tc.sender, tc.body, 0)
			if !ok || !wire.Decrypt(got) || wire.ParseHeader(got).Type != wire.ParseHeader(want).Type || !bytes.Equal(got[12:], want[12:]) {
				t.Fatalf("gain letter %x want %x", got, want)
			}
			if counterBalance(p, honorCounter) != model.MaxQuestCounter {
				t.Fatal("missing cap grant")
			}
			for i, balance := range []uint32{model.MaxQuestCounter, model.MaxQuestCounter + 9} {
				p.SpecialCoins[honorCounter] = balance
				now := due.Add(time.Duration(3*(i+1)) * ghostShopHonorInterval)
				w.tickGhostShopHonor(now)
				w.tickGhostShopHonor(now)
				if counterBalance(p, honorCounter) != balance || !w.ghostShopHonorAt[shop].Equal(now.Add(ghostShopHonorInterval)) || len(q.pending) != 0 || len(base.entered) != 0 || fallback.saves != 0 || p.Session.QueuedPacketsForTest() != 0 {
					t.Fatalf("unexpected grant, write or schedule at %d", balance)
				}
			}
		})
	}
}
