package game

import (
	"errors"
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestInvitationAccountWriteOwnership(t *testing.T) {
	for _, action := range []string{"home", "ticket", "tiny", "lindy", "ehre", "gamble", "guild", "guild gold"} {
		for _, outcome := range []string{"commit", "reject", "pair", "mismatch", "incoming", "unknown"} {
			t.Run(action+"/"+outcome, func(t *testing.T) {
				var w *World
				var p *Player
				var backend *criticalTestStore
				var q *criticalPersistence
				var release, submit func()
				cancelOnSuccess := false
				switch action {
				case "home", "ticket", "tiny":
					var req combineRequest
					w, p, _, backend, q, req, _, release = criticalTinyFixture(t, true, true)
					switch action {
					case "home":
						submit = func() { w.bindPlayerHomeCityIndex(p, 1); settleWrites(w) }
					case "ticket":
						configureCriticalNative(w, p, criticalNativeCases()[1])
						submit = func() { w.handle(command{s: p.Session, pkt: criticalNativeRequest(p)}); settleWrites(w) }
						cancelOnSuccess = true
					case "tiny":
						submit = func() { w.onCombineTiny(p.Session, criticalTinyRequest(p.ID, req)); settleWrites(w) }
						cancelOnSuccess = true
					}
				case "lindy":
					var req combineRequest
					w, p, _, backend, q, req, _, release = criticalLindyFixture(t, archLockLevel355)
					submit = func() { w.onCombineLindy(p.Session, criticalLindyRequest(p, req)); settleWrites(w) }
				case "ehre":
					tc := advancedCraftCases()[0]
					var req combineRequest
					w, p, _, backend, q, req, _, release = criticalAdvancedFixture(t, tc)
					submit = func() {
						w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, req, tc.artisan)})
					}
				case "gamble":
					w, p, _, backend, q, _, release = criticalGambleFixture(t, [3]byte{1, 2, 3})
					submit = func() { w.onDoJackpotBet(p.Session, criticalGambleRequest(p, 1000)); settleWrites(w) }
					cancelOnSuccess = true
				case "guild":
					w, p, _, backend, q, release = criticalGuildCreateFixture(t)
					submit = func() { w.guildCommandCreate(p.Session, p, "Created"); settleWrites(w) }
				case "guild gold":
					w, p, _, _, backend, q, release = criticalTreasuryFixture(t, 100)
					submit = func() { _ = queueGuildGold(w, p, 100); settleWrites(w) }
				}
				peer := criticalTinyTradePeer(t, w, p)
				p.Trade.id, peer.Trade.id = 97, 97
				switch outcome {
				case "mismatch":
					peer.Trade.id++
				case "incoming":
					peer.Trade = &TradeState{OpponentID: p.ID, id: 97, ExpiresAt: w.now().Add(time.Minute), invitation: tradeInviteRecipient{session: p.Session, character: p.Char, characterUID: p.Char.UID}}
					p.Trade, p.incomingTrade = nil, peer.Trade
				case "commit", "reject", "unknown":
					p.Trade = &TradeState{OpponentID: peer.ID, id: 97, ExpiresAt: w.now().Add(time.Minute), invitation: tradeInviteRecipient{session: peer.Session, character: peer.Char, characterUID: peer.Char.UID}}
					peer.Trade, peer.incomingTrade = nil, p.Trade
				}
				if outcome == "reject" {
					backend.failure = criticalCertifiedRejection(t)
				}
				if outcome == "unknown" {
					backend.failure = errors.New("lost receipt")
				}
				original := p.Trade
				submit()
				if outcome == "mismatch" {
					if len(q.pending) != 0 || p.Trade != original {
						t.Fatal("mismatched trade accepted or closed")
					}
					return
				}
				if len(q.pending) != 1 {
					t.Fatal("missing account write")
				}
				proposal := awaitCriticalWrite(t, backend.entered)
				want := 1
				if outcome == "pair" {
					want = 2
				}
				if len(proposal.accounts) != want || w.criticalPlayerReserved(peer) != (want == 2) || p.Trade != original {
					t.Fatal("wrong participants or premature close")
				}
				release()
				result := awaitCriticalResult(t, q)
				if (result.err != nil) != (outcome == "reject" || outcome == "unknown") {
					t.Fatalf("unexpected persistence result %v", result.err)
				}
				w.applyCriticalCompletion(result)
				if outcome == "unknown" {
					if !p.PersistencePoisoned || !w.criticalPlayerReserved(p) || w.criticalPlayerReserved(peer) {
						t.Fatal("wrong uncertain participant")
					}
					return
				}
				if outcome == "incoming" {
					if p.incomingTrade == nil || p.incomingTrade != peer.Trade {
						t.Fatal("unrelated sender changed")
					}
				}
				if len(q.pending) != 0 || p.PersistencePoisoned {
					t.Fatal("unsettled write")
				}
				if cancelOnSuccess && original != nil && outcome != "reject" {
					if p.Trade != nil || peer.incomingTrade != nil || peer.Trade != nil {
						t.Fatal("trade was not closed")
					}
				} else if p.Trade != original || want == 1 && peer.incomingTrade != original {
					t.Fatal("invitation or exchange lost")
				}
				if action == "home" && (playerHomeCity(p.Char) == 1) != (outcome != "reject") {
					t.Fatal("wrong city after settlement")
				}
			})
		}
	}
}
func TestInvitationEventAndGuildSettlement(t *testing.T) {
	for _, action := range []string{"ox", "join", "odin"} {
		for _, outcome := range []string{"commit", "reject", "unknown"} {
			t.Run(action+"/"+outcome, func(t *testing.T) {
				var w *World
				var p *Player
				var backend *criticalTestStore
				var q *criticalPersistence
				var submit, release func()
				var charge uint32
				var recipient *Player
				want := 1
				switch action {
				case "ox":
					w, _ = colosseumWorld(t, time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
					runOXEvent(w, "start", true)
					p = oxTestPlayer(w, 1, 1340, 1460)
					p.Char.Inv[2] = model.Item{Index: 1737, UID: "ox-invite"}
					backend, q, release = oxCriticalStore(t, w, "commit")
					submit = func() { w.onUseItem(p.Session, useItemPacket(2, 0)); settleWrites(w) }
				case "join":
					f := criticalGuildJoinFixture(t, 0)
					w, p, backend, q, release, submit = f.w, f.actor, f.base, f.q, f.release, f.request
					charge = f.cost()
					recipient = f.target
					want = 2
				case "odin":
					var req combineRequest
					var tc advancedCraftCase
					for _, c := range advancedCraftCases() {
						if c.artisan == "Odin" {
							tc = c
							break
						}
					}
					w, p, _, backend, q, req, _, release = criticalAdvancedFixture(t, tc)
					submit = func() {
						w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, req, tc.artisan)})
					}
				}
				peer := criticalGuildJoinRegister(t, w, 19, "Outsider", p)
				invite := &TradeState{OpponentID: peer.ID, id: 111, ExpiresAt: w.now().Add(time.Minute), invitation: tradeInviteRecipient{session: peer.Session, character: peer.Char, characterUID: peer.Char.UID}}
				p.Trade, peer.incomingTrade = invite, invite
				if outcome == "reject" {
					backend.failure = criticalCertifiedRejection(t)
				}
				if outcome == "unknown" {
					backend.failure = errors.New("receipt missing")
				}
				gold := p.Char.Gold
				submit()
				if len(q.pending) != 1 {
					t.Fatal("missing write")
				}
				proposal := awaitCriticalWrite(t, backend.entered)
				if len(proposal.accounts) != want || w.criticalPlayerReserved(peer) || p.Trade != invite || p.Char.Gold != gold {
					t.Fatal("wrong participants or early publication")
				}
				release()
				w.applyCriticalCompletion(awaitCriticalResult(t, q))
				if outcome == "unknown" {
					if !w.criticalPlayerReserved(p) || w.criticalPlayerReserved(peer) {
						t.Fatal("wrong containment")
					}
					return
				}
				if len(q.pending) != 0 || p.PersistencePoisoned {
					t.Fatal("unexpected quarantine")
				}
				if outcome == "reject" && (p.Char.Gold != gold || p.Trade != invite || peer.incomingTrade != invite) {
					t.Fatal("rejection changed gold or invite")
				}
				if action == "ox" {
					success := outcome == "commit"
					if w.isOXMember(p) != success || (p.Char.Inv[2].Index == 0) != success || (p.Trade == nil) != success {
						t.Fatal("OX admission or ticket")
					}
				}
				if action == "join" && outcome == "commit" && (recipient.Char.GuildID == 0 || p.Char.Gold != gold-charge) {
					t.Fatal("guild charge or membership")
				}
			})
		}
	}
}
