package game

import (
	"encoding/binary"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	tradeInvite byte = iota + 1
	tradeActive
	tradeUpdate
	tradeEnd
	tradeSent
)

// The original 156-byte offer is followed by version, action, request ID
// and the revision of the peer offer. Confirmations must match that revision.
func (w *World) onTradeDecision(s *net.Session, b []byte) {
	p := w.players[s]
	if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || s.IsClosed() ||
		w.shuttingDown || p.PersistencePoisoned || w.criticalTradeReserved(p) ||
		len(b) != 172 || b[156] != 1 || b[158] != 0 || b[159] != 0 {
		return
	}
	id := binary.LittleEndian.Uint64(b[160:])
	target := binary.LittleEndian.Uint16(b[154:])
	peer := w.playerByID(target)
	if peer == nil || peer == p || id == 0 {
		return
	}
	switch b[157] {
	case tradeInvite:
		if id <= p.lastInvitation {
			return
		}
		p.lastInvitation = id
		if p.Trade != nil || p.incomingTrade != nil || peer.Trade != nil || peer.incomingTrade != nil {
			return
		}
	case tradeActive:
		if p.Trade != nil || peer.Trade == nil || p.incomingTrade != peer.Trade || peer.Trade.id != id || !peer.Trade.acceptsInvitation(p, w.now()) {
			return
		}
		req, e := parseTradeRequest(b[:156], p.Char)
		if e != nil || req.Checked || req.Gold != 0 || req.Items != [maxTradeItems]model.Item{} {
			return
		}
	case tradeUpdate:
		if w.activeTradeOpponent(p) != peer || p.Trade.id != id {
			return
		}
		if b[152] != 0 && binary.LittleEndian.Uint32(b[168:]) != peer.Trade.revision {
			w.cancelTrade(p, "stale offer revision")
			return
		}
	case tradeEnd:
		if p.Trade != nil && p.Trade.id == id && p.Trade.OpponentID == target {
			w.cancelTrade(p, "closed")
		}
		if peer.Trade != nil && peer.Trade.id == id && p.incomingTrade == peer.Trade && peer.Trade.invitation.session == s {
			w.cancelTrade(peer, "declined")
		}
		return
	default:
		return
	}
	w.onTrade(s, b[:156])
}

// Send one offer and all slot-specific seal details in one ordered frame.
// A peer never queries a seller seal through the buyer's account.
func (w *World) sendTradeState(from, to *Player, action byte) {
	t := from.Trade
	if t == nil || to.Session == nil || to.Session.IsClosed() || t.id == 0 {
		return
	}
	b := wire.Build(wire.OpTradeState, wire.SceneField, 772)
	peer := from.ID
	if from == to {
		peer = t.OpponentID
	}
	if action == tradeActive || action == tradeUpdate {
		copy(b[12:156], wire.Trade(to.ID, t.Items, t.CarryPos, t.Gold, t.Checked, peer)[12:])
		for i, it := range t.Items {
			if id, ok := model.CelestialSealID(it); ok {
				capsule, _ := w.capsuleByID(from.Account, id)
				if capsule == nil || capsule.ItemUID != it.UID || !accountOwnsCapsuleSeal(from.Account, capsule) {
					w.cancelTrade(from, "invalid peer preview")
					return
				}
				copy(b[172+40*i:], wire.CNFCapsuleInfo(to.ID, id, capsuleInfoFor(capsule))[12:])
			}
		}
	}
	binary.LittleEndian.PutUint16(b[154:], peer)
	b[156], b[157] = 1, action
	binary.LittleEndian.PutUint64(b[160:], t.id)
	binary.LittleEndian.PutUint32(b[168:], t.revision)
	to.Session.Send(b)
}
