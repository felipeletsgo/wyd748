package game

import (
	"log"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

const kefraEntriesRequired = "You have no Kefra entries left. Bring a Locked Seal to Survivor."

// The hall entrance is distinct from the boss-controlled passage to Uxmal.
// Match the complete native 4x4 portal block, not only its configured tile.
func isKefraHallEntrance(portal model.Teleport) bool {
	return model.SamePortalAttributeBlock(portal.SourceX, portal.SourceY, 2366, 3893)
}

// Survivor alone exchanges Locked Seals. Stepping on the hall portal spends an
// existing entry; carrying a seal is not permission to bypass that exchange.
func (w *World) enterKefraHall(p *Player, portal model.Teleport) {
	fail := func() { p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Teleport_Could_Not_Completed"))) }
	if p.Account == nil || p.Char.UID == "" || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) {
		fail()
		return
	}
	proposed := accountStateSnapshot(p.Account)
	ch := &proposed.Chars[p.CharSlot]
	entry := &Player{SpecialCoins: copyCounters(p)}
	if !spendCounters(entry, map[string]uint32{kefraTicketCounter: 1}) {
		p.Session.Send(wire.MessagePanel(w.trFor(p, kefraEntriesRequired)))
		return
	}
	if ch.Gold < portal.Price {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Not_Enough_Gold_Teleport")))
		return
	}
	ch.Gold = goldAfterCost(ch.Gold, portal.Price)
	oldX, oldY := p.X, p.Y
	publish := func() {
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		w.sendPortalArrival(p, portal)
		log.Printf("[#%d] TELEPORT %q @(%d,%d)->(%d,%d) gold=-%d Kefra entries=%d",
			p.Session.ID, portal.Name, oldX, oldY, p.X, p.Y, portal.Price, counterBalance(p, kefraTicketCounter))
	}
	if err := w.queuePlayerTeleportWithCounters(p, proposed, entry.SpecialCoins,
		portal.DestX, portal.DestY, "Kefra hall entry", publish); err != nil {
		log.Printf("[#%d] Kefra hall admission rejected: %v", p.Session.ID, err)
		fail()
	}
}
