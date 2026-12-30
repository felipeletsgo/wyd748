package game

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func quotedSalePacket(p *Player, slot uint16, price uint32, item model.Item) []byte {
	pkt := inboundPacket(wire.OpQuotedSellItem, 32)
	binary.LittleEndian.PutUint16(pkt[6:8], p.ID)
	binary.LittleEndian.PutUint16(pkt[12:14], 1)
	binary.LittleEndian.PutUint16(pkt[14:16], p.ShopNPC)
	binary.LittleEndian.PutUint16(pkt[16:18], placeInv)
	binary.LittleEndian.PutUint16(pkt[18:20], slot)
	binary.LittleEndian.PutUint32(pkt[20:24], price)
	binary.LittleEndian.PutUint16(pkt[24:26], item.Index)
	copy(pkt[26:32], item.Eff[:])
	return pkt
}

func TestBargainSaleSettlesItemGoldAndManaTogether(t *testing.T) {
	for _, name := range []string{"commit", "rejected", "unknown"} {
		t.Run(name, func(t *testing.T) {
			w, p, _, _, backend, queue, release := criticalShopFixture(t, "sale")
			switch name {
			case "rejected":
				backend.failure = criticalCertifiedRejection(t)
			case "unknown":
				backend.failure = errors.New("lost acknowledgement")
			}
			p.ShopNPC = 0
			p.Char.Class = 3
			w.skills = map[int]model.SkillDef{bargainSkill: {Index: bargainSkill, Delay: 1, ManaSpent: 10}}
			p.Char.Score.MaxMP, effectiveScore(p.Char).MaxMP = 100, 100
			setPlayerCurMP(p.Char, 100)
			before := accountStateSnapshot(p.Account)
			item := p.Char.Inv[5]
			packet := quotedSalePacket(p, 5, 250, item)
			w.onQuotedSellItem(p.Session, packet)
			if len(queue.pending) != 0 {
				t.Fatal("unlearned Bargain reached persistence")
			}
			p.Char.LearnedSkill = 1 << (bargainSkill - 72)
			w.onQuotedSellItem(p.Session, quotedSalePacket(p, 5, 251, item))
			if len(queue.pending) != 0 {
				t.Fatal("price mismatch reached persistence")
			}
			drainPackets(p)
			w.onQuotedSellItem(p.Session, packet)
			write := awaitCriticalWrite(t, backend.entered)
			planned := &write.accounts[0].Chars[p.CharSlot]
			if planned.Gold != before.Chars[p.CharSlot].Gold+250 ||
				planned.Inv[5] != (model.Item{}) || playerCurMP(p.Char) != 100 ||
				p.Char.Inv[5] != item || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("incorrect proposal or publication before persistence")
			}
			w.onQuotedSellItem(p.Session, packet)
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if name == "commit" {
				if p.Char.Gold != planned.Gold || p.Char.Inv[5] != (model.Item{}) ||
					playerCurMP(p.Char) != 90 || p.SkillReady[bargainSkill].IsZero() {
					t.Fatal("committed Bargain did not settle")
				}
				w.onQuotedSellItem(p.Session, packet)
			} else if p.Char.Inv[5] != item || p.Char.Gold != before.Chars[p.CharSlot].Gold ||
				playerCurMP(p.Char) != 100 || !p.SkillReady[bargainSkill].IsZero() ||
				p.PersistencePoisoned != (name == "unknown") {
				t.Fatal("failed Bargain mutated live state or lost quarantine")
			}
			if len(backend.entered) != 0 {
				t.Fatal("Bargain replay submitted another write")
			}
		})
	}
}

func TestRetiredExtractionDoesNotConsumeItems(t *testing.T) {
	w, p, st := saleIngressWorld(t)
	p.Char.Class = 3
	p.Char.LearnedSkill = 1 << (83 - 72)
	w.items[120] = model.ItemDef{Index: 120, Pos: 2}
	p.Char.Inv[5] = model.Item{Index: 120}
	p.Char.Inv[6] = model.Item{Index: 1774}
	before := p.Char.Inv
	packet := inboundPacket(wire.OpCombineExtracao, 20)
	binary.LittleEndian.PutUint32(packet[16:], 5)
	w.handle(command{s: p.Session, pkt: packet})
	if p.Char.Inv != before || st.saves != 0 {
		t.Fatal("a later-version Extraction request changed 7.48 state")
	}
}

