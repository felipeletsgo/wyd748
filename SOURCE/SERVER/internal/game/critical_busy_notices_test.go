package game

import (
	"encoding/binary"
	"reflect"
	"slices"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func assertLocalizedBusyPanel(t *testing.T, p *Player, text string) {
	t.Helper()
	encoded, err := charmap.Windows1252.NewEncoder().String(text)
	if err != nil {
		t.Fatal(err)
	}
	assertCriticalPickupPacket(t, p, wire.MessagePanel(encoded))
}

func TestCriticalGhostShopBusyNoticeUnderQueuePressure(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		channel uint8
		message string
	}{
		{1, "Não foi possível enviar a venda. Tente novamente."},
		{2, "The sale could not be submitted. Please try again."},
	} {
		language := lang.ForChannel(tc.channel)
		t.Run(language.Code(), func(t *testing.T) {
			w, buyer, seller, shop, fallback, backend, queue, release := criticalGhostShopFixture(t, 1, 0, false)
			w.channel, w.language, w.messages = tc.channel, language, catalog
			if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{seller.Account}}, func(criticalPersistenceResult) error { return nil }); err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, backend.entered)
			beforeBuyer, beforeSeller, beforeShop := accountStateSnapshot(buyer.Account), accountStateSnapshot(seller.Account), *shop
			filler := wire.MessagePanel("Queued before the purchase")
			queued := buyer.Session.QueueCapacity() - 2
			for range queued {
				if !buyer.Session.TrySend(slices.Clone(filler)) {
					t.Fatal("could not fill buyer output")
				}
			}
			for range 2 {
				w.handle(command{s: buyer.Session, pkt: criticalGhostShopRequest(buyer, shop, 0)})
			}
			if buyer.Session.IsClosed() || buyer.Session.QueuedPacketsForTest() != buyer.Session.QueueCapacity() {
				t.Fatal("each decision must fill one remaining queue slot")
			}
			for range queued {
				assertCriticalPickupPacket(t, buyer, filler)
			}
			for range 2 {
				assertLocalizedBusyPanel(t, buyer, tc.message)
			}
			if len(queue.pending) != 1 {
				t.Fatal("refused purchase queued persistence beside the held seller save")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			w.resumeCriticalDeferredCommands(8)
			if w.shuttingDown || len(queue.pending) != 0 || len(backend.entered) != 0 || w.criticalDeferredCount != 0 ||
				buyer.Session.QueuedPacketsForTest() != 0 || seller.Session.QueuedPacketsForTest() != 0 ||
				!reflect.DeepEqual(accountStateSnapshot(buyer.Account), beforeBuyer) ||
				!reflect.DeepEqual(accountStateSnapshot(seller.Account), beforeSeller) || *shop != beforeShop ||
				fallback.saves != 0 || fallback.batchSaves != 0 {
				t.Fatal("refused purchases changed the listing, accounts or output after the seller save")
			}
			w.handle(command{s: buyer.Session, pkt: criticalGhostShopRequest(buyer, shop, 0)})
			awaitCriticalWrite(t, backend.entered)
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			if buyer.Char.Gold != 750 || seller.Account.CargoGold != 1150 || buyer.Char.Inv[0] != beforeShop.Items[0] || seller.GhostShop != nil {
				t.Fatal("a fresh purchase did not settle the original offer exactly once")
			}
		})
	}
}

func TestPartyLegacyBusyNoticeAndStaleActionsDuringPeerSave(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		channel      uint8
		busy, expiry string
	}{
		{1, "Um membro do grupo está ocupado. Tente novamente.", "O convite para o grupo expirou."},
		{2, "A party member is busy. Try again.", "The party invitation expired."},
	} {
		language := lang.ForChannel(tc.channel)
		t.Run(language.Code(), func(t *testing.T) {
			leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
			member, _ := networkedTestPlayer(2, "Member", 2101, 2100)
			invitee, _ := networkedTestPlayer(3, "Invitee", 2102, 2100)
			w := worldWithNetworkedPlayers(leader, member, invitee)
			w.channel, w.language, w.messages = tc.channel, language, catalog
			party := &Party{Members: []*Player{leader, member}}
			w.identifyParty(party)
			party.publish(nil)
			leader.Party, member.Party = party, party
			view := party.view
			invitee.InviteFrom, invitee.InviteUntil = leader.ID, w.now().Add(partyInviteTTL)
			expiry := invitee.InviteUntil
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			queue := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{member.Account}}, func(criticalPersistenceResult) error { return nil }); err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, backend.entered)
			partyInviteForTest(w, leader, invitee)
			assertLocalizedBusyPanel(t, leader, tc.busy)
			partyAcceptForTest(w, invitee, leader, leader.Char.Name)
			assertLocalizedBusyPanel(t, invitee, tc.busy)
			partyAcceptForTest(w, invitee, member, member.Char.Name)
			assertLocalizedBusyPanel(t, invitee, tc.expiry)
			w.handle(command{s: leader.Session, pkt: partyRemoveRequest(uint32(member.ID))})
			assertLocalizedBusyPanel(t, leader, tc.busy)
			w.handle(command{s: leader.Session, pkt: partyRemoveRequest(uint32(invitee.ID))})
			join := wire.PartyManagerRequest{ID: 1, Action: wire.PartyJoin, Group: party.group, View: view}
			w.handle(command{s: invitee.Session, pkt: partyManagerPacket(join)})
			if invitee.Session.QueuedPacketsForTest() != 1 {
				t.Fatal("directory join must emit exactly one status response")
			}
			if packet := readPartyManagerPacket(t, invitee); packet[14] != wire.PartyBusy || binary.LittleEndian.Uint32(packet[16:]) != join.ID {
				t.Fatal("directory join did not report a busy party")
			}
			if invitee.InviteFrom != leader.ID || !invitee.InviteUntil.Equal(expiry) {
				t.Fatal("refused actions changed the valid invitation")
			}
			invitee.InviteUntil = w.now().Add(-time.Second)
			partyAcceptForTest(w, invitee, leader, leader.Char.Name)
			assertCriticalPickupPacket(t, invitee, wire.PartyRemove(0))
			assertLocalizedBusyPanel(t, invitee, tc.expiry)
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			w.resumeCriticalDeferredCommands(8)
			if !slices.Equal(party.Members, []*Player{leader, member}) || leader.Party != party || member.Party != party ||
				party.view != view || invitee.Party != nil || invitee.InviteFrom != 0 || !invitee.InviteUntil.IsZero() ||
				leader.Session.QueuedPacketsForTest() != 0 || member.Session.QueuedPacketsForTest() != 0 ||
				invitee.Session.QueuedPacketsForTest() != 0 || len(queue.pending) != 0 || w.criticalDeferredCount != 0 || w.shuttingDown {
				t.Fatal("refusal published extra frames or replayed a stale party action")
			}
		})
	}
}
