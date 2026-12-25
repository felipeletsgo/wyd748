package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// teleportPlayer is the single path for server-side teleports. It persists
// before confirming, recomputes visibility in both regions and sends the final
// coordinate to the client itself and to the observers still in range.
func (w *World) teleportPlayer(p *Player, x, y uint16) bool {
	return w.teleportPlayerWithHomeCity(p, x, y, false)
}

func (w *World) teleportPlayerWithHomeCity(p *Player, x, y uint16, preserveHomeCity bool) bool {
	x, y, ok := w.resolvePlayerTeleportDestination(p, x, y)
	if !ok {
		return false
	}
	return w.teleportPlayerResolved(p, x, y, preserveHomeCity)
}

func (w *World) teleportPlayerResolved(p *Player, x, y uint16, preserveHomeCity bool) bool {
	oldX, oldY, oldCharX, oldCharY := p.X, p.Y, p.Char.X, p.Char.Y
	p.X, p.Y = x, y
	p.Char.X, p.Char.Y = x, y
	var err error
	if preserveHomeCity {
		err = w.saveAccount(p.Account)
	} else {
		err = w.savePlayerLocation(p)
	}
	if err != nil {
		p.X, p.Y = oldX, oldY
		// A pending write of this account compares the stored position.
		p.Char.X, p.Char.Y = oldCharX, oldCharY
		log.Printf("[#%d] save teleport: %v", p.Session.ID, err)
		return false
	}
	clearAirMove(p)
	clearPublishedPlayerMove(p)
	w.publishPlayerTeleport(p)
	return true
}

func (w *World) resolvePlayerTeleportDestination(p *Player, x, y uint16) (uint16, uint16, bool) {
	if p == nil || p.Char == nil || p.Account == nil || !p.InWorld ||
		x == 0 || y == 0 || !w.terrain.Walkable(x, y) ||
		!w.oxDestinationAllowed(p, x, y) ||
		!hiddenValleyDestinationAllowed(p, x, y, w.now()) ||
		!w.newbieZoneDestinationAllowed(p, x, y) || !w.guildCityAreaAllowed(p.Char, x, y) {
		return 0, 0, false
	}
	x, y = w.findFreePlayerPosition(x, y, 3, p)
	return x, y, w.terrain.Walkable(x, y) && hiddenValleyDestinationAllowed(p, x, y, w.now()) &&
		w.newbieZoneDestinationAllowed(p, x, y) && w.oxDestinationAllowed(p, x, y) &&
		w.guildCityAreaAllowed(p.Char, x, y)
}

func (w *World) resolveCheckedTeleportDestination(p *Player, x, y uint16, allowed func(uint16, uint16) bool) (uint16, uint16, error) {
	if allowed != nil && !allowed(x, y) {
		return 0, 0, errSavedPositionRestricted
	}
	resolvedX, resolvedY, ok := w.resolvePlayerTeleportDestination(p, x, y)
	if !ok {
		return 0, 0, errors.New("no available teleport destination")
	}
	if allowed != nil && (resolvedX != x || resolvedY != y) && !allowed(resolvedX, resolvedY) {
		return 0, 0, errSavedPositionRestricted
	}
	return resolvedX, resolvedY, nil
}

func (w *World) publishPlayerTeleport(p *Player) {
	if p == nil || p.Char == nil || !p.InWorld {
		return
	}
	w.preparePlayerTeleport(p)
	w.refreshPlayerWarpVisibility(p)
	w.publishPlayerWarp(p)
}

func (w *World) preparePlayerTeleport(p *Player) {
	w.leavePlayerChallenge(p, false)
	// A teleport forfeits this session's place; summon enrolls only after its
	// own successful teleport. Returning by another route cannot restore it.
	if _, fighting := w.cityFighters[p]; fighting {
		delete(w.cityFighters, p)
		p.Session.Send(wire.WarInfo())
	}
}

// publishPlayerWarp sends the committed position before recreating followers.
func (w *World) publishPlayerWarp(p *Player) {
	w.sendPlayerWarp(p)
	w.relocateOwnerSummons(p)
	w.refreshPlayerWarpObjects(p)
}

func (w *World) sendPlayerWarp(p *Player) {
	w.publishViewFrames(p, func() []byte {
		return wire.ActionStop(p.ID, p.X, p.Y)
	}, true)
}

// publishPlayerWarps indexes every destination before refreshing views. Send
// every player's warp before publishing any follower in the destination.
func (w *World) publishPlayerWarps(players []*Player) { w.publishPlannedWarps(players, nil) }

