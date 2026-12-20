package game

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestConfiguredPublicPortalSettlements(t *testing.T) {
	routes, err := data.LoadTeleports("../../data/world/teleports.ini")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) == 0 {
		t.Fatal("portal route table is empty")
	}
	type portalEntry struct {
		model.Teleport
		label string
	}
	var entries []portalEntry
	for _, route := range routes {
		entries = append(entries, portalEntry{route, route.Name})
		if isKefraHallEntrance(route) {
			for _, aliasX := range []uint16{2360, 2368} {
				alias := route
				alias.SourceX, alias.SourceY = aliasX, 3892
				entries = append(entries, portalEntry{alias, fmt.Sprintf("Kefra Hall alias %d", aliasX)})
			}
		}
	}
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []struct {
		channel uint8
		arrival string
	}{{1, "Voc\xea chegou a %s."}, {2, "You arrived at %s."}} {
		language := lang.ForChannel(locale.channel)
		for _, portal := range entries {
			t.Run(language.Code()+"/"+portal.label, func(t *testing.T) {
				p, session := networkedTestPlayer(1, "Traveller", portal.SourceX, portal.SourceY)
				w, fallback := economyWorld(p)
				w.terrain, w.teleports = terrain, routes
				w.channel, w.language, w.messages = locale.channel, language, catalog
				w.guilds.Wars.Kefra.Defeated = true
				if !w.claimAccountSession(session, p.Account.Name) {
					t.Fatal("account session claim failed")
				}
				p.SpecialCoins = map[string]uint32{
					kefraTicketCounter:        2,
					hiddenValleyAccessCounter: uint32(w.now().Add(time.Hour).Unix()),
				}
				p.Char.Gold = portal.Price + 1234
				gate, release := criticalGate(t)
				backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
				queue := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 2)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(queue)
				w.handle(command{s: session, pkt: inboundPacket(wire.OpReqTeleport, 16)})
				if session.QueuedPacketsForTest() != 0 {
					for _, packet := range readPvPTestPackets(t, p) {
						t.Logf("early packet %x: %q", wire.ParseHeader(packet).Type, bytes.TrimRight(packet[12:], "\x00"))
					}
					t.Fatal("request returned a packet before durable acknowledgement")
				}
				proposal := awaitCriticalWrite(t, backend.entered)
				ch := proposal.accounts[0].Chars[p.CharSlot]
				if ch.X != playerEntryX || ch.Y != playerEntryY || ch.Gold != 1234 {
					t.Fatalf("durable entry position and gold = (%d,%d), %d", ch.X, ch.Y, ch.Gold)
				}
				if city, bindable := bindableCityAt(portal.DestX, portal.DestY); bindable && playerHomeCity(&ch) != city {
					t.Fatalf("durable hometown = %d, want %d", playerHomeCity(&ch), city)
				}
				if p.X != portal.SourceX || p.Y != portal.SourceY || p.Char.Gold != portal.Price+1234 || p.SpecialCoins[kefraTicketCounter] != 2 {
					t.Fatal("the pending save changed live position, gold or tickets")
				}
				wantTickets := uint32(2)
				if portal.DestX == 2366 && portal.DestY == 3910 {
					wantTickets--
					if proposal.character == nil || proposal.character.uid != p.Char.UID || proposal.character.state.SpecialCoins[kefraTicketCounter] != wantTickets {
						t.Fatal("the Kefra debit and entry allowance must share the same save")
					}
				}
				release()
				w.applyCriticalCompletion(awaitCriticalResult(t, queue))
				if w.shuttingDown || p.X != portal.DestX || p.Y != portal.DestY || p.Char.X != p.X || p.Char.Y != p.Y ||
					p.Char.Gold != ch.Gold || p.SpecialCoins[kefraTicketCounter] != wantTickets || fallback.batchSaves != 0 || fallback.saves != 0 {
					t.Fatal("acknowledgement did not publish the saved position and balances")
				}
				name := lang.PortalDestination(portal.Name, language)
				if name == "" {
					t.Fatal("missing portal destination display name")
				}
				want := [][]byte{wire.ActionStop(p.ID, portal.DestX, portal.DestY), wire.UpdateEtc(p.ID, *p.Char), wire.MessagePanel(fmt.Sprintf(locale.arrival, name))}
				for _, packet := range readPvPTestPackets(t, p) {
					if len(want) > 0 && wire.ParseHeader(packet).Type == wire.ParseHeader(want[0]).Type && bytes.Equal(packet[12:], want[0][12:]) {
						want = want[1:]
					}
				}
				if len(want) != 0 {
					t.Fatalf("missing ordered warp, balance or %s receipt: %d frames remain", language.Code(), len(want))
				}
			})
		}
	}
}
