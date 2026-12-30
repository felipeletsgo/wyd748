package game

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestShoutMuteKeepsItemAndBlocksPublicationUntilExpiry(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	recipient, _ := networkedTestPlayer(2, "Recipient", 1000, 1000)
	w := worldWithNetworkedPlayers(sender, recipient)
	now := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	clock := newFakeClock(now)
	w.clock = clock
	st := &craftStore{}
	w.store = st
	item := model.Item{Index: magicTrumpet, UID: "shout-stack", Eff: [6]byte{effectAmount, 3}}
	sender.Char.Inv[0] = item
	w.staffOps.mutes = map[string]time.Time{accountSessionKey(sender.Account.Name): now.Add(time.Minute)}

	if !w.dispatchChatCommand(sender.Session, sender, "spk", "announcement") {
		t.Fatal("the command was not handled")
	}
	if sender.Char.Inv[0] != item || st.saves != 0 || recipient.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("the mute did not block payment and publication")
	}
	if notice := panelText(t, sender); !strings.HasPrefix(notice, "You are muted until") {
		t.Fatalf("unexpected mute notice: %q", notice)
	}
	clock.Advance(time.Minute)
	w.dispatchChatCommand(sender.Session, sender, "spk", "announcement")
	settleWrites(w)
	item.Eff[1] = 2 // One announcement spends one unit of the stack.
	if sender.Char.Inv[0] != item || st.saves != 1 || recipient.Session.QueuedPacketsForTest() != 1 {
		t.Fatal("expiry did not restore payment and publication to the existing audience")
	}
}

func TestShoutPublishesNativeNamedChatOnlyAfterPayment(t *testing.T) {
	for _, scenario := range []string{"success", "save failure", "missing item", "empty message"} {
		t.Run(scenario, func(t *testing.T) {
			sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
			// Shouts are global, not limited to the sender's local visibility.
			recipient, _ := networkedTestPlayer(2, "Recipient", 1000, 1000)
			w := worldWithNetworkedPlayers(sender, recipient)
			st := &craftStore{}
			w.store = st
			item := model.Item{Index: magicTrumpet}
			if scenario != "missing item" {
				sender.Char.Inv[0] = item
			}
			if scenario == "save failure" {
				st.err = errors.New("injected shout save failure")
			}
			text := "!literal announcement"
			if scenario == "empty message" {
				text = ""
			}
			w.executeShout(sender.Session, sender, text)
			settleWrites(w)
			if scenario != "success" {
				if recipient.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("unpaid/rejected shout reached a recipient")
				}
				if scenario != "missing item" && sender.Char.Inv[0] != item {
					t.Fatal("rejected shout consumed the item")
				}
				return
			}
			if st.saves != 1 || sender.Char.Inv[0].Index != 0 {
				t.Fatal("successful shout did not persist payment once")
			}
			pkt, ok := recipient.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessageShout ||
				wire.ParseHeader(pkt).ID != 0 || len(pkt) != 108 ||
				string(bytes.TrimRight(pkt[12:], "\x00")) != "[Sender]> "+text {
				t.Fatalf("recipient did not receive native green literal named chat: %x", pkt)
			}
			if recipient.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("shout broadcast duplicated")
			}
			// Item is gone: a repeated request must not publish again.
			w.executeShout(sender.Session, sender, text)
			if st.saves != 1 || recipient.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("repeated unpaid shout was accepted")
			}
		})
	}
}