func TestQuotedSaleWaitsForDurableAcknowledgement(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rejection"}[rejected], func(t *testing.T) {
			w, p, fallback, shop, backend, queue, release := criticalShopFixture(t, "sale")
			queue.store = certified(&criticalBatchTestStore{backend})
			peer := criticalTinyTradePeer(t, w, p)
			trade, peerTrade := p.Trade, peer.Trade
			offer, peerOffer := *trade, *peerTrade
			if rejected {
				backend.failure = criticalCertifiedRejection(t)
			}
			before := accountStateSnapshot(p.Account)
			packet := quotedSalePacket(p, 5, 250, p.Char.Inv[5])
			w.handle(command{s: p.Session, pkt: packet})
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 2 || write.accounts[0].Chars[p.CharSlot].Gold != 10250 ||
				write.accounts[0].Chars[p.CharSlot].Inv[5] != (model.Item{}) {
				t.Fatal("quoted sale submitted a different price or item")
			}
			for _, completed := range []bool{false, true} {
				if completed {
					release()
					awaitReadyCriticalResults(t, queue, 1)
				}
				w.onQuotedSellItem(p.Session, packet)
				if p.Trade != trade || peer.Trade != peerTrade || !w.criticalPlayerReserved(peer) || peer.Session.QueuedPacketsForTest() != 0 ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Session.QueuedPacketsForTest() != 0 ||
					len(backend.entered) != 0 || fallback.saves != 0 || !w.criticalPlayerReserved(p) {
					t.Fatal("quoted sale published, mutated, or replayed before durable acknowledgement")
				}
			}
			w.processCriticalCompletions(1)
			if rejected {
				if p.Trade != trade || peer.Trade != peerTrade || *trade != offer || *peerTrade != peerOffer ||
					peer.Session.QueuedPacketsForTest() != 0 || w.criticalPlayerReserved(peer) ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || w.criticalPlayerReserved(p) {
					t.Fatal("certified rejection did not retain the item and balance")
				}
			} else {
				if p.Trade != nil || peer.Trade != nil || p.Char.Gold != 10250 || p.Char.Inv[5] != (model.Item{}) {
					t.Fatal("committed quote lost its exact price")
				}
				assertCriticalPickupPacket(t, p, wire.CloseTrade(p.ID))
				assertCriticalPickupPacket(t, peer, wire.CloseTrade(peer.ID))
				assertCriticalShopPublication(t, p, "sale", shop.ID)
				w.onQuotedSellItem(p.Session, packet)
				if len(queue.pending) != 0 || len(backend.entered) != 0 || p.Char.Gold != 10250 {
					t.Fatal("quoted sale replay credited twice")
				}
			}
		})
	}
}

// quotedSaleStore counts one transaction for the seller and the trade partner.
type quotedSaleStore struct{ *craftStore }

func (s *quotedSaleStore) SaveAccounts(accounts ...*model.Account) error {
	return s.SaveAccount(accounts[0])
}

func TestQuotedSaleCommitRejectionRollbackAndReplay(t *testing.T) {
	for _, name := range []string{"commit", "stale_merchant", "price_changed", "item_changed", "effects_changed", "save_failed"} {
		t.Run(name, func(t *testing.T) {
			w, p, st := saleIngressWorld(t)
			batch := &quotedSaleStore{craftStore: st}
			w.store = batch
			item := model.Item{Index: 419, Eff: [6]byte{61, 1}}
			p.Char.Inv[5] = item
			peer := criticalTinyTradePeer(t, w, p)
			trade, peerTrade := p.Trade, peer.Trade
			packet := quotedSalePacket(p, 5, 250, item)
			switch name {
			case "stale_merchant":
				p.hide(p.ShopNPC)
			case "price_changed":
				def := w.items[item.Index]
				def.Price += 4
				w.items[item.Index] = def
			case "item_changed":
				binary.LittleEndian.PutUint16(packet[24:26], 401)
			case "effects_changed":
				packet[27] = 2
			case "save_failed":
				st.err = errors.New("save failed")
			}
			w.handle(command{s: p.Session, pkt: packet})
			settleWrites(w)
			if name == "commit" {
				if p.Trade != nil || peer.Trade != nil || p.Char.Inv[5].Index != 0 || p.Char.Gold != 5250 || st.saves != 1 {
					t.Fatal("quoted sale did not commit its exact displayed price")
				}
				w.handle(command{s: p.Session, pkt: packet})
				if p.Char.Gold != 5250 || st.saves != 1 {
					t.Fatal("replay credited the sale twice")
				}
			} else {
				if p.Trade != trade || peer.Trade != peerTrade || peer.Session.QueuedPacketsForTest() != 0 ||
					p.Char.Inv[5] != item || p.Char.Gold != 5000 {
					t.Fatal("rejected sale changed item or gold")
				}
				if name != "save_failed" && st.saves != 0 {
					t.Fatal("stale quote reached persistence")
				}
			}
		})
	}
}

func TestQuotedSaleIngressRejectsMalformedContracts(t *testing.T) {
	for _, name := range []string{"version", "type", "type_alias", "slot", "slot_alias", "short", "long"} {
		t.Run(name, func(t *testing.T) {
			w, p, st := saleIngressWorld(t)
			p.Char.Inv[0] = model.Item{Index: 419}
			packet := quotedSalePacket(p, 0, 250, p.Char.Inv[0])
			switch name {
			case "version":
				binary.LittleEndian.PutUint16(packet[12:14], 2)
			case "type":
				binary.LittleEndian.PutUint16(packet[16:18], 0)
			case "type_alias":
				binary.LittleEndian.PutUint16(packet[16:18], 0x101)
			case "slot":
				binary.LittleEndian.PutUint16(packet[18:20], 63)
			case "slot_alias":
				binary.LittleEndian.PutUint16(packet[18:20], 256)
			case "short":
				packet = packet[:31]
			case "long":
				packet = append(packet, 0)
			}
			binary.LittleEndian.PutUint16(packet[:2], uint16(len(packet)))
			w.handle(command{s: p.Session, pkt: packet})
			if p.Char.Inv[0].Index != 419 || p.Char.Gold != 5000 || st.saves != 0 || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("invalid quote escaped the pre-dispatch gate")
			}
		})
	}
}
