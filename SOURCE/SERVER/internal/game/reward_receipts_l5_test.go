package game

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL5ReceiptsQuizTerminalAdmission(t *testing.T) {
	w, p, _, queue := criticalQuizWorld(t, nil, nil, 2)
	startTestQuiz(t, w)
	e := w.quiz
	participant := e.participants[p.Session]
	answer := quizResponse(p, participant)
	// Fail the coordinator's player binding, after the quiz has checked the answer.
	delete(w.playersByID, p.ID)
	w.onQuizAnswer(p.Session, answer)
	w.onQuizAnswer(p.Session, answer)
	if !participant.answered || !e.claimed[participant.account] || e.status.Correct != 1 || e.status.DeliveryFailures != 1 || len(queue.pending) != 0 || p.Char.Inv[0].Index != 0 {
		t.Fatalf("terminal refusal did not settle once: %+v", e.status)
	}
}

func TestL5ReceiptsMedalDeferredRecipient(t *testing.T) {
	w, back, a, b, clock := scheduledWarWorld(t, "2026-10-19 22:00")
	prepareWarMedalPlayer(w, a)
	prepareWarMedalPlayer(w, b)
	w.guilds.Wars.Medals = []model.WarMedalClaim{
		{Event: "rotation", Account: a.Account.Name, CharacterUID: a.Char.UID, Item: model.WarMedalRed},
		{Event: "rotation", Account: b.Account.Name, CharacterUID: b.Char.UID, Item: model.WarMedalGold},
	}
	back.err = errors.New("injected rejection")
	if err := settled(w, w.deliverWarMedal()); err != nil || len(w.guilds.Wars.Medals) != 2 {
		t.Fatal("a refused save consumed the claim", err)
	}
	back.err = nil
	if err := settled(w, w.deliverWarMedal()); err != nil || len(w.guilds.Wars.Medals) != 1 || b.Char.Inv[0].Index != model.WarMedalGold || a.Char.Inv[0].Index == model.WarMedalRed {
		t.Fatalf("eligible recipient skipped: %v", err)
	}
	if err := w.deliverWarMedal(); err != nil || len(w.guilds.Wars.Medals) != 1 {
		t.Fatalf("backoff bypassed: %v", err)
	}
	clock.Advance(time.Second)
	if err := settled(w, w.deliverWarMedal()); err != nil || len(w.guilds.Wars.Medals) != 0 || a.Char.Inv[0].Index != model.WarMedalRed {
		t.Fatalf("claim not recovered: %v", err)
	}
}

func TestL5ReceiptsRuneSplitLocalized(t *testing.T) {
	w, p, _, _, _ := instanceTestWorld()
	w.uxmal = &model.VolatileInstance{Uxmal: &model.VolatileUxmal{TicketItem: 5134}}
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	w.messages = catalog
	before := *p.Char
	p.Char.Inv[0] = model.Item{Index: 5134}
	drops := []*GroundItem{{OwnerUID: p.Char.UID, Item: model.Item{Index: 1700}}}
	for _, ln := range []lang.Language{lang.English, lang.Portuguese} {
		w.language = ln
		drainPackets(p)
		w.publishRuneReward(p, &before, drops)
		n := 0
		for buf, ok := p.Session.DequeuePacketForTest(); ok; buf, ok = p.Session.DequeuePacketForTest() {
			if !wire.Decrypt(buf) {
				t.Fatal("invalid packet")
			}
			if wire.ParseHeader(buf).Type != wire.OpMessagePanel {
				continue
			}
			n++
			key := "_WG_Rune_Floor_Ticket_Stored"
			expected, ok := catalog.Raw(ln, key)
			if !ok || !bytes.Equal(bytes.TrimRight(buf[12:], "\x00"), []byte(expected)) {
				t.Fatal("wrong locale receipt")
			}
		}
		if n != 1 {
			t.Fatalf("got %d panels", n)
		}
	}
}