func (w *World) publishPlannedWarps(players []*Player, planned followerDestinations) {
	connected := make([]*Player, 0, len(players))
	arriving := make(map[*Player]struct{}, len(players))
	for _, p := range players {
		// A one-way observer is discoverable only through the old cell.
		w.removeStalePlayerObservers(p)
		w.updatePlayerSpatial(p)
		if p.InWorld && p.Session != nil && !p.Session.IsClosed() {
			connected = append(connected, p)
			arriving[p] = struct{}{}
		}
	}
	for _, p := range connected {
		w.retireStaleWarpActors(p)
	}
	// Account for each required warp before admitting the next optional creation.
	for _, p := range connected {
		w.refreshWarpObservers(p, arriving, nil)
		w.sendPlayerWarp(p)
	}
	w.publishPlannedFollowers(connected, planned)
	for _, p := range connected {
		w.refreshPlayerWarpObjects(p)
	}
}

// onReqTeleport handles the native MSG_ReqTeleport 0x290. The packet carries no
// destination: the current position selects an authoritative teleports.ini entry.
func (w *World) onReqTeleport(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || playerCurHP(p.Char) == 0 || len(pkt) != 16 || w.criticalTradeReserved(p) {
		return
	}
	if w.handleHellGatePortal(p) {
		return
	}
	if w.gameplaySpaceForPlayer(p) != "" {
		return
	}
	portal, ok := model.PublicTeleportAt(w.teleports, p.X, p.Y)
	if !ok {
		s.Send(wire.MessagePanel(w.msg("_WG_Teleport_Unavailable_From_Position")))
		log.Printf("[#%d] teleport without a route @(%d,%d)", s.ID, p.X, p.Y)
		return
	}
	if isKefraGate(portal) && !w.kefraDefeated() {
		s.Send(wire.MessagePanel(w.tr(kefraGateClosed)))
		return
	}
	if isKefraHallEntrance(portal) && counterBalance(p, kefraTicketCounter) == 0 {
		s.Send(wire.MessagePanel(w.tr(kefraEntriesRequired)))
		return
	}
	if !hiddenValleyDestinationAllowed(p, portal.DestX, portal.DestY, w.now()) {
		s.Send(wire.MessagePanel(w.msg("_WG_Activate_Hidden_Ruins_Map_Before_Entering")))
		return
	}
	if p.Char.Gold < portal.Price {
		s.Send(wire.MessagePanel(w.msg("_WG_Not_Enough_Gold_Teleport")))
		return
	}
	if isKefraHallEntrance(portal) {
		w.enterKefraHall(p, portal)
		return
	}
	if w.criticalWrites != nil {
		if p.Account == nil {
			return
		}
		proposed := accountStateSnapshot(p.Account)
		proposed.Chars[p.CharSlot].Gold = goldAfterCost(proposed.Chars[p.CharSlot].Gold, portal.Price)
		oldX, oldY := p.X, p.Y
		if err := w.queuePlayerTeleport(p, proposed, portal.DestX, portal.DestY, "paid portal", func() {
			s.Send(wire.UpdateEtc(p.ID, *p.Char))
			w.sendPortalArrival(p, portal)
			log.Printf("[#%d] TELEPORT %q @(%d,%d)->(%d,%d) gold=-%d", s.ID, portal.Name, oldX, oldY, p.X, p.Y, portal.Price)
		}, nil, nil); err != nil {
			s.Send(wire.MessagePanel(w.msg("_WG_Teleport_Could_Not_Completed")))
		}
		return
	}
	oldGold := p.Char.Gold
	p.Char.Gold = goldAfterCost(p.Char.Gold, portal.Price)
	oldX, oldY := p.X, p.Y
	w.cancelTrade(p, "teleport")
	if !w.teleportPlayer(p, portal.DestX, portal.DestY) {
		p.Char.Gold = oldGold
		s.Send(wire.MessagePanel(w.msg("_WG_Teleport_Could_Not_Completed")))
		return
	}
	s.Send(wire.UpdateEtc(p.ID, *p.Char))
	w.sendPortalArrival(p, portal)
	log.Printf("[#%d] TELEPORT %q @(%d,%d)->(%d,%d) gold=-%d",
		s.ID, portal.Name, oldX, oldY, p.X, p.Y, portal.Price)
}

// onPKMode keeps the state requested by 0x399. The server stays
// authoritative: only 0/1 is accepted. The 7.48 client does not dispatch a
// PKInfo 0x166 reply; the observable confirmation uses MessagePanel 0x101 only.
func (w *World) onPKMode(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || len(pkt) != 16 {
		return
	}
	value := binary.LittleEndian.Uint32(pkt[12:16])
	if value > 1 {
		w.recordSecurityViolation(s, wire.OpPKMode, "PK state outside the 0/1 contract")
		return
	}
	enabled := value == 1
	p.PKMode = enabled
	if enabled {
		w.cancelTrade(p, "PK mode enabled")
	}
	message := "PK mode disabled."
	if enabled {
		message = "PK mode enabled."
	}
	s.Send(wire.MessagePanel(w.tr(message)))
	log.Printf("[#%d] PK mode=%t", s.ID, enabled)
}