func TestRuneRewardReceiptsMatchAcknowledgedInventoryAndFloor(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	const runeID, ticketID = 7001, 5134
	for _, channel := range []uint8{1, 2} {
		language := lang.ForChannel(channel)
		for _, tc := range []struct {
			name, leaderKey, memberKey string
			leaderSlots, memberSlots   int
			rejected                   bool
		}{
			{"stored", "_WG_Rune_Both_Stored", "_WG_Rune_Track_Completed_Rune_Received", 2, 1, false},
			{"ticket-on-floor", "_WG_Rune_Ticket_Floor", "_WG_Rune_Floor", 1, 0, false},
			{"both-on-floor", "_WG_Rune_Both_Floor", "_WG_Rune_Track_Completed_Rune_Received", 0, 1, false},
			{"rejected-floor-grant", "", "", 0, 0, true},
		} {
			t.Run(language.Code()+"/"+tc.name, func(t *testing.T) {
				w, leader, member, _, clock := uxmalTestWorld()
				w.channel, w.language, w.messages = channel, language, catalog
				w.rng = zeroRNG{}
				inst := &ItemInstance{
					Config: *w.uxmal, RuntimeID: "uxmal:0:0", LeaderID: leader.ID,
					MemberIDs: []uint16{leader.ID, member.ID},
				}
				w.itemInstances[inst.RuntimeID] = inst
				w.rebuildPlayerInstanceIndex()
				claimCriticalTestPlayers(t, w, leader, member)
				// The room is already active, so its entry ticket has been consumed.
				leader.Char.Inv[0] = model.Item{}
				for _, recipient := range []struct {
					p     *Player
					slots int
				}{{leader, tc.leaderSlots}, {member, tc.memberSlots}} {
					for slot := recipient.slots; slot < model.PlayerCarrySlots; slot++ {
						recipient.p.Char.Inv[slot] = model.Item{Index: 400}
					}
				}
				beforeLeader, beforeMember := leader.Char.Inv, member.Char.Inv
				gate, release := criticalGate(t)
				backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
				if tc.rejected {
					backend.failure = criticalCertifiedRejection(t)
				}
				queue := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{backend}}, 1, 2)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(queue)
				if !w.grantUxmalRewards(inst, clock.Now()) {
					t.Fatal("reward was not submitted")
				}
				write := awaitCriticalWrite(t, backend.entered)
				if len(write.accounts) != 2 || write.instances == nil || inst.RewardGranted ||
					leader.Char.Inv != beforeLeader || member.Char.Inv != beforeMember ||
					leader.Session.QueuedPacketsForTest() != 0 || member.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("reward receipt or inventory escaped its persistence fence")
				}
				for _, drop := range w.groundItems {
					if !drop.criticalReserved() {
						t.Fatal("floor reward could be collected before acknowledgement")
					}
				}
				release()
				w.applyCriticalCompletion(awaitCriticalResult(t, queue))
				if tc.rejected {
					if inst.RewardGranted || len(w.groundItems) != 0 || leader.Char.Inv != beforeLeader || member.Char.Inv != beforeMember ||
						leader.Session.QueuedPacketsForTest() != 0 || member.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("certified rejection left a reward or success receipt")
					}
					return
				}
				if !inst.RewardGranted || w.shuttingDown {
					t.Fatal("confirmed reward was not installed")
				}
				for _, recipient := range []struct {
					p     *Player
					key   string
					slots int
					items []uint16
				}{{leader, tc.leaderKey, tc.leaderSlots, []uint16{runeID, ticketID}},
					{member, tc.memberKey, tc.memberSlots, []uint16{runeID}}} {
					p := recipient.p
					expected, ok := catalog.Raw(language, recipient.key)
					if !ok {
						t.Fatalf("missing receipt %s", recipient.key)
					}
					panels := 0
					for _, packet := range readPvPTestPackets(t, p) {
						if wire.ParseHeader(packet).Type == wire.OpMessagePanel {
							panels++
							actual := bytes.TrimRight(packet[12:], "\x00")
							if !bytes.Equal(actual, []byte(expected)) {
								t.Fatalf("player %d receipt = %q, want %q", p.ID, actual, expected)
							}
						}
					}
					if panels != 1 {
						t.Fatalf("player %d received %d panels", p.ID, panels)
					}
					for index, itemID := range recipient.items {
						if index < recipient.slots {
							item := p.Char.Inv[index]
							if item.Index != itemID || item.UID == "" || itemID == ticketID && itemSanc(item) != 1 {
								t.Fatalf("stored reward at slot %d has incorrect identity or refinement", index)
							}
							continue
						}
						var chosen *GroundItem
						for _, drop := range w.groundItems {
							if drop.Item.Index == itemID && drop.OwnerUID == p.Char.UID {
								if chosen != nil {
									t.Fatal("duplicate floor reward for the same recipient")
								}
								chosen = drop
							}
						}
						if chosen == nil || chosen.Item.UID == "" || chosen.InstanceID != inst.RuntimeID ||
							itemID == ticketID && itemSanc(chosen.Item) != 1 {
							t.Fatalf("floor reward %d has incorrect owner, identity or refinement", itemID)
						}
						p.Char.Inv[index] = model.Item{}
						w.handle(command{s: p.Session, pkt: criticalPickupRequest(chosen.ID, index)})
						pickup := awaitCriticalWrite(t, backend.entered)
						if pickup.accounts[0].Chars[p.CharSlot].Inv[index] != chosen.Item ||
							p.Char.Inv[index].Index != 0 || p.Session.QueuedPacketsForTest() != 0 {
							t.Fatal("pickup did not stage the exact reward before responding")
						}
						w.applyCriticalCompletion(awaitCriticalResult(t, queue))
						if p.Char.Inv[index] != chosen.Item || w.groundItems[chosen.ID] != nil {
							t.Fatal("acknowledged pickup did not exchange the floor item for its inventory slot")
						}
						confirmations := 0
						for _, packet := range readPvPTestPackets(t, p) {
							if wire.ParseHeader(packet).Type == wire.OpCNFGetItem {
								confirmations++
							}
						}
						if confirmations != 1 {
							t.Fatalf("pickup confirmations = %d", confirmations)
						}
					}
				}
				if len(w.groundItems) != 0 {
					t.Fatal("unexpected uncollected reward")
				}
			})
		}
	}
}