func (w *World) onGuildChallenge(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld {
		return
	}
	// Consume the previous interaction before any rejection, including malformed
	// packets. Only a new, validated request below may establish another context.
	contextNPC, contextCity := p.CityWarNPC, p.CityWarCity
	contextOwner, contextUntil := p.CityWarGuild, p.CityWarUntil
	clearCityWarContext(p)
	fail := func(message string) {
		s.Send(wire.MessagePanel(w.tr(message)))
	}
	if len(pkt) != 16 && len(pkt) != 20 {
		fail("Invalid city-war request.")
		return
	}
	opcode := uint16(wire.OpChallenge)
	if len(pkt) == 20 {
		opcode = wire.OpChallengeConfirm
	}
	header := wire.ParseHeader(pkt)
	if header.Type == wire.OpChallenge || header.Type == wire.OpChallengeConfirm {
		opcode = header.Type
	}
	if (opcode == wire.OpChallenge && len(pkt) != 16) || (opcode == wire.OpChallengeConfirm && len(pkt) != 20) {
		fail("Invalid city-war request size.")
		return
	}

	targetRaw := binary.LittleEndian.Uint32(pkt[12:16])
	if targetRaw > uint32(^uint16(0)) {
		fail("Invalid city-war NPC.")
		return
	}
	npcID := uint16(targetRaw)
	m, err := w.resolveNPCInteraction(p, npcID)
	if err != nil {
		fail(npcInteractionMessage(err))
		return
	}
	city, ok := cityCollectorCity(m)
	if !ok {
		fail("That character is not a city-war collector.")
		return
	}

	now := w.now()
	if opcode == wire.OpChallenge {
		if w.guilds == nil {
			fail("Guild registry unavailable.")
			return
		}
		w.tickGuildWars(now)
		local := w.cityWarLocal(now)
		territory := w.guilds.Wars.Cities.Territories[city]
		if local.Weekday() != time.Saturday || w.guilds.Wars.Cities.Phase != "registration" {
			fail("City-war registration is open on Saturday only.")
			return
		}
		setCityWarContext(p, npcID, city, territory.Owner, now)
		s.Send(wire.GuildChallengePrompt())
		return
	}

	option := binary.LittleEndian.Uint32(pkt[16:20])
	if option != 0 {
		fail("Invalid city-war confirmation.")
		return
	}
	if contextNPC != npcID || contextCity != city || contextUntil.IsZero() || !now.Before(contextUntil) {
		fail("The city-war request expired. Speak to the collector again.")
		return
	}
	if w.guilds == nil {
		fail("Guild registry unavailable.")
		return
	}
	if contextOwner != w.guilds.Wars.Cities.Territories[city].Owner {
		fail("The city-war target changed. Speak to the collector again.")
		return
	}
	if _, err := w.requireGuildLeader(p.Char); err != nil {
		fail(err.Error())
		return
	}
	// Native confirmation carries no amount. Never reinterpret its option as a
	// bid or silently spend the guild's balance. The command supplies the total.
	s.Send(wire.MessagePanel(w.msg("_WG_Bid_Citywar_D_Total_Guild_Fame", city+1)))
}

func validateHuntingLandings(catalog model.VolatileCatalog, terrain model.TerrainMap) error {
	if !terrain.Loaded() {
		return nil
	}
	validate := func(kind string, id int, rule model.VolatileRule) error {
		if rule.Action != "hunting_teleport" {
			return nil
		}
		for i, d := range rule.Destinations {
			if !terrain.Walkable(d.X, d.Y) {
				return fmt.Errorf("blocked hunting destination %s %d option %d at %d,%d", kind, id, i+1, d.X, d.Y)
			}
		}
		return nil
	}
	for id, r := range catalog.Items {
		if err := validate("item", int(id), r); err != nil {
			return err
		}
	}
	for id, r := range catalog.Rules {
		if err := validate("rule", id, r); err != nil {
			return err
		}
	}
	return nil
}

func (w *World) sendPortalArrival(p *Player, portal model.Teleport) {
	recipient := w.recipientWorld(p)
	if name := lang.PortalDestination(portal.Name, recipient.language); name != "" {
		p.Session.Send(wire.MessagePanel(recipient.msg("_WG_Portal_Arrival", name)))
	}
}
